// Package boards serves each project's board.
package boards

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
)

type Service struct {
	DB     *pgxpool.Pool
	Auth   *auth.Service
	Issues *issues.Service
}

const path = "/rest/agile/1.0/board"

func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+path, s.Auth.Require(s.all))
	mux.HandleFunc("GET "+path+"/{boardId}", s.Auth.Require(s.get))
	mux.HandleFunc("GET "+path+"/{boardId}/configuration", s.Auth.Require(s.configuration))
	const chosen = "/rest/gidora/1/project/{projectIdOrKey}/board-columns"
	mux.HandleFunc("GET "+chosen, s.Auth.Require(s.getColumns))
	mux.HandleFunc("PUT "+chosen, s.Auth.Require(s.setColumns))
	mux.HandleFunc("GET /rest/software/1.0/board/{boardId}/issue", s.Auth.Require(s.cards(false)))
}

func (s *Service) BacklogRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rest/software/1.0/board/{boardId}/backlog", s.Auth.Require(s.cards(true)))
	mux.HandleFunc("POST /rest/agile/1.0/backlog/{boardId}/issue", s.Auth.Require(s.move(true)))
	mux.HandleFunc("POST "+path+"/{boardId}/issue", s.Auth.Require(s.move(false)))
}

func (s *Service) move(backlog bool) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		b, err := s.find(r, u)
		if err != nil {
			return err
		}
		return s.Issues.Move(w, r, u, b.ProjectID, backlog)
	}
}

type board struct {
	ID, ProjectID int64
	Key, Name     string
}

func (b board) api(origin string) map[string]any {
	return map[string]any{
		"id": b.ID, "self": fmt.Sprintf("%s%s/%d", origin, path, b.ID), "name": b.Name, "type": "kanban",
		"location": map[string]any{"projectId": b.ProjectID, "projectKey": b.Key, "projectName": b.Name, "projectTypeKey": "software", "name": b.Name, "displayName": b.Name + " (" + b.Key + ")"},
	}
}

const columns = "SELECT board_id, id, key, name"
const from = " FROM projects WHERE id IN (SELECT visible_projects($1))"

func (s *Service) all(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	start, size, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	direction := "ASC"
	switch api.GetAllBoardsParamsOrderBy(strings.TrimLeft(q.Get("orderBy"), " ")) {
	case "", api.GetAllBoardsParamsOrderByName, api.GetAllBoardsParamsOrderByPlusName:
	case api.GetAllBoardsParamsOrderByMinusName:
		direction = "DESC"
	default:
		return httpapi.Fail(http.StatusBadRequest, "orderBy must be name, +name or -name.")
	}
	for _, key := range []string{"includePrivate", "negateLocationFiltering"} {
		if q.Has(key) && q.Get(key) != "true" && q.Get(key) != "false" {
			return httpapi.Fail(http.StatusBadRequest, key+" must be true or false.")
		}
	}
	if q.Has("filterId") {
		if _, err := strconv.ParseInt(q.Get("filterId"), 10, 64); err != nil {
			return httpapi.Fail(http.StatusBadRequest, "filterId must be a whole number.")
		}
	}
	filter := q.Get("projectKeyOrId")
	location := q.Get("projectLocation")
	types := strings.Split(strings.Join(q["projectTypeLocation"], ","), ",")
	none := q.Has("filterId") || q.Has("type") && q.Get("type") != "kanban"
	otherLocation := q.Has("accountIdLocation") || q.Has("projectTypeLocation") && !slices.Contains(types, "software")
	negate := q.Get("negateLocationFiltering") == "true" && (location != "" || q.Has("accountIdLocation") || q.Has("projectTypeLocation"))
	const where = ` AND NOT $2 AND strpos(lower(name), lower($3)) > 0
		AND ($4 = '' OR id::text = $4 OR id = project_with_key($4))
		AND ((NOT $5 AND ($6 = '' OR id::text = $6 OR id = coalesce(project_with_key($6), 0))) <> $7)`
	args := []any{u.AccountID, none, q.Get("name"), filter, otherLocation, location, negate}
	var total int64
	if err := s.DB.QueryRow(r.Context(), "SELECT count(*)"+from+where, args...).Scan(&total); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), columns+from+where+" ORDER BY lower(name) "+direction+", board_id LIMIT $8 OFFSET $9", append(args, size, start)...)
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[board])
	if err != nil {
		return err
	}
	values := make([]map[string]any, len(found))
	for i, b := range found {
		values[i] = b.api(s.Auth.Origin(r))
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"values": values, "startAt": start, "maxResults": size, "total": total, "isLast": start+int64(len(values)) >= total})
	return nil
}

func (s *Service) find(r *http.Request, u auth.User) (board, error) {
	var b board
	missing := httpapi.Fail(http.StatusNotFound, "The board was not found.")
	id, err := strconv.ParseInt(r.PathValue("boardId"), 10, 64)
	if err != nil {
		return b, missing
	}
	err = s.DB.QueryRow(r.Context(), columns+from+" AND board_id = $2", u.AccountID, id).Scan(&b.ID, &b.ProjectID, &b.Key, &b.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, missing
	}
	return b, err
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := s.find(r, u)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, b.api(s.Auth.Origin(r)))
	return nil
}

func (s *Service) configuration(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := s.find(r, u)
	if err != nil {
		return err
	}
	origin := s.Auth.Origin(r)
	out := b.api(origin)
	out["location"] = map[string]any{"type": api.GetConfiguration200JSONResponseBodyLocationTypeProject, "projectKeyOrId": b.Key}
	all, err := metadata.ProjectStatuses(r.Context(), s.DB, u.AccountID, b.ProjectID)
	if err != nil {
		return err
	}
	chosen, err := s.chosen(r.Context(), b.ProjectID, u.AccountID)
	if err != nil {
		return err
	}
	self := map[string]*string{}
	for _, entry := range all {
		self[strconv.Itoa(entry.ID)] = entry.API(origin).Self
	}
	cols := []map[string]any{}
	for _, c := range arrange(chosen, all) {
		statuses := []map[string]any{}
		for _, id := range c.Statuses {
			statuses = append(statuses, map[string]any{"id": id, "self": self[id]})
		}
		cols = append(cols, map[string]any{"name": c.Name, "statuses": statuses})
	}
	out["columnConfig"] = map[string]any{"columns": cols, "constraintType": "none"}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) cards(backlog bool) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		b, err := s.find(r, u)
		if err != nil {
			return err
		}
		q := r.URL.Query()
		if q.Has("startAt") {
			return httpapi.Fail(http.StatusBadRequest, "Use nextPageToken instead of startAt for board issues.")
		}
		if q.Has("jql") {
			return httpapi.Fail(http.StatusBadRequest, "Board issues cannot be filtered with jql yet. Remove the jql parameter.")
		}
		_, size, err := httpapi.Page(q, 50, 100)
		if err != nil {
			return err
		}
		if size == 0 {
			return httpapi.Fail(http.StatusBadRequest, "maxResults must be positive.")
		}
		items, next, err := s.Issues.ProjectPage(r, u, b.ProjectID, size, backlog)
		if err != nil {
			return err
		}
		out := map[string]any{"issues": items, "isLast": next == ""}
		if next != "" {
			out["nextPageToken"] = next
		}
		httpapi.JSON(w, http.StatusOK, out)
		return nil
	}
}
