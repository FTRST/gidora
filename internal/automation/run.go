package automation

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/comments"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/rules"
	"github.com/occupysaas/gidora/internal/search"
)

const (
	workers    = 4 // each has a project of its own, so that a slow one doesn't hold up the others
	pollPause  = 2 * time.Second
	runTimeout = 30 * time.Second // stops one that hangs

	keepRuns     = 100 // in the log of a rule
	mostFailures = 10  // one after the other, then the rule is turned off
)

// pauses are those between the tries of an event when the server couldn't do its
// part. What goes wrong with the rule itself isn't tried again.
var pauses = []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute, 15 * time.Minute}

// Run carries out rules until ctx ends. A run that is cut off leaves nothing
// behind, and its event stays.
func (s *Service) Run(ctx context.Context) {
	var all sync.WaitGroup
	for range senders {
		all.Go(func() { s.sendRequests(ctx) })
	}
	for n := range workers {
		all.Go(func() {
			// They take turns to look, so an event waits about half a second.
			next := time.NewTimer(pollPause / workers * time.Duration(n))
			defer next.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-next.C:
				}
				if err := s.RunDue(ctx); err != nil && ctx.Err() == nil {
					slog.Error("automation rules did not run", "error", err)
				}
				next.Reset(pollPause)
			}
		})
	}
	all.Wait()
}

// RunDue works until nothing is due, except in projects that someone has locked.
func (s *Service) RunDue(ctx context.Context) error {
	for ctx.Err() == nil {
		worked, err := s.next(ctx)
		if err != nil || !worked {
			return err
		}
	}
	return ctx.Err()
}

// event is something that a rule has to look at.
type event struct {
	id, project, rule, issue int64
	change, comment          *int64
	chain                    []int64
	queued                   bool
}

// next deals with the oldest event of a project, in one transaction. It returns
// false if there was nothing to do.
func (s *Service) next(ctx context.Context) (worked bool, err error) {
	var e event
	running, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	err = pgx.BeginFunc(running, s.DB, func(tx pgx.Tx) error {
		// The order within a project is that of the events, so an event that has to
		// wait holds up the later ones. Whoever changes an issue has this lock too.
		var deleted, scheduled bool
		// Queue a due selection even in a project whose events never run out.
		// Like other new work it goes behind the events that are already there.
		err := tx.QueryRow(running, `WITH due AS (
				SELECT DISTINCT r.project_id FROM automation_rules r WHERE r.next_run <= now()
					AND NOT EXISTS (SELECT FROM automation_events WHERE rule_id = r.id)
			)
			SELECT p.id, p.deleted_at IS NOT NULL OR p.archived_at IS NOT NULL, d.project_id IS NOT NULL
			FROM projects p LEFT JOIN due d ON d.project_id = p.id
			WHERE (p.deleted_at IS NULL AND p.archived_at IS NULL AND d.project_id IS NOT NULL)
				OR (p.id IN (SELECT project_id FROM automation_events)
					AND (SELECT e.due_at FROM automation_events e WHERE e.project_id = p.id ORDER BY e.id LIMIT 1) <= now())
			ORDER BY random() LIMIT 1 FOR UPDATE OF p SKIP LOCKED`).Scan(&e.project, &deleted, &scheduled)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		worked = true
		if deleted {
			_, err := tx.Exec(running, "DELETE FROM automation_events WHERE project_id = $1", e.project)
			return err
		}
		if scheduled {
			return s.enqueueSchedule(running, tx, e.project)
		}
		err = tx.QueryRow(running, `SELECT id, rule_id, issue_id, change_id, comment_id, chain FROM (
			SELECT * FROM automation_events WHERE project_id = $1 ORDER BY id LIMIT 1) e WHERE due_at <= now()`, e.project).
			Scan(&e.id, &e.rule, &e.issue, &e.change, &e.comment, &e.chain)
		if errors.Is(err, pgx.ErrNoRows) { // another worker was faster
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.handle(running, tx, e); err != nil {
			return err
		}
		_, err = tx.Exec(running, "DELETE FROM automation_events WHERE id = $1", e.id)
		return err
	})
	if err == nil || ctx.Err() != nil || e.id == 0 {
		return worked, err
	}
	slog.Error("an automation rule could not run", "rule", e.rule, "error", err)
	return true, s.postpone(ctx, e)
}

// postpone tries an event again later, or gives it up.
func (s *Service) postpone(ctx context.Context, e event) error {
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// Everyone locks the project before its rules and events.
		if _, err := tx.Exec(ctx, "SELECT FROM projects WHERE id = $1 FOR UPDATE", e.project); err != nil {
			return err
		}
		var attempts int
		err := tx.QueryRow(ctx, "UPDATE automation_events SET attempts = attempts + 1 WHERE id = $1 RETURNING attempts", e.id).Scan(&attempts)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if attempts <= len(pauses) {
			_, err := tx.Exec(ctx, "UPDATE automation_events SET due_at = clock_timestamp() + $2::interval WHERE id = $1", e.id, pauses[attempts-1])
			return err
		}
		if err := failed(ctx, tx, e, nil, "Something went wrong on the server."); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "DELETE FROM automation_events WHERE id = $1", e.id)
		return err
	})
}

// handle carries out the rule for the event, if it still can and should. The
// project is locked.
func (s *Service) handle(ctx context.Context, tx pgx.Tx, e event) error {
	r, reason, problem, err := s.load(ctx, tx, e)
	if err != nil {
		return err
	}
	if reason != "" {
		return stop(ctx, tx, r.id, reason, problem)
	}
	if !r.active {
		return nil
	}
	// Someone archived the issue before its turn. That is no fault of the rule.
	var archived bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM issues i WHERE i.id = $1 AND i.archived_at IS NOT NULL AND "+access.VisibleIssue("i", "$2")+")",
		e.issue, r.person.AccountID).Scan(&archived); err != nil || archived {
		return err
	}
	if known, err := noticed(ctx, tx, r.person, e); err != nil || !known {
		return err
	}
	if r.jql != "" {
		found, problem, err := search.Match(ctx, tx, r.person, r.jql, e.issue)
		if err != nil {
			return err
		}
		if problem != "" {
			return stop(ctx, tx, r.id, "invalidQuery", problem)
		}
		if !found {
			return nil
		}
	}
	action, problem, err := s.carryOut(events.ByRule(ctx, e.id, append(e.chain, r.id)), tx, r, e.issue, e.id)
	if err != nil {
		return err
	}
	if problem != "" {
		return failed(ctx, tx, e, &action, problem)
	}
	if r.requests() {
		e.queued = true
		return record(ctx, tx, e, nil, "")
	}
	if _, err := tx.Exec(ctx, "UPDATE automation_rules SET failures = 0 WHERE id = $1 AND failures <> 0", r.id); err != nil {
		return err
	}
	return record(ctx, tx, e, nil, "")
}

// load reads the rule of an event, with the reason to turn it off if its person
// lost something or an action no longer works.
func (s *Service) load(ctx context.Context, tx pgx.Tx, e event) (r rule, reason, problem string, err error) {
	rows, err := tx.Query(ctx, columns+" WHERE r.id = $1 FOR SHARE OF u", e.rule)
	if err != nil {
		return r, "", "", err
	}
	if r, err = pgx.CollectExactlyOneRow(rows, scan); err != nil || !r.active {
		return r, "", "", err
	}
	if r.person.Active && r.requests() && !r.person.Administrator {
		return r, "permission", string(access.Administer), nil
	}
	if !r.person.Active {
		return r, "account", "", nil
	}
	grants, err := access.Require(ctx, tx, r.person.AccountID, r.project, access.AdministerProjects)
	var known *httpapi.Error
	switch {
	case errors.As(err, &known) && known.Status == http.StatusForbidden:
		return r, "permission", string(access.AdministerProjects), nil
	case known != nil:
		return r, "access", "", nil
	case err != nil:
		return r, "", "", err
	}
	if lacking := r.lacks(grants); lacking != "" {
		return r, "permission", string(lacking), nil
	}
	if problem, err = s.checkActions(ctx, tx, r.person, r.project, r.actions); problem != "" {
		reason = "invalidAction"
	}
	return r, reason, problem, err
}

// noticed says whether u can see what happened: the issue, and the comment or
// the entry in its history.
func noticed(ctx context.Context, tx pgx.Tx, u auth.User, e event) (known bool, err error) {
	if e.change != nil {
		change, err := issues.ReadChange(ctx, tx, u, e.issue, *e.change)
		return change != nil, err
	}
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM issues i WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2")+`
		AND ($3::bigint IS NULL OR EXISTS (SELECT 1 FROM comments c WHERE c.id = $3 AND c.issue_id = i.id AND `+access.VisibleComment("c", "i", "$2")+`)))`,
		e.issue, u.AccountID, e.comment).Scan(&known)
	return known, err
}

// request is one for an issue, for code that answers people.
func request(ctx context.Context, issue string) *http.Request {
	r := (&http.Request{}).WithContext(ctx)
	r.SetPathValue("issueIdOrKey", issue)
	return r
}

// carryOut does all actions, or none and says which one went wrong. ctx says
// which rules led to this.
func (s *Service) carryOut(ctx context.Context, tx pgx.Tx, r rule, issue, eventID int64) (action int, problem string, err error) {
	err = pgx.BeginFunc(ctx, tx, func(tx pgx.Tx) error {
		for n, a := range r.actions {
			action = n + 1
			on := request(ctx, strconv.FormatInt(issue, 10))
			switch a.Key {
			case rules.Notify:
				if err := s.tell(ctx, tx, r, issue, a.Parameters); err != nil {
					return err
				}
			case rules.Request:
				if _, err := tx.Exec(ctx, `INSERT INTO automation_requests (rule_id, issue_id, event_id, action)
					SELECT $1, i.id, $3, $4 FROM issues i WHERE i.id = $2 AND `+access.VisibleIssue("i", "$5"),
					r.id, issue, eventID, action, r.person.AccountID); err != nil {
					return err
				}
			case rules.Comment:
				in, wrong := issues.ReadComment(comment(a))
				if len(wrong) > 0 {
					return httpapi.Invalid(wrong)
				}
				if err := comments.AddIn(on, tx, r.person, in); err != nil {
					return err
				}
			default:
				if err := s.issues.Perform(on, tx, r.person, a); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if problem, known := explain(err); known {
		return action, problem, nil
	}
	return 0, "", err
}

// explain returns the text of an error that tells people what they can't do.
// Others are the server's own.
func explain(err error) (text string, known bool) {
	var e *httpapi.Error
	if !errors.As(err, &e) || e.Status >= http.StatusInternalServerError {
		return "", false
	}
	var parts []string
	if e.Message != "" {
		parts = append(parts, e.Message)
	}
	for _, field := range slices.Sorted(maps.Keys(e.Fields)) {
		parts = append(parts, field+": "+e.Fields[field])
	}
	return strings.Join(parts, " "), true
}

// record writes to the log of the rule. Without a problem the run worked.
func record(ctx context.Context, tx pgx.Tx, e event, action *int, problem string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO automation_runs (rule_id, issue_id, action, problem, limited_by, queued)
		VALUES ($1, $2, $3, nullif($4, ''), (SELECT limited_by FROM automation_events WHERE id = $5), nullif($6::boolean, false))`, e.rule, e.issue, action, problem, e.id, e.queued); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM automation_runs WHERE rule_id = $1
		AND id <= (SELECT id FROM automation_runs WHERE rule_id = $1 ORDER BY id DESC OFFSET $2 LIMIT 1)`, e.rule, keepRuns)
	return err
}

func failed(ctx context.Context, tx pgx.Tx, e event, action *int, problem string) error {
	if err := record(ctx, tx, e, action, problem); err != nil {
		return err
	}
	var failures int
	if err := tx.QueryRow(ctx, "UPDATE automation_rules SET failures = failures + 1 WHERE id = $1 RETURNING failures", e.rule).Scan(&failures); err != nil {
		return err
	}
	if failures < mostFailures {
		return nil
	}
	return stop(ctx, tx, e.rule, "failing", "")
}

// stop turns a rule off and says why.
func stop(ctx context.Context, tx pgx.Tx, rule int64, reason, problem string) error {
	if err := audit.Record(ctx, tx, "", "system"); err != nil {
		return err
	}
	slog.Warn("an automation rule was turned off", "rule", rule, "reason", reason)
	if _, err := tx.Exec(ctx, "UPDATE automation_rules SET active = false, next_run = NULL, stopped = $2, problem = nullif($3, '') WHERE id = $1", rule, reason, problem); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM automation_requests WHERE rule_id = $1", rule); err != nil {
		return err
	}
	return drop(ctx, tx, rule)
}

// preview carries out a rule for a trial, and says what it changed.
func (s *Service) preview(ctx context.Context, tx pgx.Tx, r rule, issue int64, out *api.AutomationTrial) error {
	var last int64
	if err := tx.QueryRow(ctx, "SELECT coalesce(max(c.id), 0) FROM issue_changes c JOIN issues i ON i.id = c.issue_id WHERE i.id = $1 AND "+access.VisibleIssue("i", "$2"),
		issue, r.person.AccountID).Scan(&last); err != nil {
		return err
	}
	action, problem, err := s.carryOut(events.ByRule(ctx, 0, []int64{r.id}), tx, r, issue, 0)
	if err != nil {
		return err
	}
	if problem != "" {
		out.Action, out.Problem = new(int32(action)), &problem
		return nil
	}
	rows, err := tx.Query(ctx, "SELECT c.id FROM issue_changes c JOIN issues i ON i.id = c.issue_id WHERE i.id = $1 AND c.id > $3 AND "+access.VisibleIssue("i", "$2")+" ORDER BY c.id",
		issue, r.person.AccountID, last)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, id := range ids {
		change, err := issues.ReadChange(ctx, tx, r.person, issue, id)
		if err != nil {
			return err
		}
		data, err := json.Marshal(change["items"])
		if err != nil {
			return err
		}
		var items []api.ChangeDetails
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		out.Changes = append(out.Changes, items...)
	}
	r.previewMessages(out)
	for _, a := range r.actions {
		if a.Key == rules.Comment {
			out.Comments++
		}
	}
	return nil
}
