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

var missingProject = httpapi.Fail(http.StatusNotFound, "The project was not found.")

// projectOf returns the ID of the project that r names, if u can see it.
func projectOf(r *http.Request, db querier, u auth.User) (int64, error) {
	idOrKey := r.PathValue("projectIdOrKey")
	id, err := strconv.ParseInt(idOrKey, 10, 64)
	if err != nil {
		id = 0
	}
	var found int64
	err = db.QueryRow(r.Context(), `SELECT p.id FROM projects p
		WHERE (p.id = project_with_key($2) OR p.id = $3) AND p.id IN (SELECT visible_projects($1))`,
		u.AccountID, idOrKey, id).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, missingProject
	}
	return found, err
}

func projectLink(r *http.Request, origin string) func(key string) string {
	return func(key string) string {
		return origin + r.URL.Path + "/" + url.PathEscape(key)
	}
}

func (s *Service) projectKeys(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := projectOf(r, s.DB, u)
	if err != nil {
		return err
	}
	return s.replyKeys(w, r, projectProps, id, projectLink(r, s.Auth.Origin(r)))
}

func (s *Service) getProject(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	id, err := projectOf(r, s.DB, u)
	if err != nil {
		return err
	}
	return s.replyProperty(w, r, projectProps, id, key)
}

// projectChange runs do with the project locked, after checking that u
// administers it.
func (s *Service) projectChange(r *http.Request, u auth.User, do func(tx pgx.Tx, id int64) error) error {
	ctx := r.Context()
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		id, err := projectOf(r, tx, u)
		if err != nil {
			return err
		}
		if _, err := access.Require(ctx, tx, u.AccountID, id, access.AdministerProjects); err != nil {
			return err
		}
		return do(tx, id)
	})
}

func (s *Service) setProject(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	value, err := readValue(w, r)
	if err != nil {
		return err
	}
	var created bool
	err = s.projectChange(r, u, func(tx pgx.Tx, id int64) error {
		var err error
		created, err = setProperty(r.Context(), tx, projectProps, id, key, value, u.AccountID)
		return err
	})
	if err != nil {
		return err
	}
	replySet(w, key, value, created)
	return nil
}

func (s *Service) deleteProject(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	err = s.projectChange(r, u, func(tx pgx.Tx, id int64) error {
		found, err := deleteProperty(r.Context(), tx, projectProps, id, key)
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
