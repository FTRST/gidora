package properties

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

var missingPerson = httpapi.Fail(http.StatusNotFound, "The person was not found.")

// personOf returns the account that a user property request names, or the caller.
// userKey and username are ignored.
func personOf(r *http.Request, u auth.User) string {
	if id := r.URL.Query().Get("accountId"); id != "" {
		return id
	}
	return u.AccountID
}

// findPerson checks that u can see the person. With lock, it locks the row.
func findPerson(ctx context.Context, db querier, u auth.User, id string, lock bool) error {
	sql := `SELECT u.account_id FROM users u WHERE u.account_id = $2 AND u.account_id IN (SELECT visible_users($1))`
	if lock {
		sql += " FOR UPDATE OF u"
	}
	var found string
	err := db.QueryRow(ctx, sql, u.AccountID, id).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return missingPerson
	}
	return err
}

func userLink(r *http.Request, origin, target string) func(key string) string {
	return func(key string) string {
		return origin + "/rest/api/3/user/properties/" + url.PathEscape(key) + "?accountId=" + url.QueryEscape(target)
	}
}

func (s *Service) userKeys(w http.ResponseWriter, r *http.Request, u auth.User) error {
	target := personOf(r, u)
	if err := findPerson(r.Context(), s.DB, u, target, false); err != nil {
		return err
	}
	return s.replyKeys(w, r, userProps, target, userLink(r, s.Auth.Origin(r), target))
}

func (s *Service) getUser(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	target := personOf(r, u)
	if err := findPerson(r.Context(), s.DB, u, target, false); err != nil {
		return err
	}
	return s.replyProperty(w, r, userProps, target, key)
}

// userChange runs do with the person's row locked, after checking that u can see
// the person and may change their properties.
func (s *Service) userChange(r *http.Request, u auth.User, do func(tx pgx.Tx, target string) error) error {
	ctx := r.Context()
	target := personOf(r, u)
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := findPerson(ctx, tx, u, target, true); err != nil {
			return err
		}
		if target != u.AccountID && !access.Administer.Allows(u.Administrator, nil) {
			return access.Forbidden
		}
		return do(tx, target)
	})
}

func (s *Service) setUser(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	value, err := readValue(w, r)
	if err != nil {
		return err
	}
	var created bool
	err = s.userChange(r, u, func(tx pgx.Tx, target string) error {
		var err error
		created, err = setProperty(r.Context(), tx, userProps, target, key, value, u.AccountID)
		return err
	})
	if err != nil {
		return err
	}
	replySet(w, key, value, created)
	return nil
}

func (s *Service) deleteUser(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	err = s.userChange(r, u, func(tx pgx.Tx, target string) error {
		found, err := deleteProperty(r.Context(), tx, userProps, target, key)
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
