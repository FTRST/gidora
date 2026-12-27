package fields

import (
	"context"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/metadata"
)

// Exists is SQL for whether the field with this ID exists for an issue. Every
// statement that shows or counts values needs it. Most fields exist everywhere,
// and that list is read once for each statement. It takes only SQL from the caller.
func Exists(field, issue string) string {
	return "(" + field + " IN (SELECT field_id FROM fields_everywhere) OR EXISTS (SELECT 1 FROM field_context(" +
		field + ", " + issue + ".project_id, " + issue + ".type_id)))"
}

// VisibleOption is SQL for whether the viewer may know the choice o: from a context
// of a project they see, or from an issue.
func VisibleOption(viewer string) string {
	return "(o.context_id IN (SELECT visible_contexts(" + viewer + ")) OR " + OnVisibleIssue(viewer) + ")"
}

// OnVisibleIssue is SQL for whether the viewer sees an issue with the choice o.
func OnVisibleIssue(viewer string) string {
	return `EXISTS (SELECT 1 FROM custom_values v JOIN issues i ON i.id = v.issue_id
		WHERE v.field_id = o.field_id AND v.option_id = o.id AND ` + Exists("v.field_id", "i") + " AND " + access.VisibleIssue("i", viewer) + ")"
}

// Use is what counts for a field in one project.
type Use struct {
	Field, Context int64
	types          []int
	Default        string // as in actions of workflows, empty for none
}

// Uses has them by project.
type Uses map[int64][]Use

// ReadUses finds the contexts of these fields in these projects in one query.
func ReadUses(ctx context.Context, db metadata.Querier, viewer string, projects, fields []int64) (Uses, error) {
	if len(fields) == 0 {
		return nil, nil
	}
	rows, err := db.Query(ctx, `SELECT p.id, c.field_id, c.id, c.type_ids, coalesce(c.default_value, '')
		FROM projects p CROSS JOIN unnest($3::bigint[]) AS f(id)
		CROSS JOIN LATERAL field_context(f.id, p.id, NULL) AS here(id) JOIN field_contexts c ON c.id = here.id
		WHERE p.id = ANY($2) AND p.id IN (SELECT visible_projects($1))`, viewer, projects, fields)
	if err != nil {
		return nil, err
	}
	all := Uses{}
	var project int64
	var u Use
	_, err = pgx.ForEachRow(rows, []any{&project, &u.Field, &u.Context, &u.types, &u.Default}, func() error {
		all[project] = append(all[project], u)
		return nil
	})
	return all, err
}

// Of returns what counts for each field that exists for this project and type.
func (all Uses) Of(project int64, kind int) map[int64]Use {
	out := map[int64]Use{}
	for _, u := range all[project] {
		if len(u.types) == 0 || slices.Contains(u.types, kind) {
			out[u.Field] = u
		}
	}
	return out
}

// Contexts lists the IDs, for Options.
func (all Uses) Contexts() []int64 {
	seen := map[int64]bool{}
	for _, list := range all {
		for _, u := range list {
			seen[u.Context] = true
		}
	}
	return slices.Collect(maps.Keys(seen))
}
