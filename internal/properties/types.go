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

var (
	missingType = httpapi.Fail(http.StatusNotFound, "The issue type was not found.")
	adminsOnly  = httpapi.Fail(http.StatusForbidden, "Only server administrators can change issue type properties.")
)

// findType returns the issue type that r names, if u may know it.
func findType(r *http.Request, db querier, u auth.User) (int, error) {
	id, err := strconv.ParseInt(r.PathValue("issueTypeId"), 10, 32)
	if err != nil {
		return 0, missingType
	}
	var found int
	err = db.QueryRow(r.Context(), `SELECT id FROM issue_types
		WHERE id = $2 AND id IN (SELECT visible_issue_types($1))`, u.AccountID, id).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, missingType
	}
	return found, err
}

func typeLink(r *http.Request, origin string) func(key string) string {
	return func(key string) string {
		return origin + r.URL.Path + "/" + url.PathEscape(key)
	}
}

func (s *Service) typeKeys(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := findType(r, s.DB, u)
	if err != nil {
		return err
	}
	return s.replyKeys(w, r, typeProps, id, typeLink(r, s.Auth.Origin(r)))
}

func (s *Service) getType(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	id, err := findType(r, s.DB, u)
	if err != nil {
		return err
	}
	return s.replyProperty(w, r, typeProps, id, key)
}

// typeChange runs do with the issue type locked, after checking that u is a
// server administrator.
func (s *Service) typeChange(r *http.Request, u auth.User, do func(tx pgx.Tx, id int) error) error {
	ctx := r.Context()
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		id, err := findType(r, tx, u)
		if err != nil {
			return err
		}
		var admin bool
		if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1 FOR SHARE", u.AccountID).Scan(&admin); err != nil {
			return err
		}
		if !access.Administer.Allows(admin, nil) {
			return adminsOnly
		}
		if _, err := tx.Exec(ctx, "SELECT FROM issue_types WHERE id = $1 FOR UPDATE", id); err != nil {
			return err
		}
		return do(tx, id)
	})
}

func (s *Service) setType(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	value, err := readValue(w, r)
	if err != nil {
		return err
	}
	var created bool
	err = s.typeChange(r, u, func(tx pgx.Tx, id int) error {
		var err error
		created, err = setProperty(r.Context(), tx, typeProps, id, key, value, u.AccountID)
		return err
	})
	if err != nil {
		return err
	}
	replySet(w, key, value, created)
	return nil
}

func (s *Service) deleteType(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	err = s.typeChange(r, u, func(tx pgx.Tx, id int) error {
		found, err := deleteProperty(r.Context(), tx, typeProps, id, key)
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
