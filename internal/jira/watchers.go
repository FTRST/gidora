package jira

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
)

func (p *importProject) watchers(ctx context.Context, c *Client, i savedIssue) error {
	if i.WatchState != "" {
		p.reportWatchers(i)
		return nil
	}
	var list struct{ Watchers []Person }
	err := c.read(ctx, platform+"issue/"+i.Key+"/watchers", nil, nil, &list)
	found := people{}
	switch {
	case errors.Is(err, denied):
		i.WatchState = "watchers_denied"
	case errors.Is(err, missing):
		i.WatchState = "watchers_missing"
	case err != nil:
		return err
	default:
		i.WatchState = "watchers"
		for _, person := range list.Watchers {
			found.add(person)
			p.people.add(person)
		}
		p.add(behind, "Watches without an identity", i.WatchCount-len(found), i.Key)
	}
	p.reportWatchers(i)
	return p.write(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if err := p.match(ctx, tx, found); err != nil {
			return err
		}
		ids := make([]string, 0, len(found))
		for id := range found {
			ids = append(ids, p.accounts[id])
		}
		var count int
		err := tx.QueryRow(ctx, `WITH saved AS (
 INSERT INTO jira_ids(site,kind,jira_id,local_id,project_id)
 SELECT $1,$7,$2,i.id::text,i.project_id FROM issues i WHERE i.id=$3 AND i.project_id=$4 AND `+access.VisibleIssue("i", "$5")+`
 RETURNING local_id), added AS (
 INSERT INTO issue_watchers(issue_id,account_id,watching)
 SELECT local_id::bigint,id,true FROM saved CROSS JOIN unnest($6::text[]) id
 ON CONFLICT DO NOTHING RETURNING issue_id)
 SELECT (SELECT count(*) FROM added) FROM saved`, p.site, i.Remote, i.ID, p.id, p.admin, ids, i.WatchState).Scan(&count)
		if err != nil {
			return err
		}
		p.add(comes, "Watches saved subject to issue access", count, i.Key)
		return nil
	})
}

func (p *importProject) reportWatchers(i savedIssue) {
	switch i.WatchState {
	case "watchers_denied":
		p.add(behind, "Jira denied access to watchers on these issues", 1, "")
	case "watchers_missing":
		p.add(behind, "Watcher lists no longer available", 1, i.Key)
	}
}
