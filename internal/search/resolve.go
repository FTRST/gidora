package search

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
	"github.com/occupysaas/gidora/internal/metadata"
)

// Resolve all references of one kind together, even in a long IN list.
const projectLookup = `
 SELECT DISTINCT ON (v) v, p.id::text FROM unnest($2::text[]) v
 JOIN projects p ON p.id::text = v OR p.id = project_with_key(upper(v)) OR lower(p.name) = lower(v)
 WHERE p.id IN (SELECT visible_projects($1))
 ORDER BY v, (p.id::text = v) DESC, (p.id = project_with_key(upper(v))) DESC NULLS LAST, p.id`

const issueLookup = `
 SELECT v, i.id::text FROM unnest($2::text[]) v
 JOIN issues i ON i.id = CASE WHEN v ~ '^[0-9]+$' AND pg_input_is_valid(v, 'bigint') THEN v::bigint END OR
   (v ~ '^[a-zA-Z][a-zA-Z0-9]*-[0-9]+$' AND i.project_id = project_with_key(upper(split_part(v,'-',1)))
     AND i.number = CASE WHEN pg_input_is_valid(split_part(v,'-',2), 'integer') THEN split_part(v,'-',2)::integer END)
 WHERE i.project_id IN (SELECT visible_projects($1))`

// People named on a visible issue may have left its project since. Only
// administrators can name someone else by email address, because others could
// use this to find out addresses.
const personLookup = `
 SELECT DISTINCT ON (v) v, u.account_id FROM unnest($2::text[]) v
 JOIN users u ON u.account_id = v OR lower(u.display_name) = lower(v) OR lower(u.email) = lower(v)
   AND (u.account_id = $1 OR EXISTS (SELECT 1 FROM users a WHERE a.account_id = $1 AND a.administrator))
 WHERE u.account_id IN (SELECT visible_users($1))
    OR EXISTS (SELECT 1 FROM issues i WHERE i.project_id IN (SELECT visible_projects($1))
               AND u.account_id IN (i.assignee_account_id, i.reporter_account_id))
 ORDER BY v, (u.account_id = v) DESC, (lower(u.display_name) = lower(v)) DESC, u.account_id`

type references struct {
	custom                   map[jql.Field]fields.Field
	options                  map[int64][]fields.Option
	projects, issues, people map[string]string
	statuses                 []metadata.Status
}

func (refs references) forField(field jql.Field) map[string]string {
	switch refs.custom[field].Kind {
	case "userpicker", "multiuserpicker":
		return refs.people
	}
	switch field {
	case "project":
		return refs.projects
	case "key":
		return refs.issues
	case "assignee", "reporter", "watcher":
		return refs.people
	}
	return nil
}

func resolve(ctx context.Context, tx pgx.Tx, viewer string, q *jql.Query) (references, error) {
	choices := map[int64]bool{}
	refs := references{custom: q.Custom, projects: map[string]string{}, issues: map[string]string{}, people: map[string]string{}}
	var collect func(*jql.Expr)
	collect = func(e *jql.Expr) {
		if e == nil {
			return
		}
		collect(e.Left)
		collect(e.Right)
		if f := q.Custom[e.Field]; f.Choices() && e.Values[0].Kind != jql.Empty {
			choices[f.ID] = true
		}
		if group := refs.forField(e.Field); group != nil {
			for _, v := range e.Values {
				if v.Kind != jql.Empty && v.Kind != jql.CurrentUser {
					group[v.Text] = ""
				}
			}
		}
	}
	collect(q.Where)
	for _, batch := range []struct {
		sql   string
		group map[string]string
	}{{projectLookup, refs.projects}, {issueLookup, refs.issues}, {personLookup, refs.people}} {
		if len(batch.group) == 0 {
			continue
		}
		values := slices.Collect(maps.Keys(batch.group))
		rows, err := tx.Query(ctx, batch.sql, viewer, values)
		if err != nil {
			return refs, err
		}
		var value, id string
		_, err = pgx.ForEachRow(rows, []any{&value, &id}, func() error { batch.group[value] = id; return nil })
		if err != nil {
			return refs, err
		}
	}
	var err error
	refs.options, err = fields.Options(ctx, tx, slices.Collect(maps.Keys(choices)))
	if err != nil {
		return refs, err
	}
	refs.statuses, err = metadata.ReadStatuses(ctx, tx)
	return refs, err
}

func (b *builder) value(field jql.Field, v jql.Value) (any, error) {
	invalid := httpapi.Fail(400, fmt.Sprintf("line %d, column %d: unknown or invalid value for %s", v.Pos.Line, v.Pos.Column, field))
	if v.Kind == jql.CurrentUser {
		return b.viewer, nil
	}
	if group := b.refs.forField(field); group != nil {
		id := group[v.Text]
		if id == "" {
			return nil, invalid
		}
		if field == "project" || field == "key" {
			return strconv.ParseInt(id, 10, 64)
		}
		return id, nil
	}
	f := b.refs.custom[field]
	switch f.Kind {
	case "float":
		return v.Text, nil
	case "datepicker":
		field = "duedate"
	case "select", "multiselect":
		var id string
		for _, o := range b.refs.options[f.ID] {
			if o.Id == v.Text {
				return strconv.ParseInt(o.Id, 10, 64)
			}
			if strings.EqualFold(o.Value, v.Text) {
				id = o.Id
			}
		}
		if id == "" {
			return nil, invalid
		}
		return strconv.ParseInt(id, 10, 64)
	}
	switch field {
	case "labels":
		return v.Text, nil
	case "created", "updated", "duedate":
		date, ok := dateValue(b.now, v)
		if !ok {
			return nil, invalid
		}
		if field == "duedate" {
			date = date.Truncate(24 * time.Hour)
		}
		return date, nil
	case "status":
		if s, ok := metadata.FindStatus(b.refs.statuses, v.Text); ok {
			return s.ID, nil
		}
	case "type", "priority":
		list := metadata.Types
		if field == "priority" {
			list = metadata.Priorities
		}
		for _, e := range list {
			if strconv.Itoa(e.ID) == v.Text || strings.EqualFold(e.Name, v.Text) {
				if field == "priority" {
					// Smaller priority IDs mean higher priority.
					return -e.ID, nil
				}
				return e.ID, nil
			}
		}
	case "statusCategory":
		if c, ok := metadata.FindCategory(v.Text); ok {
			return string(c), nil
		}
	case "resolution":
		r := metadata.Finished.Resolution("")
		if v.Text == *r.Id || strings.EqualFold(*r.Name, v.Text) {
			return string(metadata.Finished), nil
		}
	}
	return nil, invalid
}

func dateValue(now time.Time, v jql.Value) (time.Time, bool) {
	if v.Kind == jql.Date {
		layout := time.DateOnly
		if strings.Contains(v.Text, " ") {
			layout += " 15:04"
		}
		d, err := time.Parse(layout, strings.ReplaceAll(v.Text, "/", "-"))
		return d, err == nil && d.Year() > 0
	}
	last := len(v.Text) - 1
	n, err := strconv.ParseInt(v.Text[:last], 10, 64)
	unit := map[byte]time.Duration{'w': 7 * 24 * time.Hour, 'd': 24 * time.Hour, 'h': time.Hour, 'm': time.Minute}[v.Text[last]]
	delta := time.Duration(n) * unit
	return now.Add(delta), err == nil && int64(delta/unit) == n
}
