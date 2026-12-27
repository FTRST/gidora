package search

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
	"github.com/occupysaas/gidora/internal/metadata"
)

// countable is SQL about a field: the values of an issue i as text, the name of
// a value c.value, and the key of its project if others can have the same name.
// Whoever sees an issue can see the names of its values.
type countable struct{ values, name, project string }

const personName = "(SELECT u.display_name FROM users u WHERE u.account_id = c.value)"
const versionName = "(SELECT v.name FROM versions v WHERE v.id = c.value::bigint)"
const versionProject = "(SELECT p.key FROM versions v JOIN projects p ON p.id = v.project_id WHERE v.id = c.value::bigint)"

var countables = map[jql.Field]countable{
	"project":         {"SELECT i.project_id::text", "(SELECT p.name FROM projects p WHERE p.id = c.value::bigint)", ""},
	"type":            {"SELECT i.type_id::text", "(SELECT t.name FROM issue_types t WHERE t.id = c.value::bigint)", ""},
	"status":          {"SELECT i.status_id::text", "(SELECT s.name FROM statuses s WHERE s.id = c.value::bigint)", ""},
	"priority":        {"SELECT i.priority_id::text", "c.value", ""}, // CountValues has the names.
	"resolution":      {"SELECT r.resolution_id::text FROM issue_resolutions r WHERE r.issue_id = i.id", "(SELECT r.name FROM resolutions r WHERE r.id = c.value::bigint)", ""},
	"assignee":        {"SELECT i.assignee_account_id", personName, ""},
	"reporter":        {"SELECT i.reporter_account_id", personName, ""},
	"labels":          {"SELECT unnest(i.labels)", "c.value", ""},
	"component":       {"SELECT l.component_id::text FROM issue_components l WHERE l.issue_id = i.id", "(SELECT p.name FROM components p WHERE p.id = c.value::bigint)", "(SELECT p.key FROM components x JOIN projects p ON p.id = x.project_id WHERE x.id = c.value::bigint)"},
	"fixVersion":      {"SELECT l.version_id::text FROM issue_versions l WHERE l.issue_id = i.id AND l.fixes", versionName, versionProject},
	"affectedVersion": {"SELECT l.version_id::text FROM issue_versions l WHERE l.issue_id = i.id AND NOT l.fixes", versionName, versionProject},
}

// customCountable reads the ID of the field from $3.
func customCountable(f fields.Field) (countable, bool) {
	column, name := "v.account_id", personName
	if f.Choices() {
		column, name = "v.option_id::text", "(SELECT o.value FROM custom_options o WHERE o.id = c.value::bigint)"
	} else if f.Kind != "userpicker" && f.Kind != "multiuserpicker" {
		return countable{}, false
	}
	return countable{"SELECT " + column + " FROM custom_values v WHERE v.issue_id = i.id AND v.field_id = $3 AND " + fields.Exists("v.field_id", "i"), name, ""}, true
}

// CountValues says how many of the issues that a query finds for u have each value
// of a field. It names the most frequent values, up to limit, and adds up the rest.
func CountValues(ctx context.Context, db *pgxpool.Pool, u auth.User, query, field string, limit int32) (api.IssueCounts, error) {
	out := api.IssueCounts{Values: []api.IssueCount{}}
	err := read(ctx, db, func(tx pgx.Tx, all []fields.Field) error {
		catalog := jql.NewCatalog(all, u.Administrator)
		of, ok := catalog.Find(field)
		sql, known := countables[of]
		args := []any{u.AccountID, limit}
		if custom := catalog.Custom(of); custom.ID != 0 {
			sql, known = customCountable(custom)
			args = append(args, custom.ID)
		}
		if !ok || !known {
			return httpapi.Invalid(map[string]string{"field": "Choose one field with a list of values, such as status, assignee or labels."})
		}
		q, err := catalog.Parse(query)
		if err != nil {
			return httpapi.Fail(400, err.Error())
		}
		refs, err := resolve(ctx, tx, u.AccountID, q)
		if err != nil {
			return err
		}
		f := &Filter{viewer: u.AccountID, refs: refs, where: q.Where, now: time.Now().UTC()}
		filter, more, err := f.After(len(args) - 1)
		if err != nil {
			return err
		}
		out.Jql = (&jql.Query{Where: q.Where}).String()
		// An issue can have several values, or none.
		rows, err := planned{tx}.Query(ctx, `WITH found AS MATERIALIZED (
				SELECT i.id, x.value FROM issues i LEFT JOIN LATERAL (`+sql.values+`) AS x(value) ON true
				WHERE `+access.VisibleIssue("i", "$1")+filter+`),
			counts AS (SELECT value, count(*) AS n FROM found WHERE value IS NOT NULL GROUP BY value),
			top AS (SELECT * FROM counts ORDER BY n DESC, value LIMIT $2),
			rest AS (SELECT count(DISTINCT id) AS n FROM found WHERE value IS NOT NULL AND value NOT IN (SELECT value FROM top))
			SELECT (SELECT count(DISTINCT id) FROM found), (SELECT count(*) FROM found WHERE value IS NULL),
				rest.n, (SELECT count(*) FROM counts) - (SELECT count(*) FROM top),
				c.value, c.n, `+sql.name+`, `+orNull(sql.project)+`
			FROM rest LEFT JOIN top c ON true ORDER BY c.n DESC, lower(`+sql.name+`), c.value`, append(args, more...)...)
		if err != nil {
			return err
		}
		var empty, others, otherValues int64
		var value, name, project *string
		var n *int64
		_, err = pgx.ForEachRow(rows, []any{&out.Total, &empty, &others, &otherValues, &value, &n, &name, &project}, func() error {
			if value == nil {
				return nil
			}
			if of == "priority" {
				id, _ := strconv.Atoi(*value)
				*name = metadata.ByID(metadata.Priorities, id).Name
			}
			out.Values = append(out.Values, api.IssueCount{Name: *name, Count: *n, Jql: string(of) + " = " + jql.Quote(*value), Project: project})
			return nil
		})
		if empty > 0 {
			out.Empty = &api.IssuesWithoutValue{Count: empty, Jql: string(of) + " IS EMPTY"}
		}
		if others > 0 {
			out.Others = &api.IssuesWithOtherValues{Count: others, Values: otherValues}
		}
		return err
	})
	return out, err
}

func orNull(sql string) string {
	if sql == "" {
		return "NULL::text"
	}
	return sql
}
