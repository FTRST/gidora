package projects

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

func (s *Service) RoleRoutes(mux *http.ServeMux) {
	const path = "/rest/api/3/project/{projectIdOrKey}/role"
	mux.HandleFunc("GET /rest/api/3/role", s.Auth.Require(s.roles))
	mux.HandleFunc("GET "+path, s.Auth.Require(s.roles))
	mux.HandleFunc("GET "+path+"/{id}", s.Auth.Require(s.role))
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

func (s *Service) listMembers(db metadata.Querier, r *http.Request, u auth.User, id int64, mine bool, filter int64) ([]api.ProjectMember, error) {
	rows, err := db.Query(r.Context(), "SELECT "+auth.Columns+`, r.name FROM users u JOIN project_members m USING(account_id) JOIN roles r ON r.id = m.role_id
		WHERE m.project_id = $1 AND m.project_id IN (SELECT visible_projects($2)) AND (NOT $3 OR m.account_id = $2) AND ($4::bigint = 0 OR m.role_id = $4)
		ORDER BY lower(u.display_name), u.account_id`, id, u.AccountID, mine, filter)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.ProjectMember, error) {
		var person auth.User
		var role string
		err := row.Scan(&person.AccountID, &person.Email, &person.DisplayName, &person.Administrator, &person.Active, &role)
		v := person.API(s.Auth.Origin(r), u)
		return api.ProjectMember{
			Role: role, AccountId: person.AccountID, DisplayName: person.DisplayName, Active: person.Active,
			EmailAddress: v.EmailAddress, Self: v.Self, TimeZone: v.TimeZone,
			AccountType: (*string)(v.AccountType),
		}, err
	})
}

func (s *Service) members(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	list, err := s.listMembers(s.DB, r, u, p.ID, r.URL.Query().Get("mine") == "true", 0)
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
	list, err := s.listMembers(db, r, u, project, false, v.ID)
	if err != nil {
		return api.ProjectRole{}, err
	}
	info := v.info(selfLink(s.Auth.Origin(r), project))
	actors := []api.RoleActor{}
	kind := api.AtlassianUserRoleActor
	for _, m := range list {
		if m.Active || r.URL.Query().Get("excludeInactiveUsers") != "true" {
			actors = append(actors, api.RoleActor{Type: &kind, DisplayName: &m.DisplayName, ActorUser: &api.ProjectRoleUser{AccountId: &m.AccountId}})
		}
	}
	info.Actors = &actors
	return info, nil
}

func (s *Service) changeMembers(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	ids := []string{r.PathValue("accountId")}
	var chosen role
	var info api.ProjectRole
	if r.PathValue("id") != "" {
		chosen.ID, err = roleID(r)
		if err != nil {
			return err
		}
		ids = q["user"]
		if r.Method == "POST" {
			body, err := httpapi.Read[api.ActorsMap](w, r)
			if err != nil {
				return err
			}
			if body.Group != nil || body.GroupId != nil {
				return groupsError
			}
			ids = nil
			if body.User != nil {
				ids = *body.User
			}
		}
	}
	if q.Has("group") || q.Has("groupId") {
		return groupsError
	}
	if len(ids) == 0 || r.Method == "DELETE" && len(ids) != 1 {
		return httpapi.Fail(400, "Choose a person.")
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// A swap must see all projects that use the role before it locks them.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtext('role deletion'))"); err != nil {
			return err
		}
		grants, err := access.Require(ctx, tx, u.AccountID, p.ID, access.AdministerProjects)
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
		for _, id := range ids {
			if id == grants.Lead && (r.Method == "DELETE" || chosen.ID != 0 && chosen.ID != access.LeadRole) {
				return httpapi.Fail(400, "The lead must remain an administrator. Choose another lead first.")
			}
			if err := changeMember(ctx, tx, p.ID, u.AccountID, id, chosen.ID, r.Method == "DELETE"); err != nil {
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
	if r.Method == "POST" {
		httpapi.JSON(w, 200, info)
		return nil
	}
	w.WriteHeader(204)
	return nil
}

var groupsError = httpapi.Fail(400, "Only people can have project roles. Groups are not supported.")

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
