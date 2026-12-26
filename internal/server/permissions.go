package server

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
)

type permissions struct{ *issues.Service }

func describe(p access.Permission) api.UserPermission {
	kind := api.UserPermissionTypePROJECT
	if p.Global() {
		kind = api.UserPermissionTypeGLOBAL
	}
	return api.UserPermission{Key: new(string(p)), Name: new(p.Name()), Type: &kind}
}

func allPermissions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	out := map[string]api.UserPermission{}
	for _, p := range access.All() {
		out[string(p)] = describe(p)
	}
	httpapi.JSON(w, 200, api.Permissions{Permissions: &out})
	return nil
}

func (s permissions) mine(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q, err := url.ParseQuery(r.URL.RawQuery)
	invalid := httpapi.Fail(400, "Send one project or issue ID or key, or none.")
	if err != nil {
		return invalid
	}
	keys := access.All()
	if q.Has("permissions") {
		keys = nil
		for _, key := range strings.Split(strings.Join(q["permissions"], ","), ",") {
			p := access.Permission(strings.TrimSpace(key))
			if p.Name() == "" {
				return httpapi.Fail(400, "Choose known permissions.")
			}
			keys = append(keys, p)
		}
		q.Del("permissions")
	}
	if len(q) > 1 {
		return invalid
	}
	var at issues.Ref // an ID of 0 means none
	for name, values := range q {
		if len(values) != 1 || values[0] == "" {
			return invalid
		}
		switch name {
		case "projectId", "projectKey":
			p, err := s.Projects.Find(r.Context(), u, strings.ToUpper(values[0]))
			if err != nil {
				return err
			}
			at.ProjectID = p.ID
		case "issueId", "issueKey":
			at, err = s.Named(r.Context(), u, values[0])
			if err != nil {
				return err
			}
		default:
			return invalid
		}
	}
	var grants []string
	if at.ProjectID != 0 || slices.ContainsFunc(keys, func(p access.Permission) bool { return !p.Global() }) {
		grants, err = s.grants(r, u, at)
		if err != nil {
			return err
		}
	}
	out := map[string]api.UserPermission{}
	for _, p := range keys {
		info := describe(p)
		granted := p.Global() && p.Allows(u.Administrator, nil)
		if !p.Global() {
			granted = len(grants) > 0 && p.Allows(u.Administrator, grants)
		}
		info.HavePermission = &granted
		out[string(p)] = info
	}
	httpapi.JSON(w, 200, api.Permissions{Permissions: &out})
	return nil
}

func (s permissions) grants(r *http.Request, u auth.User, at issues.Ref) ([]string, error) {
	// Without a context, a single project granting a permission is enough.
	rows, err := s.DB.Query(r.Context(), `SELECT DISTINCT coalesce(g.permission, '') FROM visible_projects($1) AS p(id)
		LEFT JOIN LATERAL (
			SELECT permission FROM project_permissions WHERE project_id = p.id AND account_id = $1
			UNION ALL
			SELECT permission FROM issue_permissions WHERE issue_id = $3 AND project_id = p.id AND account_id = $1
		) g ON true
		WHERE ($2::bigint = 0 OR p.id = $2) AND ($3::bigint=0 OR EXISTS (SELECT 1 FROM issues i WHERE i.id=$3 AND `+access.VisibleIssue("i", "$1")+`))`, u.AccountID, at.ProjectID, at.ID)
	if err != nil {
		return nil, err
	}
	grants, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if at.ProjectID != 0 && len(grants) == 0 {
		return nil, httpapi.Fail(404, "The project was not found.")
	}
	return grants, nil
}

func valuesOf[T any](items *[]T) []T {
	if items == nil {
		return nil
	}
	return *items
}

func (s permissions) bulk(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.BulkPermissionsRequestBean](w, r)
	if err != nil {
		return err
	}
	viewer := u.AccountID
	if in.AccountId != nil && *in.AccountId != viewer {
		if !access.Administer.Allows(u.Administrator, nil) {
			return httpapi.Fail(403, "Only administrators can check another account.")
		}
		err = s.DB.QueryRow(r.Context(), `SELECT account_id, administrator FROM users
			WHERE account_id = $1 AND active AND account_id IN (SELECT visible_users($2))
			AND EXISTS (SELECT 1 FROM users WHERE account_id = $2 AND active AND administrator)`, *in.AccountId, viewer).Scan(&u.AccountID, &u.Administrator)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.Fail(404, "The person was not found.")
		}
		if err != nil {
			return err
		}
	}
	out := api.BulkPermissionGrants{GlobalPermissions: []string{}, ProjectPermissions: []api.BulkProjectPermissionGrants{}}
	invalid := httpapi.Fail(400, "Choose known permissions in the right scope and send positive project or issue IDs.")
	globals := valuesOf(in.GlobalPermissions)
	checks := len(globals)
	for _, key := range globals {
		p := access.Permission(key)
		if !p.Global() {
			return invalid
		}
		if p.Allows(u.Administrator, nil) && !slices.Contains(out.GlobalPermissions, key) {
			out.GlobalPermissions = append(out.GlobalPermissions, key)
		}
	}
	groups := valuesOf(in.ProjectPermissions)
	var projects, issues []int64
	var keys []string
	requested := map[string]*api.BulkProjectPermissionGrants{}
	for _, group := range groups {
		projectIDs, issueIDs := valuesOf(group.Projects), valuesOf(group.Issues)
		if len(group.Permissions) == 0 || len(projectIDs)+len(issueIDs) == 0 {
			return invalid
		}
		checks += len(group.Permissions) * (len(projectIDs) + len(issueIDs))
		if checks > 10000 {
			return httpapi.Fail(400, "Send at most 10000 permission checks.")
		}
		for _, key := range group.Permissions {
			p := access.Permission(key)
			if p.Name() == "" || p.Global() {
				return invalid
			}
			if requested[key] == nil {
				keys = append(keys, key)
				requested[key] = &api.BulkProjectPermissionGrants{Permission: key}
			}
			g := requested[key]
			g.Projects = append(g.Projects, projectIDs...)
			g.Issues = append(g.Issues, issueIDs...)
		}
		projects = append(projects, projectIDs...)
		issues = append(issues, issueIDs...)
	}
	nonpositive := func(id int64) bool { return id <= 0 }
	if checks == 0 || checks > 10000 || slices.ContainsFunc(projects, nonpositive) || slices.ContainsFunc(issues, nonpositive) {
		return invalid
	}
	if len(groups) == 0 {
		httpapi.JSON(w, 200, out)
		return nil
	}
	// Resolve all requested IDs together. A hidden ID is absent just like a missing one.
	rows, err := s.DB.Query(r.Context(), `SELECT x.id, x.issue, ARRAY(
			SELECT permission FROM project_permissions g WHERE g.project_id = x.project_id AND g.account_id = $2
			UNION
			SELECT permission FROM issue_permissions g WHERE x.issue AND g.issue_id = x.id AND g.account_id = $2)
		FROM (
			SELECT id, false AS issue, id AS project_id FROM projects WHERE id = ANY($3)
			UNION ALL
			SELECT id, true, project_id FROM issues WHERE id = ANY($4) AND `+access.VisibleIssue("issues", "$1")+` AND `+access.VisibleIssue("issues", "$2")+`
		) x
		WHERE x.project_id IN (SELECT visible_projects($1)) AND x.project_id IN (SELECT visible_projects($2))`, viewer, u.AccountID, projects, issues)
	if err != nil {
		return err
	}
	defer rows.Close()
	projectGrants, issueGrants := map[int64][]string{}, map[int64][]string{}
	for rows.Next() {
		var id int64
		var issue bool
		var keys []string
		if err := rows.Scan(&id, &issue, &keys); err != nil {
			return err
		}
		if issue {
			issueGrants[id] = keys
		} else {
			projectGrants[id] = keys
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, key := range keys {
		g := requested[key]
		g.Projects = grantedIDs(g.Projects, projectGrants, access.Permission(key), u.Administrator)
		g.Issues = grantedIDs(g.Issues, issueGrants, access.Permission(key), u.Administrator)
		if len(g.Projects)+len(g.Issues) > 0 {
			out.ProjectPermissions = append(out.ProjectPermissions, *g)
		}
	}
	httpapi.JSON(w, 200, out)
	return nil
}

func grantedIDs(ids []int64, grants map[int64][]string, p access.Permission, admin bool) []int64 {
	out := []int64{}
	seen := map[int64]bool{}
	for _, id := range ids {
		keys, visible := grants[id]
		if visible && !seen[id] && p.Allows(admin, keys) {
			out = append(out, id)
			seen[id] = true
		}
	}
	return out
}
