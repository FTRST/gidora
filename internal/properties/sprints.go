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

var missingSprint = httpapi.Fail(http.StatusNotFound, "The sprint was not found.")

type sprintRef struct{ id, projectID int64 }

// findSprint returns the sprint that r names, if u can see its project.
func findSprint(r *http.Request, db querier, u auth.User) (sprintRef, error) {
	id, err := strconv.ParseInt(r.PathValue("sprintId"), 10, 64)
	if err != nil {
		return sprintRef{}, missingSprint
	}
	var s sprintRef
	err = db.QueryRow(r.Context(), `SELECT s.id, s.project_id FROM sprints s
		WHERE s.id = $2 AND s.project_id IN (SELECT visible_projects($1))`, u.AccountID, id).Scan(&s.id, &s.projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return sprintRef{}, missingSprint
	}
	return s, err
}

func sprintLink(r *http.Request, origin string) func(key string) string {
	return func(key string) string {
		return origin + r.URL.Path + "/" + url.PathEscape(key)
	}
}

func (s *Service) sprintKeys(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sp, err := findSprint(r, s.DB, u)
	if err != nil {
		return err
	}
	return s.replyKeys(w, r, sprintProps, sp.id, sprintLink(r, s.Auth.Origin(r)))
}

func (s *Service) getSprint(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	sp, err := findSprint(r, s.DB, u)
	if err != nil {
		return err
	}
	return s.replyProperty(w, r, sprintProps, sp.id, key)
}

// sprintChange runs do with the sprint's project locked, after checking that u
// may manage sprints there.
func (s *Service) sprintChange(r *http.Request, u auth.User, do func(tx pgx.Tx, sp sprintRef) error) error {
	ctx := r.Context()
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		sp, err := findSprint(r, tx, u)
		if err != nil {
			return err
		}
		if _, err := access.Require(ctx, tx, u.AccountID, sp.projectID, access.ManageSprints); err != nil {
			return err
		}
		return do(tx, sp)
	})
}

func (s *Service) setSprint(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	value, err := readValue(w, r)
	if err != nil {
		return err
	}
	var created bool
	err = s.sprintChange(r, u, func(tx pgx.Tx, sp sprintRef) error {
		var err error
		created, err = setProperty(r.Context(), tx, sprintProps, sp.id, key, value, u.AccountID)
		return err
	})
	if err != nil {
		return err
	}
	replySet(w, key, value, created)
	return nil
}

func (s *Service) deleteSprint(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	err = s.sprintChange(r, u, func(tx pgx.Tx, sp sprintRef) error {
		found, err := deleteProperty(r.Context(), tx, sprintProps, sp.id, key)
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
