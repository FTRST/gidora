package projects

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

var roles = []string{access.Administrator, access.Member, access.Viewer}

func (s *Service) RoleRoutes(mux *http.ServeMux) {
	const path = "/rest/api/3/project/{projectIdOrKey}/role"
	mux.HandleFunc("GET /rest/api/3/role", s.Auth.Require(s.roles))
	mux.HandleFunc("GET "+path, s.Auth.Require(s.roles))
	mux.HandleFunc("GET "+path+"/{id}", s.Auth.Require(s.role))
	mux.HandleFunc("POST "+path+"/{id}", s.Auth.Require(s.changeMembers))
	mux.HandleFunc("DELETE "+path+"/{id}", s.Auth.Require(s.changeMembers))
}

func roleInfo(base string, i int) api.ProjectRole {
	id := int64(i + 1)
	self := fmt.Sprintf("%s/role/%d", base, id)
	admin := i == 0
	return api.ProjectRole{Id: &id, Self: &self, Name: &roles[i], Admin: &admin}
}

func (s *Service) roles(w http.ResponseWriter, r *http.Request, u auth.User) error {
	origin := s.Auth.Origin(r)
	if r.PathValue("projectIdOrKey") == "" {
		all := make([]api.ProjectRole, len(roles))
		for i := range roles {
			all[i] = roleInfo(origin+"/rest/api/3", i)
		}
		httpapi.JSON(w, 200, all)
		return nil
	}
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	links := map[string]string{}
	for i, name := range roles {
		links[name] = *roleInfo(selfLink(origin, p.ID), i).Self
	}
	httpapi.JSON(w, 200, links)
	return nil
}

func roleIndex(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 || id > len(roles) {
		return 0, httpapi.Fail(404, "The role was not found.")
	}
	return id - 1, nil
}

func (s *Service) listMembers(r *http.Request, u auth.User, id int64, mine bool) ([]api.ProjectMember, error) {
	rows, err := s.DB.Query(r.Context(), "SELECT "+auth.Columns+`, m.role FROM users u JOIN project_members m USING(account_id)
		WHERE m.project_id = $1 AND m.project_id IN (SELECT visible_projects($2)) AND (NOT $3 OR m.account_id = $2)
		ORDER BY lower(u.display_name), u.account_id`, id, u.AccountID, mine)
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
	list, err := s.listMembers(r, u, p.ID, r.URL.Query().Get("mine") == "true")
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
	i, err := roleIndex(r)
	if err != nil {
		return err
	}
	list, err := s.listMembers(r, u, p.ID, false)
	if err != nil {
		return err
	}
	info := roleInfo(selfLink(s.Auth.Origin(r), p.ID), i)
	actors := []api.RoleActor{}
	kind := api.AtlassianUserRoleActor
	for _, m := range list {
		if m.Role == roles[i] && (m.Active || r.URL.Query().Get("excludeInactiveUsers") != "true") {
			actors = append(actors, api.RoleActor{Type: &kind, DisplayName: &m.DisplayName, ActorUser: &api.ProjectRoleUser{AccountId: &m.AccountId}})
		}
	}
	info.Actors = &actors
	httpapi.JSON(w, 200, info)
	return nil
}

func (s *Service) changeMembers(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	ids := []string{r.PathValue("accountId")}
	role := q.Get("role")
	if r.PathValue("id") != "" {
		i, err := roleIndex(r)
		if err != nil {
			return err
		}
		role = roles[i]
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
	if (q.Has("role") || role != "") && !slices.Contains(roles, role) {
		return httpapi.Fail(400, "Choose Administrator, Member or Viewer.")
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		grants, err := access.Require(ctx, tx, u.AccountID, p.ID, access.AdministerProjects)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if id == grants.Lead && (r.Method == "DELETE" || role != "" && role != access.Administrator) {
				return httpapi.Fail(400, "The lead must remain an administrator. Choose another lead first.")
			}
			if err := changeMember(ctx, tx, p.ID, u.AccountID, id, role, r.Method == "DELETE"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if r.Method == "POST" {
		r.SetPathValue("projectIdOrKey", strconv.FormatInt(p.ID, 10))
		return s.role(w, r, u)
	}
	w.WriteHeader(204)
	return nil
}

var groupsError = httpapi.Fail(400, "Only people can have project roles. Groups are not supported.")

func changeMember(ctx context.Context, tx pgx.Tx, project int64, viewer, id, role string, remove bool) error {
	sql := `INSERT INTO project_members AS m (project_id, account_id, role)
		SELECT $1::bigint, account_id, coalesce(nullif($3, ''), 'Member') FROM users
		WHERE account_id = $2 AND $1 IN (SELECT visible_projects($4))
		ON CONFLICT(project_id, account_id) DO UPDATE SET role = coalesce(nullif($3, ''), m.role)`
	if remove {
		sql = `DELETE FROM project_members WHERE project_id = $1 AND account_id = $2 AND ($3 = '' OR role = $3)
		AND project_id IN (SELECT visible_projects($4))`
	}
	done, err := tx.Exec(ctx, sql, project, id, role, viewer)
	if err == nil && done.RowsAffected() == 0 {
		return httpapi.Fail(404, "The person was not found.")
	}
	return err
}
