package filters

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// maxShares is how many entries the sharing of one filter can have.
const maxShares = 50

// Share says whom a filter is shared with: a project, a role in one, a group, or
// everyone signed in if all are empty.
type Share struct {
	Project, Role int64
	Group         string
}

func refuse(message string) error {
	return httpapi.Invalid(map[string]string{"sharePermissions": message})
}

// fromList gives the entries of a filter the form that adding one of them has.
func fromList(list []api.SharePermission) []api.SharePermissionInputBean {
	out := make([]api.SharePermissionInputBean, len(list))
	for i, p := range list {
		out[i].Type = api.SharePermissionInputBeanType(p.Type)
		if p.Project != nil {
			out[i].ProjectId = p.Project.Id
		}
		if p.Role != nil && p.Role.Id != nil {
			out[i].ProjectRoleId = new(strconv.FormatInt(*p.Role.Id, 10))
		}
		if p.Group != nil {
			out[i].GroupId = p.Group.GroupId
			if out[i].GroupId == nil {
				out[i].Groupname = p.Group.Name
			}
		}
	}
	return out
}

func number(text *string) int64 {
	if text == nil {
		return 0
	}
	id, err := strconv.ParseInt(*text, 10, 64)
	if err != nil {
		return 0
	}
	return id
}

// resolveShares checks entries that u wants a filter to have, and locks what they
// name against deletion: projects, groups and roles, in the order of their IDs.
func resolveShares(ctx context.Context, tx pgx.Tx, u auth.User, in []api.SharePermissionInputBean) ([]Share, error) {
	if len(in) > maxShares {
		return nil, refuse("Share with at most 50 projects, roles and groups.")
	}
	out := make([]Share, len(in))
	projects, roles, groups, names := []int64{}, []int64{}, []string{}, []string{}
	for i, p := range in {
		if p.Rights != nil && *p.Rights != 1 {
			return nil, refuse("Only viewing is allowed. Leave out rights, or use 1.")
		}
		switch p.Type {
		case api.SharePermissionInputBeanTypeProject, api.SharePermissionInputBeanTypeProjectRole:
			out[i].Project = number(p.ProjectId)
			if out[i].Project < 1 {
				return nil, refuse("Give the ID of a project.")
			}
			projects = append(projects, out[i].Project)
			// A role narrows the sharing, whatever the type says: answers have the type project for both.
			if p.ProjectRoleId != nil || p.Type == api.SharePermissionInputBeanTypeProjectRole {
				out[i].Role = number(p.ProjectRoleId)
				if out[i].Role < 1 {
					return nil, refuse("Give the ID of a role.")
				}
				roles = append(roles, out[i].Role)
			}
		case api.SharePermissionInputBeanTypeGroup:
			if (p.GroupId == nil) == (p.Groupname == nil) {
				return nil, refuse("Give either the ID or the name of a group.")
			}
			if p.GroupId != nil {
				groups = append(groups, *p.GroupId)
			} else {
				names = append(names, *p.Groupname)
			}
		case api.SharePermissionInputBeanTypeAuthenticated, "loggedin":
			if len(in) > 1 {
				return nil, refuse("Everyone who is signed in includes all others. Share with nobody else.")
			}
		case api.SharePermissionInputBeanTypeGlobal:
			return nil, refuse("Everyone must sign in. Use authenticated.")
		default:
			return nil, refuse("Use project, projectRole, group or authenticated.")
		}
	}
	found, err := lockIDs[int64](ctx, tx, `SELECT p.id FROM projects p WHERE p.id = ANY($1)
		AND p.id IN (SELECT visible_projects($2)) ORDER BY p.id FOR KEY SHARE`, projects, u.AccountID)
	if err != nil {
		return nil, err
	}
	for _, id := range projects {
		if !slices.Contains(found, id) {
			return nil, refuse("Choose a project that you can see.")
		}
	}
	rows, err := tx.Query(ctx, "SELECT id::text, name FROM groups WHERE id::text = ANY($1) OR name = ANY($2) ORDER BY id FOR KEY SHARE", groups, names)
	if err != nil {
		return nil, err
	}
	byID, byName := map[string]bool{}, map[string]string{}
	var id, name string
	if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		byID[id], byName[name] = true, id
		return nil
	}); err != nil {
		return nil, err
	}
	if found, err = lockIDs[int64](ctx, tx, "SELECT id FROM roles WHERE id = ANY($1) ORDER BY id FOR KEY SHARE", roles); err != nil {
		return nil, err
	}
	for _, id := range roles {
		if !slices.Contains(found, id) {
			return nil, refuse("Choose an existing role.")
		}
	}
	for i, p := range in {
		if p.Type != api.SharePermissionInputBeanTypeGroup {
			continue
		}
		if p.GroupId != nil {
			out[i].Group = *p.GroupId
		} else {
			out[i].Group = byName[*p.Groupname]
		}
		if !byID[out[i].Group] {
			return nil, refuse("Choose an existing group.")
		}
	}
	return out, nil
}

func lockIDs[T any](ctx context.Context, tx pgx.Tx, query string, args ...any) ([]T, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[T])
}

func insertShare(ctx context.Context, tx pgx.Tx, filter int64, p Share) error {
	_, err := tx.Exec(ctx, `INSERT INTO filter_shares (filter_id, project_id, role_id, group_id)
		VALUES ($1, nullif($2::bigint, 0), nullif($3::bigint, 0), nullif($4::text, '')::uuid)
		ON CONFLICT ON CONSTRAINT filter_shares_once DO NOTHING`, filter, p.Project, p.Role, p.Group)
	return err
}

// replaceShares gives a locked filter exactly these entries. Those that stay keep their IDs.
func replaceShares(ctx context.Context, tx pgx.Tx, filter int64, want []Share) error {
	rows, err := tx.Query(ctx, "SELECT id, coalesce(project_id, 0), coalesce(role_id, 0), coalesce(group_id::text, '') FROM filter_shares WHERE filter_id = $1", filter)
	if err != nil {
		return err
	}
	gone := []int64{}
	var id int64
	var p Share
	if _, err := pgx.ForEachRow(rows, []any{&id, &p.Project, &p.Role, &p.Group}, func() error {
		if !slices.Contains(want, p) {
			gone = append(gone, id)
		}
		return nil
	}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM filter_shares WHERE id = ANY($1)", gone); err != nil {
		return err
	}
	for _, p := range want {
		if err := insertShare(ctx, tx, filter, p); err != nil {
			return err
		}
	}
	return nil
}

// DashboardShares checks the same grants as filters and locks their targets.
func DashboardShares(ctx context.Context, tx pgx.Tx, u auth.User, list []api.SharePermission) ([]Share, error) {
	for _, p := range list {
		if p.Role != nil && p.Role.Id == nil {
			return nil, refuse("Give the ID of a role.")
		}
	}
	return resolveShares(ctx, tx, u, fromList(list))
}

// readShares returns whom these filters are shared with. Projects that u can't see
// are left out, except in the filters of all, where they come without a name.
func readShares(ctx context.Context, tx pgx.Tx, origin string, u auth.User, ids, all []int64) (map[int64][]api.SharePermission, error) {
	return permissions(ctx, tx, origin, u, ids, all, "filter_shares", "filter_id")
}

// ReadDashboardShares applies the same project redaction to dashboards.
func ReadDashboardShares(ctx context.Context, tx pgx.Tx, origin string, u auth.User, ids, all []int64) (map[int64][]api.SharePermission, error) {
	return permissions(ctx, tx, origin, u, ids, all, "dashboard_shares", "dashboard_id")
}

func permissions(ctx context.Context, tx pgx.Tx, origin string, u auth.User, ids, all []int64, table, column string) (map[int64][]api.SharePermission, error) {
	rows, err := tx.Query(ctx, `SELECT s.`+column+`, s.id, s.project_id IS NOT NULL, p.id, p.key, p.name,
			r.id, r.name, r.description, g.id::text, g.name
		FROM `+table+` s LEFT JOIN projects p ON p.id = s.project_id AND p.id IN (SELECT visible_projects($1))
		LEFT JOIN roles r ON r.id = s.role_id LEFT JOIN groups g ON g.id = s.group_id
		WHERE s.`+column+` = ANY($2) AND (s.project_id IS NULL OR p.id IS NOT NULL OR s.`+column+` = ANY($3))
		ORDER BY s.id`, u.AccountID, ids, all)
	if err != nil {
		return nil, err
	}
	out := map[int64][]api.SharePermission{}
	for rows.Next() {
		var filter, id int64
		var inProject bool
		var projectID, roleID *int64
		var key, project, role, about, groupID, group *string
		if err := rows.Scan(&filter, &id, &inProject, &projectID, &key, &project, &roleID, &role, &about, &groupID, &group); err != nil {
			return nil, err
		}
		p := api.SharePermission{Id: &id, Type: api.SharePermissionTypeLoggedin}
		switch {
		case groupID != nil:
			p.Type = api.SharePermissionTypeGroup
			p.Group = &api.GroupName{GroupId: groupID, Name: group, Self: new(origin + "/rest/api/3/group?groupId=" + *groupID)}
		case projectID != nil:
			self := fmt.Sprintf("%s/rest/api/3/project/%d", origin, *projectID)
			p.Type = api.SharePermissionTypeProject
			p.Project = &api.Project{Id: new(strconv.FormatInt(*projectID, 10)), Key: key, Name: project, Self: &self}
			if roleID != nil {
				p.Role = &api.ProjectRole{Id: roleID, Name: role, Description: about, Self: new(fmt.Sprintf("%s/role/%d", self, *roleID))}
			}
		case inProject:
			p.Type = api.SharePermissionTypeProjectUnknown
		}
		out[filter] = append(out[filter], p)
	}
	return out, rows.Err()
}

// shares answers with the whole list or with one entry of it.
func (s service) shares(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := filterID(r)
	if err != nil {
		return err
	}
	var f api.Filter
	err = s.view(r.Context(), func(tx pgx.Tx) (err error) {
		f, err = s.readOne(r.Context(), tx, r, u, id)
		return err
	})
	if err != nil {
		return err
	}
	wanted := r.PathValue("permissionId")
	if wanted == "" {
		httpapi.JSON(w, 200, f.SharePermissions)
		return nil
	}
	for _, p := range *f.SharePermissions {
		if strconv.FormatInt(*p.Id, 10) == wanted {
			httpapi.JSON(w, 200, p)
			return nil
		}
	}
	return missingShare
}

var missingShare = httpapi.Fail(404, "The filter isn't shared like this.")

func (s service) addShare(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := filterID(r)
	if err != nil {
		return err
	}
	in, readErr := httpapi.Read[api.SharePermissionInputBean](w, r)
	ctx := r.Context()
	var f api.Filter
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		err := lockOwn(ctx, tx, u, id)
		if err == notOwner {
			return httpapi.Fail(400, notOwner.Message) // as published
		}
		if err != nil {
			return err
		}
		if readErr != nil {
			return readErr
		}
		added, err := resolveShares(ctx, tx, u, []api.SharePermissionInputBean{in})
		if err != nil {
			return err
		}
		if added[0] == (Share{}) {
			err = replaceShares(ctx, tx, id, added)
		} else {
			var everyone bool
			var count int
			if err := tx.QueryRow(ctx, `SELECT count(*), coalesce(bool_or(project_id IS NULL AND group_id IS NULL), false)
				FROM filter_shares WHERE filter_id = $1`, id).Scan(&count, &everyone); err != nil {
				return err
			}
			if everyone {
				return refuse("First stop sharing with everyone who is signed in.")
			}
			if count >= maxShares {
				return refuse("Share with at most 50 projects, roles and groups.")
			}
			err = insertShare(ctx, tx, id, added[0])
		}
		if err != nil {
			return err
		}
		f, err = s.readOne(ctx, tx, r, u, id)
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 201, f.SharePermissions)
	return nil
}

func (s service) removeShare(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := filterID(r)
	if err != nil {
		return err
	}
	entry, err := strconv.ParseInt(r.PathValue("permissionId"), 10, 64)
	if err != nil {
		return missingShare
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := lockOwn(ctx, tx, u, id); err != nil {
			if errors.Is(err, notOwner) {
				return missing() // as published
			}
			return err
		}
		tag, err := tx.Exec(ctx, "DELETE FROM filter_shares WHERE filter_id = $1 AND id = $2", id, entry)
		if err == nil && tag.RowsAffected() == 0 {
			return missingShare
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s service) scope(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var everyone bool
	if err := s.DB.QueryRow(r.Context(), "SELECT share_filters FROM users WHERE account_id = $1", u.AccountID).Scan(&everyone); err != nil {
		return err
	}
	writeScope(w, everyone)
	return nil
}

func (s service) setScope(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.DefaultShareScope](w, r)
	if err != nil {
		return err
	}
	if !in.Scope.Valid() {
		return httpapi.Invalid(map[string]string{"scope": "Use AUTHENTICATED or PRIVATE."})
	}
	// The description says that GLOBAL means everyone signed in too.
	everyone := in.Scope != api.DefaultShareScopeScopePRIVATE
	if _, err := s.DB.Exec(r.Context(), "UPDATE users SET share_filters = $2 WHERE account_id = $1", u.AccountID, everyone); err != nil {
		return err
	}
	writeScope(w, everyone)
	return nil
}

func writeScope(w http.ResponseWriter, everyone bool) {
	out := api.DefaultShareScope{Scope: api.DefaultShareScopeScopePRIVATE}
	if everyone {
		out.Scope = api.DefaultShareScopeScopeAUTHENTICATED
	}
	httpapi.JSON(w, 200, out)
}
