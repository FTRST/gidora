package jira

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/issues"
)

// webLinks asks for every issue, because Jira's issues don't say whether they have any.
func (p *importProject) webLinks(ctx context.Context, c *Client, i savedIssue) error {
	const hidden = "weblinks_denied"
	if slices.Contains(i.States, hidden) {
		p.add(behind, "Issues whose web links Jira did not show", 1, i.Key)
		return nil
	}
	if slices.Contains(i.States, "weblinks") {
		return nil
	}
	state := "weblinks"
	var list []json.RawMessage
	err := c.read(ctx, platform+"issue/"+i.Key+"/remotelink", nil, nil, &list)
	switch {
	case errors.Is(err, denied), errors.Is(err, missing):
		state = hidden
		p.add(behind, "Issues whose web links Jira did not show", 1, i.Key)
	case err != nil:
		return err
	}
	rows := []string{}
	for _, raw := range list {
		if data := p.webLink(i.Key, raw); data != "" {
			rows = append(rows, data)
		}
	}
	return p.write(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var count int
		err := tx.QueryRow(ctx, `WITH saved AS (
 INSERT INTO jira_ids(site,kind,jira_id,local_id,project_id)
 SELECT $1,$7,$2,i.id::text,i.project_id FROM issues i WHERE i.id=$3 AND i.project_id=$4 AND `+access.VisibleIssue("i", "$5")+`
 RETURNING local_id), added AS (
 INSERT INTO web_links(issue_id,data)
 SELECT local_id::bigint,data::jsonb FROM saved CROSS JOIN unnest($6::text[]) WITH ORDINALITY l(data,n) ORDER BY n
 ON CONFLICT DO NOTHING RETURNING issue_id)
 SELECT (SELECT count(*) FROM added) FROM saved`, p.site, i.Remote, i.ID, p.id, p.admin, rows, state).Scan(&count)
		if err != nil {
			return err
		}
		p.add(comes, "Web links", count, i.Key)
		return nil
	})
}

// webLink returns a link as Gidora stores it, or nothing.
func (p *importProject) webLink(key string, raw json.RawMessage) string {
	var l api.RemoteIssueLinkRequest
	// PostgreSQL refuses zero characters.
	if !bytes.Contains(raw, []byte(`\u0000`)) && json.Unmarshal(raw, &l) == nil {
		title := oneLine(l.Object.Title)
		if title == "" {
			title = shorten(l.Object.Url, 255)
		}
		adjusted := title != l.Object.Title
		l.Object.Title = title
		for field := range issues.CheckWebLink(&l) {
			switch field {
			case "globalId":
				l.GlobalId = nil
			case "object.icon.link", "object.icon.url16x16":
				l.Object.Icon = nil
			case "object.status.icon.link", "object.status.icon.url16x16":
				l.Object.Status.Icon = nil
			default:
				continue
			}
			adjusted = true
		}
		if len(issues.CheckWebLink(&l)) == 0 {
			if data, err := json.Marshal(l); err == nil {
				if adjusted {
					p.add(changes, "Web links adjusted", 1, key)
				}
				return string(data)
			}
		}
	}
	p.add(behind, "Unsupported web links", 1, key)
	return ""
}
