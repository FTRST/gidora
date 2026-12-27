package webhooks

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const (
	keepFor     = 7 * 24 * time.Hour
	keepMost    = 100 // for each webhook
	forgetPiece = 500
)

// record keeps what came of a try. The webhook may be gone by now.
func record(ctx context.Context, tx pgx.Tx, j job, a answer, now time.Time) error {
	if _, err := tx.Exec(ctx, `INSERT INTO webhook_deliveries (webhook_id, identifier, kind, actor, about, project_id, issue_id, change_id, comment_id, attachment_id, sprint_id,
			gone, happened_at, tried_at, took_ms, attempt, status, problem, worklog_id, property_key)
		SELECT w.id, $2, $3, $4, $5, nullif($6::bigint, 0), nullif($7::bigint, 0), nullif($8::bigint, 0), nullif($9::bigint, 0), nullif($10::bigint, 0), nullif($11::bigint, 0),
			$12, $13, $14, $15, $16, nullif($17::integer, 0), nullif($18, ''), nullif($19::bigint, 0), nullif($20::text, '')
		FROM webhooks w WHERE w.id = $1 FOR KEY SHARE`,
		j.webhook, j.identifier, j.kind, j.actor, j.about, j.project, j.issue, j.change, j.comment, j.attachment, j.sprint,
		j.body != nil, j.happened, now, a.took.Milliseconds(), j.earlier+j.attempts, a.status, a.problem, j.worklog, j.property); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM webhook_deliveries WHERE webhook_id = $1
		AND id <= (SELECT id FROM webhook_deliveries WHERE webhook_id = $1 ORDER BY id DESC OFFSET $2 LIMIT 1)`, j.webhook, keepMost)
	return err
}

// Forget removes deliveries that are too old, a few at a time.
func (s *Service) Forget(ctx context.Context) error {
	if err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, "", "system"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM webhooks w WHERE grant_id IS NOT NULL AND
			(NOT active OR expires_at <= statement_timestamp() OR NOT EXISTS (
				SELECT FROM webhook_grants g WHERE g.id = w.grant_id AND g.account_id = w.owner))`)
		return err
	}); err != nil {
		return err
	}
	now, err := s.now(ctx, s.DB)
	for err == nil {
		var tag pgconn.CommandTag
		tag, err = s.DB.Exec(ctx, "DELETE FROM webhook_deliveries WHERE id IN (SELECT id FROM webhook_deliveries WHERE tried_at <= $1 LIMIT $2)",
			now.Add(-keepFor), forgetPiece)
		if tag.RowsAffected() < forgetPiece {
			break
		}
	}
	return err
}

func (s *Service) deliveries(w http.ResponseWriter, r *http.Request, u auth.User) error {
	h, err := find(r, s.DB, u, "")
	if err != nil {
		return err
	}
	start, size, err := httpapi.Page(r.URL.Query(), 20, keepMost)
	if err != nil {
		return err
	}
	ctx := r.Context()
	now, err := s.now(ctx, s.DB)
	if err != nil {
		return err
	}
	since := now.Add(-keepFor)
	out := api.WebhookDeliveries{StartAt: start, MaxResults: size, Values: []api.WebhookDelivery{}}
	if err := s.DB.QueryRow(ctx, "SELECT count(*) FROM webhook_deliveries WHERE webhook_id = $1 AND tried_at > $2", h.id, since).Scan(&out.Total); err != nil {
		return err
	}
	// Names are looked up for whoever asks, so nothing that they can't see is named.
	rows, err := s.DB.Query(ctx, `SELECT d.id::text, d.identifier::text, d.kind, d.happened_at, d.tried_at, d.took_ms, d.attempt, d.status, d.problem, d.gone,
			coalesce(d.issue_id, 0), coalesce(d.sprint_id, 0), coalesce(d.project_id, 0),
			CASE WHEN d.issue_id IS NOT NULL THEN (SELECT p.key || '-' || i.number FROM issues i JOIN projects p ON p.id = i.project_id
					WHERE i.id = d.issue_id AND `+access.VisibleIssue("i", "$3")+`)
				WHEN d.sprint_id IS NOT NULL THEN (SELECT s.name FROM sprints s WHERE s.id = d.sprint_id AND s.project_id IN (SELECT visible_projects($3)))
				ELSE (SELECT p.name FROM projects p WHERE p.id = d.project_id AND p.id IN (SELECT visible_projects($3))) END,
			NOT EXISTS (SELECT 1 FROM webhook_deliveries l WHERE l.webhook_id = d.webhook_id AND l.identifier = d.identifier AND l.id > d.id),
			EXISTS (SELECT 1 FROM webhook_events e WHERE e.webhook_id = d.webhook_id AND e.identifier = d.identifier)
		FROM webhook_deliveries d WHERE d.webhook_id = $1 AND d.tried_at > $2 ORDER BY d.id DESC LIMIT $4 OFFSET $5`, h.id, since, u.AccountID, size, start)
	if err != nil {
		return err
	}
	out.Values, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (d api.WebhookDelivery, err error) {
		var issue, sprint, project int64
		var gone, last, waiting bool
		err = row.Scan(&d.Id, &d.Identifier, &d.Event, &d.Happened, &d.Time, &d.Milliseconds, &d.Attempt, &d.Status, &d.Problem, &gone,
			&issue, &sprint, &project, &d.About.Name, &last, &waiting)
		d.Happened, d.Time = d.Happened.UTC(), d.Time.UTC()
		id := project
		d.About.Type = "project"
		switch {
		case issue != 0:
			d.About.Type, id = "issue", issue
		case sprint != 0:
			d.About.Type, id = "sprint", sprint
		}
		d.About.Id = strconv.FormatInt(id, 10)
		d.Waiting = last && waiting
		d.Again = last && !waiting && !gone && d.About.Name != nil
		return d, err
	})
	if err != nil {
		return err
	}
	out.IsLast = start+int64(len(out.Values)) >= out.Total
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

var missingDelivery = httpapi.Fail(http.StatusNotFound, "The delivery was not found.")

// refuse says why an event can't be sent again. Pages tell the reasons apart by key.
func refuse(key, message string) error {
	return &httpapi.Error{Status: http.StatusConflict, Fields: map[string]string{key: message}}
}

// again puts an event back into the queue. The sender then writes and checks it
// like any other.
func (s *Service) again(w http.ResponseWriter, r *http.Request, u auth.User) error {
	h, err := find(r, s.DB, u, "")
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(r.PathValue("deliveryId"), 10, 64)
	if err != nil {
		return missingDelivery
	}
	ctx := r.Context()
	now, err := s.now(ctx, s.DB)
	if err != nil {
		return err
	}
	since := now.Add(-keepFor)
	j := job{owner: h.owner.AccountID, jql: h.jql}
	var gone bool
	err = s.DB.QueryRow(ctx, `SELECT kind, actor, gone, happened_at, coalesce(issue_id, 0), coalesce(sprint_id, 0), coalesce(project_id, 0),
			coalesce(change_id, 0), coalesce(comment_id, 0), coalesce(attachment_id, 0), coalesce(worklog_id, 0)
		FROM webhook_deliveries WHERE id = $1 AND webhook_id = $2 AND tried_at > $3`, id, h.id, since).
		Scan(&j.kind, &j.actor, &gone, &j.happened, &j.issue, &j.sprint, &j.project, &j.change, &j.comment, &j.attachment, &j.worklog)
	if errors.Is(err, pgx.ErrNoRows) {
		return missingDelivery
	}
	if err != nil {
		return err
	}
	off := refuse("off", "The webhook is off. Turn it on first.")
	lost := refuse("owner", "The owner of the webhook is no longer an active administrator. Take it over first.")
	nothing := refuse("gone", "This event can no longer be sent. What it was about is gone, or the JQL leaves it out.")
	switch {
	case gone:
		return nothing
	case !h.active:
		return off
	}
	// This text isn't sent. It shows whether there is anything to send, before
	// anything is locked, because writing needs a connection of its own.
	var broken queryError
	_, err = s.body(ctx, j)
	switch {
	case errors.Is(err, errNothing):
		return nothing
	case errors.Is(err, errOwner):
		return lost
	case errors.As(err, &broken):
		return refuse("jql", string(broken))
	case err != nil:
		return err
	}
	err = s.administer(ctx, u, func(tx pgx.Tx) error {
		h, err := find(r, tx, u, " FOR NO KEY UPDATE OF w")
		if err != nil {
			return err
		}
		switch h.state() {
		case "on", "failing":
		case "ownerLost":
			return lost
		default:
			return off
		}
		var waiting bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM webhook_events e JOIN webhook_deliveries d USING (webhook_id, identifier)
			WHERE d.id = $1 AND d.webhook_id = $2)`, id, h.id).Scan(&waiting); err != nil {
			return err
		}
		if waiting {
			return refuse("waiting", "This event is still waiting to be sent.")
		}
		tag, err := tx.Exec(ctx, `INSERT INTO webhook_events (webhook_id, identifier, kind, actor, about, project_id, issue_id, change_id, comment_id, attachment_id, sprint_id, worklog_id, happened_at, earlier)
			SELECT webhook_id, identifier, kind, actor, about, project_id, issue_id, change_id, comment_id, attachment_id, sprint_id, worklog_id, happened_at,
				(SELECT max(l.attempt) FROM webhook_deliveries l WHERE l.webhook_id = d.webhook_id AND l.identifier = d.identifier)
			FROM webhook_deliveries d WHERE d.id = $1 AND d.webhook_id = $2`, id, h.id)
		if err == nil && tag.RowsAffected() == 0 {
			return missingDelivery // just removed
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
