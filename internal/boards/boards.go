// Package boards serves the boards of each project.
package boards

import (
	"context"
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
	"github.com/occupysaas/gidora/internal/search"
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
	mux.HandleFunc("GET "+path+"/{boardId}/version", s.Auth.Require(s.versions))
	const chosen = "/rest/gidora/1/project/{projectIdOrKey}/board-columns"
	mux.HandleFunc("GET "+chosen, s.Auth.Require(s.getColumns))
	mux.HandleFunc("PUT "+chosen, s.Auth.Require(s.setColumns))
	mux.HandleFunc("GET /rest/gidora/1/project/{projectIdOrKey}/board-issues", s.Auth.Require(s.columnIssues))
	const own = "/rest/gidora/1/project/{projectIdOrKey}/boards"
	mux.HandleFunc("GET "+own, s.Auth.Require(s.manage))
	mux.HandleFunc("POST "+own, s.Auth.Require(s.createOwn))
	mux.HandleFunc("PUT /rest/gidora/1/board/{boardId}", s.Auth.Require(s.update))
	mux.HandleFunc("POST "+path, s.Auth.Require(s.create))
	mux.HandleFunc("DELETE "+path+"/{boardId}", s.Auth.Require(s.remove))
	mux.HandleFunc("GET /rest/software/1.0/board/{boardId}/issue", s.Auth.Require(s.cards(false)))
	mux.HandleFunc("GET /rest/gidora/1/project/{projectIdOrKey}/velocity", s.Auth.Require(s.velocity))
	mux.HandleFunc("GET /rest/gidora/1/project/{projectIdOrKey}/status-history", s.Auth.Require(s.statusHistory))
	s.epicRoutes(mux)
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
		return s.Issues.Move(w, r, u, b.ProjectID, issues.Place{Backlog: backlog})
	}
}

type board struct {
	ID, ProjectID     int64
	Key, Project      string // of the project
	Name, Type, Query string
	Columns           []api.BoardColumn // nil means one per status
}

func (b board) api(origin string) map[string]any {
	return map[string]any{
		"id": b.ID, "self": fmt.Sprintf("%s%s/%d", origin, path, b.ID), "name": b.Name, "type": b.Type,
		"location": map[string]any{"projectId": b.ProjectID, "projectKey": b.Key, "projectName": b.Project, "projectTypeKey": "software", "name": b.Project, "displayName": b.Project + " (" + b.Key + ")"},
	}
}

// All boards of a project change their type with its first and last sprint.
const boardType = "CASE WHEN EXISTS (SELECT 1 FROM sprints WHERE project_id = p.id) THEN 'scrum' ELSE 'kanban' END"

// A board without a name of its own follows that of its project.
const boardName = "coalesce(b.name, p.name)"
const columns = "SELECT b.id, p.id, p.key, p.name, " + boardName + ", " + boardType + ", b.jql, b.columns"
const from = " FROM boards b JOIN projects p ON p.id = b.project_id WHERE p.id IN (SELECT visible_projects($1)) "

// read returns the boards that u can see. rest continues the WHERE clause, and
// its own arguments start at $2.
func read(ctx context.Context, db metadata.Querier, u auth.User, rest string, args ...any) ([]board, error) {
	rows, err := db.Query(ctx, columns+from+rest, append([]any{u.AccountID}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[board])
}

func one(found []board, err error) (board, error) {
	if err == nil && len(found) == 0 {
		err = missingBoard
	}
	if err != nil {
		return board{}, err
	}
	return found[0], nil
}

func (s *Service) all(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	short := r.PathValue("part") == "filter"
	if short {
		for key := range q {
			if key != "startAt" && key != "maxResults" {
				q.Del(key)
			}
		}
		q.Set("filterId", r.PathValue("filterId"))
	}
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
	var source *int64
	if q.Has("filterId") {
		id, err := strconv.ParseInt(q.Get("filterId"), 10, 64)
		if err != nil || id <= 0 {
			return httpapi.Fail(http.StatusBadRequest, "filterId must be a positive whole number.")
		}
		source = &id
	}
	filter := q.Get("projectKeyOrId")
	location := q.Get("projectLocation")
	types := strings.Split(strings.Join(q["projectTypeLocation"], ","), ",")
	otherLocation := q.Has("accountIdLocation") || q.Has("projectTypeLocation") && !slices.Contains(types, "software")
	negate := q.Get("negateLocationFiltering") == "true" && (location != "" || q.Has("accountIdLocation") || q.Has("projectTypeLocation"))
	const where = ` AND ($2::bigint IS NULL OR ` + bySource + `) AND strpos(lower(` + boardName + `), lower($3)) > 0
		AND ($4 = '' OR p.id::text = $4 OR p.id = project_with_key($4))
		-- The boards of an archived project only for those who ask for them.
		AND (p.archived_at IS NULL OR $4 <> '')
		AND ((NOT $5 AND ($6 = '' OR p.id::text = $6 OR p.id = coalesce(project_with_key($6), 0))) <> $7)
		AND ($8 = '' OR $8 = ` + boardType + `)`
	args := []any{u.AccountID, source, q.Get("name"), filter, otherLocation, location, negate, q.Get("type")}
	var total int64
	if err := s.DB.QueryRow(r.Context(), "SELECT count(*)"+from+where, args...).Scan(&total); err != nil {
		return err
	}
	found, err := read(r.Context(), s.DB, u, where+" ORDER BY lower("+boardName+") "+direction+", b.id LIMIT $9 OFFSET $10", append(args[1:], size, start)...)
	if err != nil {
		return err
	}
	values := make([]map[string]any, len(found))
	for i, b := range found {
		values[i] = b.api(s.Auth.Origin(r))
		if short {
			delete(values[i], "type")
			delete(values[i], "location")
		}
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"values": values, "startAt": start, "maxResults": size, "total": total, "isLast": start+int64(len(values)) >= total})
	return nil
}

var missingBoard = httpapi.Fail(http.StatusNotFound, "The board was not found.")

func (s *Service) find(r *http.Request, u auth.User) (board, error) {
	id, err := strconv.ParseInt(r.PathValue("boardId"), 10, 64)
	if err != nil {
		return board{}, missingBoard
	}
	return s.byID(r.Context(), u, id)
}

func (s *Service) byID(ctx context.Context, u auth.User, id int64) (board, error) {
	return one(read(ctx, s.DB, u, "AND b.id = $2", id))
}

// ofProject returns the board that the boardId of r names, or the first one of
// the project.
func (s *Service) ofProject(r *http.Request, u auth.User) (board, error) {
	project, err := s.project(r, u)
	if err != nil {
		return board{}, err
	}
	rest, args := "AND p.id = $2 ORDER BY b.id LIMIT 1", []any{project}
	if q := r.URL.Query(); q.Has("boardId") {
		id, err := strconv.ParseInt(q.Get("boardId"), 10, 64)
		if err != nil {
			return board{}, missingBoard
		}
		rest, args = "AND p.id = $2 AND b.id = $3", append(args, id)
	}
	return one(read(r.Context(), s.DB, u, rest, args...))
}

// filtered runs fn with what reads the cards of b: a querier and the filter of
// the board, which is nil without one. fn must not use another connection.
func (s *Service) filtered(ctx context.Context, u auth.User, b board, fn func(metadata.Querier, *search.Filter) error) error {
	if b.Query == "" {
		return fn(s.DB, nil)
	}
	return search.Filtered(ctx, s.DB, u, []string{b.Query}, fn)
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
	self := map[string]*string{}
	for _, entry := range all {
		self[strconv.Itoa(entry.ID)] = entry.API(origin).Self
	}
	constraint := "none"
	cols := []map[string]any{}
	for _, c := range arrange(b.Columns, all) {
		statuses := []map[string]any{}
		for _, id := range c.Statuses {
			statuses = append(statuses, map[string]any{"id": id, "self": self[id]})
		}
		col := map[string]any{"name": c.Name, "statuses": statuses}
		if c.Min != nil {
			col["min"] = *c.Min
			constraint = "issueCount"
		}
		if c.Max != nil {
			col["max"] = *c.Max
			constraint = "issueCount"
		}
		cols = append(cols, col)
	}
	out["columnConfig"] = map[string]any{"columns": cols, "constraintType": constraint}
	field, err := s.estimateField(r.Context(), u, b.ProjectID)
	if err != nil {
		return err
	}
	if field != nil {
		out["estimation"] = map[string]any{"type": "field", "field": map[string]any{"fieldId": field.Key(), "displayName": field.Name}}
	} else if b.Type == "scrum" {
		out["estimation"] = map[string]any{"type": "none"}
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) cards(backlog bool) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		b, err := s.find(r, u)
		if err != nil {
			return err
		}
		if backlog {
			b.Query = "" // The backlog is that of the project.
		}
		return s.page(w, r, u, b, issues.Place{Backlog: backlog})
	}
}

// columnIssues returns a page of the board's issues with some statuses. The web
// app asks for one column at a time if the board has too many for one list.
func (s *Service) columnIssues(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := s.ofProject(r, u)
	if err != nil {
		return err
	}
	statuses := []int64{}
	for _, value := range r.URL.Query()["status"] {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id <= 0 || len(statuses) == maxStatuses {
			return httpapi.Fail(http.StatusBadRequest, "Name the statuses by their IDs, at most 1,000.")
		}
		statuses = append(statuses, id)
	}
	if len(statuses) == 0 {
		return httpapi.Fail(http.StatusBadRequest, "Name at least one status.")
	}
	place := issues.Place{Statuses: statuses}
	if q := r.URL.Query(); q.Has("issueId") {
		place.Issue, err = strconv.ParseInt(q.Get("issueId"), 10, 64)
		if err != nil || place.Issue <= 0 {
			return httpapi.Fail(http.StatusBadRequest, "issueId must be the ID of an issue.")
		}
	}
	return s.page(w, r, u, b, place)
}

const maxStatuses = 1000

// page writes a page of the cards of b that are in this place.
func (s *Service) page(w http.ResponseWriter, r *http.Request, u auth.User, b board, place issues.Place) error {
	q := r.URL.Query()
	if q.Has("startAt") {
		return httpapi.Fail(http.StatusBadRequest, "Use nextPageToken instead of startAt for board issues.")
	}
	if q.Has("jql") && !(place.Sprint != 0 && r.PathValue("boardId") != "") {
		return httpapi.Fail(http.StatusBadRequest, "Board issues cannot be filtered with jql yet. Remove the jql parameter.")
	}
	_, size, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	if size == 0 {
		return httpapi.Fail(http.StatusBadRequest, "maxResults must be positive.")
	}
	var found issues.Page
	var next string
	err = s.filteredPage(r, u, b, func(db metadata.Querier, filter *search.Filter) error {
		if filter != nil {
			place.Filter = filter.After
		}
		var err error
		found, next, err = issues.ProjectPage(r, db, u, b.ProjectID, size, place)
		return err
	})
	if err != nil {
		return err
	}
	items, err := s.Issues.WriteBoard(r, u, found)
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
