package jira

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/worktime"
)

// worklogs visits those of an issue that come over.
func (r *report) worklogs(ctx context.Context, c *Client, i Issue, visit func(Worklog)) error {
	err := c.Worklogs(ctx, i, func(w Worklog) {
		if r.worklog(i.Key, w) {
			visit(w)
		}
	})
	if errors.Is(err, denied) || errors.Is(err, missing) {
		r.add(behind, "Work logs that Jira did not show", i.Fields.Worklog.Total, i.Key)
		return nil
	}
	return err
}

// seconds returns a duration that Gidora takes.
func seconds(n *int64) *int64 {
	if n == nil || *n < 0 {
		return nil
	}
	return new(min(*n, worktime.Max))
}

func (p *importProject) saveWorklogs(b *pgx.Batch, i *pageIssue) error {
	for _, w := range i.worklogs {
		created, err := timestamp(w.Created)
		if err != nil {
			return err
		}
		started, updated := created, created
		for _, other := range []struct {
			text string
			at   *time.Time
		}{{w.Started, &started}, {w.Updated, &updated}} {
			if other.text == "" {
				continue
			}
			if *other.at, err = timestamp(other.text); err != nil {
				return err
			}
		}
		spent := seconds(&w.TimeSpentSeconds)
		if spent == nil {
			return invalid
		}
		author := p.author(i.Key, "work log author", w.Author.AccountID)
		editor := p.accounts[w.UpdateAuthor.AccountID]
		if editor == "" {
			editor = author
		}
		var body []byte
		if len(w.Comment) > 0 && string(w.Comment) != "null" {
			body = p.documentText(w.Comment, true)
		}
		var kind, id *string
		if w.Visibility != nil {
			kind, id = &w.Visibility.Type, new(p.limits.of(w.Visibility))
		}
		// As for comments, only the author can read it if the role or group was just deleted.
		b.Queue(`INSERT INTO worklogs(issue_id,author_account_id,editor,started,created_at,updated_at,seconds,body,visibility,role_id,group_id)
 SELECT i.id,$2,$3,$4,$5,$6,$7,nullif($8::text,'')::jsonb,$10,(SELECT id FROM roles WHERE $10='role' AND id::text=$11),(SELECT id FROM groups WHERE $10='group' AND id::text=$11)
 FROM issues i WHERE i.id=$1 AND `+access.VisibleIssue("i", "$9"),
			i.local, author, editor, started, created, updated, spent, string(body), p.admin, kind, id)
	}
	return nil
}
