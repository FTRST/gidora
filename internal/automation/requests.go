package automation

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/webhooks"
)

// senders work side by side, so that a slow receiver doesn't hold up other rules.
const senders = 4

func (s *Service) sendRequests(ctx context.Context) {
	ticker := time.NewTicker(pollPause)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.SendDue(ctx); err != nil && ctx.Err() == nil {
				slog.Error("rule requests could not be sent", "error", err)
			}
		}
	}
}

type delivery struct {
	webhooks.RuleRequest
	id, project, batch int64
	action             int
}

// SendDue leases one request at a time. Only the oldest for a rule and
// issue can be claimed, even when several servers share a database.
func (s *Service) SendDue(ctx context.Context) error {
	for ctx.Err() == nil {
		var d delivery
		err := s.DB.QueryRow(ctx, `WITH next AS (
				SELECT d.id FROM automation_requests d WHERE d.due_at <= now()
				AND NOT EXISTS (SELECT FROM automation_requests earlier WHERE earlier.rule_id = d.rule_id
					AND earlier.issue_id = d.issue_id AND earlier.id < d.id)
				ORDER BY d.due_at, d.id LIMIT 1 FOR UPDATE OF d SKIP LOCKED)
			UPDATE automation_requests d SET attempts = attempts + 1, due_at = now() + interval '2 minutes'
			FROM next, automation_rules r WHERE d.id = next.id AND d.rule_id = r.id
			RETURNING d.id, r.project_id, d.event_id, d.action, r.id, d.issue_id, r.actor, d.identifier::text, d.created_at, d.attempts`).
			Scan(&d.id, &d.project, &d.batch, &d.action, &d.Rule, &d.Issue, &d.Owner, &d.Identifier, &d.Created, &d.Attempt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.deliver(context.WithoutCancel(ctx), d); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (s *Service) deliver(ctx context.Context, d delivery) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	// Read the address only for an active administrator with a current claim.
	err := s.DB.QueryRow(ctx, `SELECT r.name, r.event,
			r.actions->(d.action - 1)->'parameters'->>'url', r.actions->(d.action - 1)->'parameters'->>'secret'
		FROM automation_requests d JOIN automation_rules r ON r.id = d.rule_id JOIN users u ON u.account_id = r.actor
		WHERE d.id = $1 AND d.attempts = $2 AND r.active AND u.active AND u.administrator
			AND r.project_id IN (SELECT visible_projects(r.actor))`, d.id, d.Attempt).
		Scan(&d.Name, &d.Event, &d.URL, &d.Secret)
	result := webhooks.RuleResult{OwnerLost: errors.Is(err, pgx.ErrNoRows)}
	if !result.OwnerLost {
		if err != nil {
			return err
		}
		result = s.Hooks.SendRule(ctx, d.RuleRequest)
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// A save, deletion or newer attempt can supersede this claim.
		if _, err := tx.Exec(ctx, "SELECT FROM projects WHERE id = $1 FOR UPDATE", d.project); err != nil {
			return err
		}
		if result.Retry > 0 {
			_, err := tx.Exec(ctx, `UPDATE automation_requests SET due_at = clock_timestamp() + $3::interval
				WHERE id = $1 AND attempts = $2`, d.id, d.Attempt, result.Retry)
			return err
		}
		var failedBefore bool
		err := tx.QueryRow(ctx, "DELETE FROM automation_requests WHERE id = $1 AND attempts = $2 RETURNING failed", d.id, d.Attempt).Scan(&failedBefore)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if result.OwnerLost {
			return stop(ctx, tx, d.Rule, "permission", string(access.Administer))
		}
		if result.Gone || failedBefore {
			return nil
		}
		// Several requests in a run count as one success or one failure.
		if result.Failed {
			if _, err := tx.Exec(ctx, "UPDATE automation_requests SET failed = true WHERE event_id = $1", d.batch); err != nil {
				return err
			}
			e := event{rule: d.Rule, issue: d.Issue, project: d.project, queued: true}
			return failed(ctx, tx, e, &d.action, "The web request could not be delivered.")
		}
		_, err = tx.Exec(ctx, `UPDATE automation_rules SET failures = 0 WHERE id = $1 AND project_id IN (SELECT visible_projects($2))
			AND NOT EXISTS (SELECT FROM automation_requests WHERE event_id = $3)`, d.Rule, d.Owner, d.batch)
		return err
	})
}
