package jira

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
)

// crowd is a list of people on an issue.
type crowd struct {
	state, path, insert                 string
	saved, anonymous, refused, vanished string // labels of the report
}

var watchers = crowd{"watchers", "watchers", "issue_watchers(issue_id,account_id,watching) SELECT local_id::bigint,id,true",
	"Watches saved subject to issue access", "Watches without an identity", "Jira denied access to watchers on these issues", "Watcher lists no longer available"}

var voters = crowd{"votes", "votes", "issue_votes(issue_id,account_id) SELECT local_id::bigint,id",
	"Votes saved", "Votes without an identity", "Jira denied access to voters on these issues", "Voter lists no longer available"}

var issueStates = []string{"watchers", "watchers_denied", "watchers_missing", "votes", "votes_denied", "votes_missing", "weblinks", "weblinks_denied"}

func (p *importProject) crowd(ctx context.Context, c *Client, i savedIssue, k crowd, total int) error {
	report := func(state string) {
		switch state {
		case k.state + "_denied":
			p.add(behind, k.refused, 1, "")
		case k.state + "_missing":
			p.add(behind, k.vanished, 1, i.Key)
		}
	}
	for _, state := range []string{k.state, k.state + "_denied", k.state + "_missing"} {
		if slices.Contains(i.States, state) {
			report(state)
			return nil
		}
	}
	if total <= 0 {
		return nil
	}
	var list struct{ Watchers, Voters []Person }
	err := c.read(ctx, platform+"issue/"+i.Key+"/"+k.path, nil, nil, &list)
	found := people{}
	state := k.state
	switch {
	case errors.Is(err, denied):
		state += "_denied"
	case errors.Is(err, missing):
		state += "_missing"
	case err != nil:
		return err
	default:
		for _, person := range append(list.Watchers, list.Voters...) {
			found.add(person)
			p.people.add(person)
		}
		p.add(behind, k.anonymous, total-len(found), i.Key)
	}
	report(state)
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
 INSERT INTO `+k.insert+` FROM saved CROSS JOIN unnest($6::text[]) id
 ON CONFLICT DO NOTHING RETURNING issue_id)
 SELECT (SELECT count(*) FROM added) FROM saved`, p.site, i.Remote, i.ID, p.id, p.admin, ids, state).Scan(&count)
		if err != nil {
			return err
		}
		p.add(comes, k.saved, count, i.Key)
		return nil
	})
}
