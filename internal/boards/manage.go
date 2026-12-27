package boards

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/search"
)

const (
	maxBoards    = 50
	maxBoardName = 254
)

// own is a board for people who can change it. Others don't get the query,
// because it can contain names that they may not know.
func (b board) own() api.ProjectBoard {
	return api.ProjectBoard{Id: b.ID, Name: b.Name, Jql: b.Query}
}

// manage lists the boards of a project for people who can change them.
func (s *Service) manage(w http.ResponseWriter, r *http.Request, u auth.User) error {
	project, err := s.project(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var keys []string
	if err := s.DB.QueryRow(ctx, `SELECT ARRAY(SELECT permission FROM project_permissions
		WHERE project_id = $1 AND account_id = $2 AND project_id IN (SELECT visible_projects($2)))`, project, u.AccountID).Scan(&keys); err != nil {
		return err
	}
	if !access.AdministerProjects.Allows(u.Administrator, keys) {
		return access.Forbidden
	}
	found, err := read(ctx, s.DB, u, "AND p.id = $2 ORDER BY b.id", project)
	if err != nil {
		return err
	}
	out := api.ProjectBoards{Values: []api.ProjectBoard{}}
	for _, b := range found {
		out.Values = append(out.Values, b.own())
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func checkName(name string) (string, string) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxBoardName || strings.ContainsAny(name, "\r\n\x00") {
		return "", "Give the board a name of 1 to 254 characters on one line."
	}
	return name, ""
}

// checkQuery returns the query to store, which is empty for no filter.
func checkQuery(ctx context.Context, tx pgx.Tx, u auth.User, query string) (string, string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", "", nil
	}
	problem, err := search.CheckFilter(ctx, tx, u.AccountID, query)
	return query, problem, err
}

// add creates a board in a project that access.Require has locked.
func add(ctx context.Context, tx pgx.Tx, u auth.User, project int64, name, query string) (board, error) {
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM boards WHERE project_id = $1 AND project_id IN (SELECT visible_projects($2))", project, u.AccountID).Scan(&count); err != nil {
		return board{}, err
	}
	if count >= maxBoards {
		return board{}, httpapi.Invalid(map[string]string{"board": "A project can have at most 50 boards."})
	}
	var id int64
	if err := tx.QueryRow(ctx, "INSERT INTO boards (project_id, name, jql) VALUES ($1, $2, $3) RETURNING id", project, name, query).Scan(&id); err != nil {
		return board{}, err
	}
	return one(read(ctx, tx, u, "AND b.id = $2", id))
}

func (s *Service) createOwn(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.NewProjectBoard](w, r)
	if err != nil {
		return err
	}
	project, err := s.project(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var made board
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := access.Require(ctx, tx, u.AccountID, project, access.AdministerProjects); err != nil {
			return err
		}
		errs := map[string]string{}
		name, problem := checkName(in.Name)
		if problem != "" {
			errs["name"] = problem
		}
		query := ""
		if in.Jql != nil {
			var err error
			if query, problem, err = checkQuery(ctx, tx, u, *in.Jql); err != nil {
				return err
			}
			if problem != "" {
				errs["jql"] = problem
			}
		}
		if len(errs) > 0 {
			return httpapi.Invalid(errs)
		}
		var err error
		made, err = add(ctx, tx, u, project, name, query)
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, made.own())
	return nil
}

// create is the published operation. It copies the query of a filter that the
// caller can read, so a later change to the filter doesn't change the board.
func (s *Service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.CreateBoardJSONRequestBody](w, r)
	if err != nil {
		return err
	}
	errs := map[string]string{}
	text := ""
	if in.Name != nil {
		text = *in.Name
	}
	name, problem := checkName(text)
	if problem != "" {
		errs["name"] = problem
	}
	// Which of the two it is depends on whether the project has sprints.
	if in.Type == nil || *in.Type != api.Kanban && *in.Type != api.Scrum {
		errs["type"] = "Use kanban or scrum."
	}
	if in.FilterId == nil {
		errs["filterId"] = "Choose a filter whose query you can see."
	}
	key := ""
	if l := in.Location; l == nil || l.Type == nil || *l.Type != api.CreateBoardJSONBodyLocationTypeProject || l.ProjectKeyOrId == nil {
		errs["location"] = "Choose a project. Boards for a person don't exist here."
	} else {
		key = *l.ProjectKeyOrId
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	r.SetPathValue("projectIdOrKey", key)
	project, err := s.project(r, u)
	if errors.Is(err, missingProject) {
		// The published description has no 404. A hidden project gives the same answer.
		return httpapi.Invalid(map[string]string{"location": "The project was not found."})
	}
	if err != nil {
		return err
	}
	ctx := r.Context()
	var made board
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		if _, err := access.Require(ctx, tx, u.AccountID, project, access.AdministerProjects); err != nil {
			return err
		}
		var query string
		var own bool
		unknown := httpapi.Invalid(map[string]string{"filterId": "Choose a filter whose query you can see."})
		err := tx.QueryRow(ctx, "SELECT jql, owner = $1 FROM filters WHERE id = $2 AND id IN (SELECT visible_filters($1)) FOR KEY SHARE", u.AccountID, *in.FilterId).Scan(&query, &own)
		if errors.Is(err, pgx.ErrNoRows) {
			return unknown
		}
		if err != nil {
			return err
		}
		if !own {
			// Messages about the query could tell what is in it.
			readable, err := search.Readable(ctx, tx, u, []string{query})
			if err != nil {
				return err
			}
			if !readable[0] {
				return unknown
			}
		}
		query, problem, err := checkQuery(ctx, tx, u, query)
		if err != nil {
			return err
		}
		if problem != "" {
			return httpapi.Invalid(map[string]string{"filterId": problem})
		}
		made, err = add(ctx, tx, u, project, name, query)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO board_sources(board_id,filter_id)
			SELECT id, $2 FROM boards WHERE id = $1 AND project_id IN (SELECT visible_projects($3))`, made.ID, *in.FilterId, u.AccountID)
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, made.api(s.Auth.Origin(r)))
	return nil
}

// changeBoard runs fn with the board that r names, after locking its project.
func (s *Service) changeBoard(r *http.Request, u auth.User, fn func(context.Context, pgx.Tx, board) error) error {
	b, err := s.find(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		_, err := access.Require(ctx, tx, u.AccountID, b.ProjectID, access.AdministerProjects)
		var refused *httpapi.Error
		if errors.As(err, &refused) && refused.Status == http.StatusNotFound {
			return missingBoard
		}
		if err != nil {
			return err
		}
		if b, err = one(read(ctx, tx, u, "AND b.id = $2", b.ID)); err != nil {
			return err
		}
		return fn(ctx, tx, b)
	})
}

func (s *Service) update(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.ProjectBoardChange](w, r)
	if err != nil {
		return err
	}
	var out board
	err = s.changeBoard(r, u, func(ctx context.Context, tx pgx.Tx, b board) error {
		errs := map[string]string{}
		var name, query *string // NULL keeps what is there
		if in.Name != nil {
			text, problem := checkName(*in.Name)
			if problem != "" {
				errs["name"] = problem
			}
			name = &text
		}
		if in.Jql != nil {
			text, problem, err := checkQuery(ctx, tx, u, *in.Jql)
			if err != nil {
				return err
			}
			if problem != "" {
				errs["jql"] = problem
			}
			query = &text
		}
		if len(errs) > 0 {
			return httpapi.Invalid(errs)
		}
		if query != nil && *query != b.Query {
			if _, err := tx.Exec(ctx, `DELETE FROM board_sources WHERE board_id=$1 AND $2 IN (SELECT visible_projects($3))`, b.ID, b.ProjectID, u.AccountID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE boards SET name = coalesce($2, name), jql = coalesce($3, jql)
			WHERE id = $1 AND project_id IN (SELECT visible_projects($4))`, b.ID, name, query, u.AccountID); err != nil {
			return err
		}
		out, err = one(read(ctx, tx, u, "AND b.id = $2", b.ID))
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out.own())
	return nil
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	err := s.changeBoard(r, u, func(ctx context.Context, tx pgx.Tx, b board) error {
		// The lock on the project keeps the others from going at the same time.
		tag, err := tx.Exec(ctx, `DELETE FROM boards WHERE id = $1 AND project_id IN (SELECT visible_projects($2))
			AND EXISTS (SELECT 1 FROM boards o WHERE o.project_id = boards.project_id AND o.id <> $1)`, b.ID, u.AccountID)
		if err == nil && tag.RowsAffected() == 0 {
			err = httpapi.Fail(http.StatusForbidden, "A project needs at least one board.")
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
