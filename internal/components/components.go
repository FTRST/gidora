// Package components manages the parts of a project, such as "Shop". What issues
// do with them is in the package issues.
package components

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/metadata"
)

// Rules for who gets new issues.
const (
	projectDefault = "PROJECT_DEFAULT"
	componentLead  = "COMPONENT_LEAD"
	projectLead    = "PROJECT_LEAD"
	unassigned     = "UNASSIGNED"
)

// Component is a part of a project.
type Component struct {
	ID, ProjectID           int64
	ProjectKey              string
	Name, Description, Rule string
	Lead                    *string
	// Assignee is who the rule names, or nil.
	Assignee *string
	// Assignable says that Assignee can have issues in the project now.
	Assignable bool
}

// Read returns the visible components for which where is true, by name. The caller
// writes where, about components c and projects p, with parameters from $2.
func Read(ctx context.Context, db metadata.Querier, viewer, where string, args ...any) ([]Component, error) {
	rows, err := db.Query(ctx, `WITH found AS (
			SELECT c.id, c.project_id, p.key, c.name, c.description, c.assignee_type, c.lead_account_id,
				CASE c.assignee_type WHEN 'COMPONENT_LEAD' THEN c.lead_account_id WHEN 'PROJECT_LEAD' THEN p.lead_account_id END AS assignee
			FROM components c JOIN projects p ON p.id = c.project_id
			WHERE p.id IN (SELECT visible_projects($1)) AND (`+where+`)
		), allowed AS MATERIALIZED (
			SELECT f.project_id, a.account_id FROM (SELECT DISTINCT project_id FROM found WHERE assignee IS NOT NULL) f
				CROSS JOIN LATERAL assignable_users(f.project_id, $1) AS a(account_id)
		)
		SELECT f.id, f.project_id, f.key, f.name, f.description, f.assignee_type, f.lead_account_id, f.assignee,
			f.assignee IS NOT NULL AND EXISTS (SELECT 1 FROM allowed a WHERE a.project_id = f.project_id AND a.account_id = f.assignee)
		FROM found f ORDER BY lower(f.name), f.id`, append([]any{viewer}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (c Component, err error) {
		return c, row.Scan(&c.ID, &c.ProjectID, &c.ProjectKey, &c.Name, &c.Description, &c.Rule, &c.Lead, &c.Assignee, &c.Assignable)
	})
}

// Self is the address of the component.
func Self(origin string, id int64) string {
	return origin + "/rest/api/3/component/" + strconv.FormatInt(id, 10)
}

// Key names c in lists of an issue.
func (c Component) Key() (int64, string) { return c.ID, c.Name }

// Short is what issues say about c.
func (c Component) Short(origin string) api.ProjectComponent {
	return api.ProjectComponent{Self: new(Self(origin, c.ID)), Id: new(strconv.FormatInt(c.ID, 10)), Name: &c.Name, Description: &c.Description}
}

// full also names the lead and who gets new issues.
func (c Component) full(origin string, viewer auth.User, people map[string]auth.User) api.ProjectComponent {
	person := func(id *string) *api.User {
		if id == nil {
			return nil
		}
		return new(people[*id].API(origin, viewer))
	}
	out := c.Short(origin)
	out.Project, out.ProjectId = &c.ProjectKey, &c.ProjectID
	out.Lead, out.Assignee = person(c.Lead), person(c.Assignee)
	out.AssigneeType = new(api.ProjectComponentAssigneeType(c.Rule))
	valid := c.Assignable || c.Rule == projectDefault || c.Rule == unassigned
	out.IsAssigneeTypeValid = &valid
	out.RealAssigneeType = new(api.ProjectComponentRealAssigneeType(projectDefault))
	if valid {
		out.RealAssigneeType, out.RealAssignee = new(api.ProjectComponentRealAssigneeType(c.Rule)), out.Assignee
	}
	return out
}

// render returns all in the API's format.
func render(ctx context.Context, db metadata.Querier, origin string, viewer auth.User, all []Component) ([]api.ProjectComponent, error) {
	var ids []string
	for _, c := range all {
		for _, id := range []*string{c.Lead, c.Assignee} {
			if id != nil {
				ids = append(ids, *id)
			}
		}
	}
	people, err := auth.ReadUsers(ctx, db, ids)
	out := make([]api.ProjectComponent, len(all))
	for n, c := range all {
		out[n] = c.full(origin, viewer, people)
	}
	return out, err
}

// counts returns how many visible issues have each component.
func counts(ctx context.Context, db metadata.Querier, viewer string, all []Component) (map[int64]int64, error) {
	ids := make([]int64, len(all))
	for n, c := range all {
		ids[n] = c.ID
	}
	rows, err := db.Query(ctx, `SELECT ic.component_id, count(*) FROM issue_components ic JOIN issues i ON i.id = ic.issue_id
		WHERE ic.component_id = ANY($2) AND `+access.InProject("i")+` AND `+access.VisibleIssue("i", "$1")+` GROUP BY 1`, viewer, ids)
	if err != nil {
		return nil, err
	}
	out := map[int64]int64{}
	var id, n int64
	_, err = pgx.ForEachRow(rows, []any{&id, &n}, func() error { out[id] = n; return nil })
	return out, err
}
