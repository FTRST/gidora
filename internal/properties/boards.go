package properties

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

var missingBoard = httpapi.Fail(http.StatusNotFound, "The board was not found.")

type boardRef struct{ id, projectID int64 }

// findBoard returns the board that r names, if u can see its project.
func findBoard(r *http.Request, db querier, u auth.User) (boardRef, error) {
	id, err := strconv.ParseInt(r.PathValue("boardId"), 10, 64)
	if err != nil {
		return boardRef{}, missingBoard
	}
	var b boardRef
	err = db.QueryRow(r.Context(), `SELECT b.id, b.project_id FROM boards b
		WHERE b.id = $2 AND b.project_id IN (SELECT visible_projects($1))`, u.AccountID, id).Scan(&b.id, &b.projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return boardRef{}, missingBoard
	}
	return b, err
}

func boardLink(r *http.Request, origin string) func(key string) string {
	return func(key string) string {
		return origin + r.URL.Path + "/" + url.PathEscape(key)
	}
}

func (s *Service) boardKeys(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := findBoard(r, s.DB, u)
	if err != nil {
		return err
	}
	return s.replyKeys(w, r, boardProps, b.id, boardLink(r, s.Auth.Origin(r)))
}

func (s *Service) getBoard(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	b, err := findBoard(r, s.DB, u)
	if err != nil {
		return err
	}
	return s.replyProperty(w, r, boardProps, b.id, key)
}

// boardChange runs do with the board's project locked, after checking that u
// administers it.
func (s *Service) boardChange(r *http.Request, u auth.User, do func(tx pgx.Tx, b boardRef) error) error {
	ctx := r.Context()
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		b, err := findBoard(r, tx, u)
		if err != nil {
			return err
		}
		if _, err := access.Require(ctx, tx, u.AccountID, b.projectID, access.AdministerProjects); err != nil {
			return err
		}
		return do(tx, b)
	})
}

func (s *Service) setBoard(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	value, err := readValue(w, r)
	if err != nil {
		return err
	}
	var created bool
	err = s.boardChange(r, u, func(tx pgx.Tx, b boardRef) error {
		var err error
		created, err = setProperty(r.Context(), tx, boardProps, b.id, key, value, u.AccountID)
		return err
	})
	if err != nil {
		return err
	}
	replySet(w, key, value, created)
	return nil
}

func (s *Service) deleteBoard(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	err = s.boardChange(r, u, func(tx pgx.Tx, b boardRef) error {
		found, err := deleteProperty(r.Context(), tx, boardProps, b.id, key)
		if err != nil {
			return err
		}
		if !found {
			return missingProperty
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
