package projects

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

func (s *Service) RoleRoutes(mux *http.ServeMux) {
	const path = "/rest/api/3/project/{projectIdOrKey}/role"
	mux.HandleFunc("GET /rest/api/3/role", s.Auth.Require(s.roles))
	mux.HandleFunc("GET "+path, s.Auth.Require(s.roles))
	mux.HandleFunc("GET "+path+"/{id}", s.Auth.Require(s.role))
	mux.HandleFunc("GET "+path+"details", s.Auth.Require(s.roleDetails))
	mux.HandleFunc("PUT "+path+"/{id}", s.Auth.Require(s.changeMembers))
	mux.HandleFunc("POST "+path+"/{id}", s.Auth.Require(s.changeMembers))
	mux.HandleFunc("DELETE "+path+"/{id}", s.Auth.Require(s.changeMembers))
}

type role struct {
	ID                int64
	Name, Description string
	Default           bool
}

func (v role) info(base string) api.ProjectRole {
	self := fmt.Sprintf("%s/role/%d", base, v.ID)
	return api.ProjectRole{Id: &v.ID, Self: &self, Name: &v.Name, Description: &v.Description, Default: &v.Default, Admin: new(v.ID == access.LeadRole)}
}

const roleColumns = "id, name, description, id = default_role()"

func (s *Service) roles(w http.ResponseWriter, r *http.Request, u auth.User) error {
	origin := s.Auth.Origin(r)
	rows, err := s.DB.Query(r.Context(), "SELECT "+roleColumns+" FROM roles ORDER BY position")
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[role])
	if err != nil {
		return err
	}
	if r.PathValue("projectIdOrKey") == "" {
		out := make([]api.ProjectRole, len(all))
		for i, v := range all {
			out[i] = v.info(origin + "/rest/api/3")
		}
		httpapi.JSON(w, 200, out)
		return nil
	}
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	links := map[string]string{}
	for _, v := range all {
		links[v.Name] = *v.info(selfLink(origin, p.ID)).Self
	}
	httpapi.JSON(w, 200, links)
	return nil
}

var missingRole = httpapi.Fail(404, "The role was not found.")

func roleID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, missingRole
	}
	return id, nil
}

// listMembers returns everyone with a role in the project, with the groups that
// they have one through.
func (s *Service) listMembers(db metadata.Querier, r *http.Request, u auth.User, id int64, mine bool) ([]api.ProjectMember, error) {
	rows, err := db.Query(r.Context(), "SELECT "+auth.Columns+`, coalesce(r.name, ''),
			coalesce(jsonb_agg(jsonb_build_object('groupId', g.id, 'name', g.name, 'role', gr.name) ORDER BY lower(g.name))
				FILTER (WHERE g.id IS NOT NULL), '[]')
		FROM users u
		LEFT JOIN project_members m ON m.account_id = u.account_id AND m.project_id = $1
		LEFT JOIN roles r ON r.id = m.role_id
		LEFT JOIN (group_people p JOIN project_groups pg ON pg.group_id = p.group_id AND pg.project_id = $1
			JOIN groups g ON g.id = pg.group_id JOIN roles gr ON gr.id = pg.role_id) ON p.account_id = u.account_id
		WHERE $1 IN (SELECT visible_projects($2)) AND (NOT $3 OR u.account_id = $2)
			AND (m.account_id IS NOT NULL OR p.account_id IS NOT NULL)
		GROUP BY u.account_id, r.name
		ORDER BY lower(u.display_name), u.account_id`, id, u.AccountID, mine)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.ProjectMember, error) {
		var person auth.User
		var role string
		var groups []api.ProjectGroup
		err := row.Scan(&person.AccountID, &person.Email, &person.DisplayName, &person.Administrator, &person.Active, &person.TimeZone, &role, &groups)
		v := person.API(s.Auth.Origin(r), u)
		return api.ProjectMember{
			Role: role, Groups: groups, AccountId: person.AccountID, DisplayName: person.DisplayName, Active: person.Active,
			EmailAddress: v.EmailAddress, Self: v.Self, TimeZone: v.TimeZone,
			AccountType: (*string)(v.AccountType),
		}, err
	})
}

func (s *Service) listGroups(db metadata.Querier, r *http.Request, u auth.User, project, role int64) ([]api.ProjectGroup, error) {
	rows, err := db.Query(r.Context(), `SELECT g.id::text, g.name, r.name
		FROM project_groups p JOIN groups g ON g.id = p.group_id JOIN roles r ON r.id = p.role_id
		WHERE p.project_id = $1 AND p.project_id IN (SELECT visible_projects($2)) AND ($3::bigint = 0 OR p.role_id = $3)
		ORDER BY lower(g.name)`, project, u.AccountID, role)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (g api.ProjectGroup, err error) {
		return g, row.Scan(&g.GroupId, &g.Name, &g.Role)
	})
	if list == nil {
		list = []api.ProjectGroup{}
	}
	return list, err
}

func (s *Service) groups(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	list, err := s.listGroups(s.DB, r, u, p.ID, 0)
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, list)
	return nil
}

func (s *Service) members(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	list, err := s.listMembers(s.DB, r, u, p.ID, r.URL.Query().Get("mine") == "true")
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, list)
	return nil
}

func (s *Service) role(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	id, err := roleID(r)
	if err != nil {
		return err
	}
	var v role
	err = s.DB.QueryRow(r.Context(), "SELECT "+roleColumns+" FROM roles WHERE id = $1", id).Scan(&v.ID, &v.Name, &v.Description, &v.Default)
	if errors.Is(err, pgx.ErrNoRows) {
		return missingRole
	}
	if err != nil {
		return err
	}
	info, err := s.actors(s.DB, r, u, p.ID, v)
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, info)
	return nil
}

func (s *Service) actors(db metadata.Querier, r *http.Request, u auth.User, project int64, v role) (api.ProjectRole, error) {
	list, err := s.listMembers(db, r, u, project, false)
	if err != nil {
		return api.ProjectRole{}, err
	}
	groups, err := s.listGroups(db, r, u, project, v.ID)
	if err != nil {
		return api.ProjectRole{}, err
	}
	info := v.info(selfLink(s.Auth.Origin(r), project))
	actors := []api.RoleActor{}
	kind := api.AtlassianUserRoleActor
	for _, m := range list {
		if m.Role == v.Name && (m.Active || r.URL.Query().Get("excludeInactiveUsers") != "true") {
			actors = append(actors, api.RoleActor{Type: &kind, DisplayName: &m.DisplayName, ActorUser: &api.ProjectRoleUser{AccountId: &m.AccountId}})
		}
	}
	groupKind := api.AtlassianGroupRoleActor
	for _, g := range groups {
		actors = append(actors, api.RoleActor{Type: &groupKind, DisplayName: &g.Name, Name: &g.Name,
			ActorGroup: &api.ProjectRoleGroup{GroupId: &g.GroupId, Name: &g.Name, DisplayName: &g.Name}})
	}
	info.Actors = &actors
	return info, nil
}

func (s *Service) changeMembers(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if strings.ContainsRune(r.URL.Path, 0) || strings.Contains(r.URL.RawQuery, "%00") {
		return httpapi.Fail(400, "Remove zero characters.")
	}
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	replace := r.Method == "PUT" && r.PathValue("id") != ""
	q := r.URL.Query()
	ids := []string{r.PathValue("accountId")}
	var groupIDs, groupNames []string
	var chosen role
	var info api.ProjectRole
	if r.PathValue("id") != "" {
		chosen.ID, err = roleID(r)
		if err != nil {
			return err
		}
		ids, groupIDs, groupNames = q["user"], q["groupId"], q["group"]
		if replace {
			body, err := httpapi.Read[api.ProjectRoleActorsUpdateBean](w, r)
			if err != nil {
				return err
			}
			if body.CategorisedActors == nil || body.Id != nil && *body.Id != chosen.ID {
				return httpapi.Fail(400, "Send categorisedActors for this role.")
			}
			ids, groupIDs, groupNames = nil, nil, nil
			for kind, values := range *body.CategorisedActors {
				if values == nil || slices.ContainsFunc(values, func(v string) bool { return v == "" || strings.ContainsRune(v, 0) }) {
					return httpapi.Fail(400, "Send lists of actor IDs or names.")
				}
				slices.Sort(values)
				values = slices.Compact(values)
				switch kind {
				case "atlassian-user-role-actor":
					ids = values
				case "atlassian-group-role-actor-id":
					groupIDs = values
				case "atlassian-group-role-actor":
					groupNames = values
				default:
					return httpapi.Fail(400, "Choose users or groups.")
				}
			}
		} else if r.Method == "POST" {
			body, err := httpapi.Read[api.ActorsMap](w, r)
			if err != nil {
				return err
			}
			ids, groupIDs, groupNames = nil, nil, nil
			for from, to := range map[*[]string]*[]string{body.User: &ids, body.GroupId: &groupIDs, body.Group: &groupNames} {
				if from != nil {
					*to = *from
				}
			}
		}
	}
	count := len(ids) + len(groupIDs) + len(groupNames)
	if count == 0 && !replace || r.Method == "DELETE" && count != 1 {
		return httpapi.Fail(400, "Choose a person or a group.")
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		// A swap must see all projects that use the role before it locks them.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtext('role deletion'))"); err != nil {
			return err
		}
		grants, err := access.RequireOnIssue(ctx, tx, u.AccountID, p.ID, 0, access.AdministerProjects, append(groupIDs, groupNames...)...)
		if err != nil {
			return err
		}
		if chosen.ID != 0 || q.Has("role") {
			err = tx.QueryRow(ctx, `SELECT `+roleColumns+` FROM roles WHERE id = $1 OR ($1 = 0 AND name = $2) FOR SHARE`,
				chosen.ID, q.Get("role")).Scan(&chosen.ID, &chosen.Name, &chosen.Description, &chosen.Default)
			if errors.Is(err, pgx.ErrNoRows) {
				if r.PathValue("id") != "" {
					return missingRole
				}
				return httpapi.Invalid(map[string]string{"role": "Choose an existing role."})
			}
			if err != nil {
				return err
			}
		}
		if replace {
			if (chosen.ID == access.LeadRole) != slices.Contains(ids, grants.Lead) {
				return httpapi.Fail(400, "The lead must remain an administrator.")
			}
			if err := replaceActors(ctx, tx, p.ID, u.AccountID, chosen.ID, ids, groupIDs, groupNames); err != nil {
				return err
			}
			info, err = s.actors(tx, r, u, p.ID, chosen)
			return err
		}
		for _, id := range ids {
			if id == grants.Lead && (r.Method == "DELETE" || chosen.ID != 0 && chosen.ID != access.LeadRole) {
				return httpapi.Fail(400, "The lead must remain an administrator. Choose another lead first.")
			}
			if err := changeMember(ctx, tx, p.ID, u.AccountID, id, chosen.ID, r.Method == "DELETE"); err != nil {
				return err
			}
		}
		if len(groupIDs)+len(groupNames) > 0 {
			if err := changeGroups(ctx, tx, p.ID, u.AccountID, groupIDs, groupNames, chosen.ID, r.Method == "DELETE"); err != nil {
				return err
			}
		}
		if r.Method == "POST" {
			info, err = s.actors(tx, r, u, p.ID, chosen)
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	if replace || r.Method == "POST" {
		httpapi.JSON(w, 200, info)
		return nil
	}
	w.WriteHeader(204)
	return nil
}

// changeGroups gives the groups a role or takes it away.
func changeGroups(ctx context.Context, tx pgx.Tx, project int64, viewer string, ids, names []string, role int64, remove bool) error {
	// Before the role's rows, like access.LockRoles, and in the order of the IDs.
	rows, err := tx.Query(ctx, `SELECT id::text FROM groups WHERE id::text = ANY($1) OR name = ANY($2)
		ORDER BY id FOR SHARE`, append([]string{}, ids...), append([]string{}, names...))
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	missing := httpapi.Fail(404, "The group was not found.")
	if len(found) < len(ids)+len(names) {
		return missing
	}
	sql := `INSERT INTO project_groups (project_id, group_id, role_id)
		SELECT $1::bigint, unnest($2::text[])::uuid, $3::bigint WHERE $1 IN (SELECT visible_projects($4))
		ON CONFLICT (project_id, group_id) DO UPDATE SET role_id = excluded.role_id`
	if remove {
		sql = `DELETE FROM project_groups WHERE project_id = $1 AND group_id::text = ANY($2) AND role_id = $3
			AND project_id IN (SELECT visible_projects($4))`
	}
	done, err := tx.Exec(ctx, sql, project, found, role, viewer)
	if err == nil && done.RowsAffected() == 0 {
		return missing
	}
	return err
}

func changeMember(ctx context.Context, tx pgx.Tx, project int64, viewer, id string, role int64, remove bool) error {
	sql := `INSERT INTO project_members AS m (project_id, account_id, role_id)
		SELECT $1::bigint, account_id, coalesce(nullif($3::bigint, 0), default_role()) FROM users
		WHERE account_id = $2 AND $1 IN (SELECT visible_projects($4))
		ON CONFLICT(project_id, account_id) DO UPDATE SET role_id = coalesce(nullif($3, 0), m.role_id)`
	if remove {
		sql = `DELETE FROM project_members WHERE project_id = $1 AND account_id = $2 AND ($3::bigint = 0 OR role_id = $3)
		AND project_id IN (SELECT visible_projects($4))`
	}
	done, err := tx.Exec(ctx, sql, project, id, role, viewer)
	if err == nil && done.RowsAffected() == 0 {
		return httpapi.Fail(404, "The person was not found.")
	}
	return err
}

// All four writes need the same view of access. An administrator can
// remove the very membership that lets them make this change.
func replaceActors(ctx context.Context, tx pgx.Tx, project int64, viewer string, role int64, ids, groups, names []string) error {
	var people, teams int
	err := tx.QueryRow(ctx, `WITH allowed AS (SELECT $1::bigint AS project WHERE $1 IN (SELECT visible_projects($2))),
		people AS (SELECT account_id FROM users WHERE account_id=ANY($4) AND
		   (account_id IN (SELECT visible_users($2)) OR account_id IN
		     (SELECT account_id FROM project_members WHERE project_id IN (SELECT project FROM allowed)))),
		teams AS (SELECT id FROM groups WHERE id::text=ANY($5) OR name=ANY($6)),
		drop_people AS (DELETE FROM project_members WHERE project_id IN (SELECT project FROM allowed)
		   AND role_id=$3 AND account_id NOT IN (SELECT account_id FROM people)),
		drop_groups AS (DELETE FROM project_groups WHERE project_id IN (SELECT project FROM allowed)
		   AND role_id=$3 AND group_id NOT IN (SELECT id FROM teams)),
		add_people AS (INSERT INTO project_members(project_id,account_id,role_id)
		   SELECT project,account_id,$3 FROM allowed CROSS JOIN people
		   ON CONFLICT(project_id,account_id) DO UPDATE SET role_id=excluded.role_id RETURNING 1),
		add_groups AS (INSERT INTO project_groups(project_id,group_id,role_id)
		   SELECT project,id,$3 FROM allowed CROSS JOIN teams
		   ON CONFLICT(project_id,group_id) DO UPDATE SET role_id=excluded.role_id RETURNING 1)
		SELECT (SELECT count(*) FROM add_people),(SELECT count(*) FROM add_groups)`, project, viewer, role, ids, groups, names).Scan(&people, &teams)
	if err != nil {
		return err
	}
	if people != len(ids) || teams != len(groups)+len(names) {
		return httpapi.Fail(404, "A person or group was not found.")
	}
	return nil
}

func (s *Service) roleDetails(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if strings.ContainsRune(r.URL.Path, 0) {
		return httpapi.Fail(400, "Remove zero characters.")
	}
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	mine, err := httpapi.Bool(r.URL.Query(), "currentMember")
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+roleColumns+`,id IN (SELECT role_id FROM project_roles WHERE project_id=$1 AND account_id=$2)
		FROM roles WHERE $1 IN (SELECT visible_projects($2)) AND
		(EXISTS (SELECT 1 FROM users WHERE account_id=$2 AND active AND administrator)
		OR EXISTS (SELECT 1 FROM project_permissions WHERE project_id=$1 AND account_id=$2 AND permission='ADMINISTER_PROJECTS'))
		ORDER BY position`, p.ID, u.AccountID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []api.ProjectRoleDetails{}
	allowed := false
	for rows.Next() {
		var v role
		var member bool
		if err := rows.Scan(&v.ID, &v.Name, &v.Description, &v.Default, &member); err != nil {
			return err
		}
		allowed = true
		if !mine || member {
			info := v.info(selfLink(s.Auth.Origin(r), p.ID))
			out = append(out, api.ProjectRoleDetails{Id: info.Id, Name: info.Name, Description: info.Description, Admin: info.Admin, Default: info.Default, Self: info.Self})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !allowed {
		return access.Forbidden
	}
	httpapi.JSON(w, 200, out)
	return nil
}
