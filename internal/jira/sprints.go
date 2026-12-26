package jira

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/metadata"
)

type remoteSprint struct {
	ID                                                  int64
	State, Name, Goal, StartDate, EndDate, CompleteDate string
	used                                                bool
	start, end, completed                               *time.Time
}

func (c *Client) boards(ctx context.Context, key string, r *report) error {
	type board struct {
		ID   int64
		Type string
	}
	r.sprints = map[int64]*remoteSprint{}
	partial := false
	allowMissing := func(err error) error {
		if errors.Is(err, denied) || errors.Is(err, missing) {
			partial = true
			return nil
		}
		return err
	}
	err := values(ctx, c, boards, url.Values{"projectKeyOrId": {key}}, func(b board) error {
		if b.Type != "scrum" {
			return nil
		}
		path := boards + "/" + strconv.FormatInt(b.ID, 10) + "/sprint"
		return allowMissing(values(ctx, c, path, url.Values{}, func(s remoteSprint) error {
			if s.ID <= 0 {
				return invalid
			}
			if r.sprints[s.ID] == nil {
				r.sprints[s.ID] = &s
			}
			return nil
		}))
	})
	err = allowMissing(err)
	if partial {
		r.notes = append(r.notes, "Jira did not show all boards or sprints. Counts may be incomplete.")
	}
	return err
}

func (r *report) noteSprints(raw json.RawMessage, key string) {
	var list []struct{ ID int64 }
	if json.Unmarshal(raw, &list) != nil {
		r.add(behind, "Invalid sprint lists", 1, key)
		return
	}
	open := map[int64]bool{}
	for _, item := range list {
		s := r.sprints[item.ID]
		if s == nil || (s.State != "active" && s.State != "closed" && s.State != "future") {
			r.add(behind, "Sprint memberships without a known Scrum sprint", 1, key)
			continue
		}
		s.used = true
		if s.State != "closed" {
			open[s.ID] = true
		}
	}
	r.add(changes, "Extra open sprint memberships omitted", len(open)-1, key)
}

func (r *report) planSprints() []*remoteSprint {
	date := func(raw string) *time.Time {
		if raw == "" {
			return nil
		}
		t, err := timestamp(raw)
		if err != nil {
			r.add(changes, "Invalid sprint dates omitted", 1, "")
			return nil
		}
		return &t
	}
	var active *remoteSprint
	var used []*remoteSprint
	for _, id := range slices.Sorted(maps.Keys(r.sprints)) {
		s := r.sprints[id]
		if !s.used {
			continue
		}
		used = append(used, s)
		name := shorten(strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(s.Name)), 255)
		if name == "" {
			name = "Sprint " + strconv.FormatInt(id, 10)
		}
		goal := shorten(strings.TrimSpace(s.Goal), 1000)
		if name != s.Name || goal != s.Goal {
			r.add(changes, "Sprint names or goals adjusted", 1, "")
		}
		s.Name, s.Goal = name, goal
		s.start, s.end = date(s.StartDate), date(s.EndDate)
		if s.start != nil && s.end != nil && !s.end.After(*s.start) {
			s.end = nil
			r.add(changes, "Invalid sprint dates omitted", 1, "")
		}
		if s.State == "closed" {
			s.completed = date(s.CompleteDate)
			if s.completed == nil && s.end != nil {
				s.completed = s.end
				r.add(changes, "Sprint end used for completion", 1, "")
			}
		}
		if s.State == "active" && (active == nil || s.start != nil && (active.start == nil || s.start.After(*active.start))) {
			active = s
		}
	}
	for _, s := range used {
		if s.State == "active" && s != active {
			s.State = "future"
			r.add(changes, "Other active sprints moved to future", 1, "")
		}
	}
	r.add(comes, "Sprints on Scrum boards", len(used), "")
	return used
}

func (p *importProject) saveSprints(ctx context.Context, tx pgx.Tx) error {
	if p.defs.sprint == "" {
		return nil
	}
	// Include pages saved before a restart. Keep just one list in memory.
	source := `SELECT i.id,i.number,o.data->'fields'->$3::text AS list FROM jira_originals o
 JOIN issues i ON i.id=o.issue_id WHERE i.project_id=$1 AND ` + access.VisibleIssue("i", "$2")
	rows, err := tx.Query(ctx, source+" ORDER BY i.number", p.id, p.admin, p.defs.sprint)
	if err != nil {
		return err
	}
	var issue int64
	var number int
	var raw []byte
	_, err = pgx.ForEachRow(rows, []any{&issue, &number, &raw}, func() error {
		if raw != nil {
			p.noteSprints(raw, p.project.Key+"-"+strconv.Itoa(number))
		}
		return nil
	})
	if err != nil {
		return err
	}
	var remote []string
	var local []int64
	for _, s := range p.planSprints() {
		var id int64
		err = tx.QueryRow(ctx, `INSERT INTO sprints(project_id,name,goal,state,start_at,end_at,completed_at)
 SELECT $1,$2,$3,$4,$5,$6,$7 WHERE $1 IN (SELECT visible_projects($8)) RETURNING id`,
			p.id, s.Name, s.Goal, s.State, s.start, s.end, s.completed, p.admin).Scan(&id)
		if err != nil {
			return err
		}
		remote = append(remote, strconv.FormatInt(s.ID, 10))
		local = append(local, id)
	}
	if len(local) == 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `WITH source AS (`+source+`), members AS (
 SELECT i.id AS issue,s.id AS sprint,s.state,a.pos FROM source i
 CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(i.list)='array' THEN i.list ELSE '[]' END)
 WITH ORDINALITY a(item,pos)
 JOIN unnest($4::text[],$5::bigint[]) m(remote,local) ON m.remote=a.item->>'id'
 JOIN sprints s ON s.id=m.local AND s.project_id=$1
 ), closed AS (
 INSERT INTO sprint_issues(issue_id,sprint_id,finished)
 SELECT DISTINCT i.id,m.sprint,st.category=$6 FROM members m JOIN issues i ON i.id=m.issue
 JOIN statuses st ON st.id=i.status_id WHERE m.state='closed'
 ), current_sprint AS (
 SELECT DISTINCT ON (issue) issue,sprint FROM members WHERE state<>'closed'
 ORDER BY issue,state,pos
 )
 UPDATE issues i SET sprint_id=c.sprint FROM current_sprint c WHERE i.id=c.issue AND `+access.VisibleIssue("i", "$2"),
		p.id, p.admin, p.defs.sprint, remote, local, string(metadata.Finished))
	return err
}
