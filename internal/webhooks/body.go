package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/attachments"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/comments"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/projects"
	"github.com/occupysaas/gidora/internal/search"
)

// errNothing means that the owner can't see what the event is about, that it is
// gone, or that the JQL leaves it out.
var errNothing = errors.New("nothing to send")

// errOwner means that the owner has just lost their rights.
var errOwner = errors.New("the owner is no longer an administrator")

// queryError says what is wrong with the JQL of a webhook.
type queryError string

func (e queryError) Error() string { return string(e) }

// outsider sees what the owner sees, but no email addresses.
func outsider(owner string) auth.User { return auth.User{AccountID: owner, Outside: true} }

// body writes the event as the owner of the webhook sees it now.
func (s *Service) body(ctx context.Context, j job) (data []byte, err error) {
	r := (&http.Request{Host: s.Host}).WithContext(ctx)
	origin, viewer := s.auth.Origin(r), outsider(j.owner)
	err = pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		people, err := auth.ReadUsers(ctx, tx, []string{j.owner, j.actor})
		if err != nil {
			return err
		}
		if owner := people[j.owner]; !owner.Active || !owner.Administrator {
			return errOwner
		}
		out := map[string]any{"timestamp": j.happened.UnixMilli(), "webhookEvent": j.kind}
		if j.ruleID != 0 {
			out["rule"] = map[string]string{"id": strconv.FormatInt(j.ruleID, 10), "name": j.ruleName}
		}
		if actor, ok := people[j.actor]; ok {
			out["user"] = actor.API(origin, viewer)
		}
		switch {
		case j.kind == events.IssueDeleted:
			out["issue"] = j.body
		case j.issue != 0:
			err = s.aboutIssue(r, tx, origin, viewer, j, out)
		case j.sprint != 0:
			err = aboutSprint(ctx, tx, origin, viewer, j, out)
		case j.body != nil: // it was deleted, or is in the trash that administrators see
			out["project"] = j.body
		default:
			p, err := projects.Read(ctx, tx, viewer, j.project)
			if err != nil {
				return err
			}
			if p == nil {
				return errNothing
			}
			out["project"] = p.Event(origin, viewer)
		}
		if err != nil {
			return err
		}
		data, err = json.Marshal(out)
		return err
	})
	return data, err
}

func (s *Service) aboutIssue(r *http.Request, tx pgx.Tx, origin string, viewer auth.User, j job, out map[string]any) error {
	ctx := r.Context()
	if err := matches(ctx, tx, viewer, j.jql, j.issue); err != nil {
		return err
	}
	// add puts something into the body that must be there.
	add := func(name string, value map[string]any, err error) error {
		if err == nil && value == nil {
			return errNothing
		}
		out[name] = value
		return err
	}
	issue, err := s.issues.Read(r, tx, viewer, j.issue)
	if err := add("issue", issue, err); err != nil {
		return err
	}
	switch {
	case j.change != 0:
		change, err := issues.ReadChange(ctx, tx, viewer, j.issue, j.change)
		return add("changelog", change, err)
	case j.kind == events.WorklogDeleted:
		out["worklog"] = map[string]string{"id": strconv.FormatInt(j.worklog, 10)}
	case j.worklog != 0:
		entry, err := issues.ReadWorklog(ctx, tx, origin, viewer, j.issue, j.worklog)
		var failure *httpapi.Error
		if errors.As(err, &failure) && failure.Status == 404 {
			return errNothing
		}
		if err != nil {
			return err
		}
		out["worklog"] = entry
	case j.kind == events.CommentDeleted:
		out["comment"] = j.body
	case j.kind == events.AttachmentDeleted:
		out["attachment"] = j.body
	case j.comment != 0:
		comment, err := comments.Read(r, tx, origin, viewer, j.issue, j.comment)
		return add("comment", comment, err)
	case j.attachment != 0:
		found, err := issues.Attachments(ctx, tx, viewer, "AND a.id = $2", j.attachment)
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return errNothing
		}
		files, err := attachments.Write(r, tx, origin, viewer, found...)
		if err != nil {
			return err
		}
		out["attachment"] = files[0]
	}
	return nil
}

func aboutSprint(ctx context.Context, tx pgx.Tx, origin string, viewer auth.User, j job, out map[string]any) error {
	if j.body != nil {
		p, err := projects.Read(ctx, tx, viewer, j.project)
		if err != nil {
			return err
		}
		if p == nil {
			return errNothing
		}
		out["sprint"] = j.body
		return nil
	}
	found, err := issues.ReadSprints(ctx, tx, viewer, "AND s.id = $2", j.sprint)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return errNothing
	}
	out["sprint"] = found[0].API(origin)
	return nil
}

// matches returns errNothing if the JQL leaves the issue out.
func matches(ctx context.Context, tx pgx.Tx, viewer auth.User, query string, issueID int64) error {
	if query == "" {
		return nil
	}
	found, problem, err := search.Match(ctx, tx, viewer, query, issueID)
	switch {
	case err != nil:
		return err
	case problem != "":
		return queryError(problem)
	case !found:
		return errNothing
	}
	return nil
}

// deleting queues what each owner may know about an issue, before it is gone.
func (s *Service) deleting(r *http.Request, tx pgx.Tx, u auth.User, issueID int64) error {
	ctx := r.Context()
	rows, err := tx.Query(ctx, "SELECT w.id, w.owner, w.jql FROM "+events.Owned+" WHERE $1 = ANY(w.events) ORDER BY w.id", events.IssueDeleted)
	if err != nil {
		return err
	}
	type listener struct {
		ID         int64
		Owner, JQL string
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[listener])
	if err != nil {
		return err
	}
	seen := map[string]map[string]any{} // by owner
	for _, w := range all {
		viewer := outsider(w.Owner)
		err := matches(ctx, tx, viewer, w.JQL, issueID)
		var broken queryError
		if errors.As(err, &broken) {
			if err := stop(ctx, tx, w.ID, "invalidQuery", string(broken)); err != nil {
				return err
			}
			continue
		}
		if errors.Is(err, errNothing) {
			continue
		}
		if err != nil {
			return err
		}
		issue, known := seen[w.Owner]
		if !known {
			if issue, err = s.issues.Read(r, tx, viewer, issueID); err != nil {
				return err
			}
			seen[w.Owner] = issue
		}
		if issue == nil {
			continue
		}
		if err := events.Queue(ctx, tx, events.Event{Kind: events.IssueDeleted, Actor: u.AccountID, Issue: issueID, Body: issue, Webhook: w.ID}); err != nil {
			return err
		}
	}
	return nil
}
