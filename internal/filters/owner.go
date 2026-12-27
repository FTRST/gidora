package filters

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/search"
)

// give makes someone else the owner. Server administrators can do this with
// shared filters of others. A private one doesn't exist for them.
func (s service) give(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := filterID(r)
	if err != nil {
		return err
	}
	in, readErr := httpapi.Read[api.ChangeFilterOwner](w, r)
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var owner, query string
		var seen, shared bool
		err := tx.QueryRow(ctx, "SELECT f.owner, f.jql, "+visible+", EXISTS (SELECT 1 FROM filter_shares s WHERE s.filter_id = f.id) FROM filters f WHERE f.id = $2 FOR UPDATE",
			u.AccountID, id).Scan(&owner, &query, &seen, &shared)
		if errors.Is(err, pgx.ErrNoRows) {
			return missing()
		}
		if err != nil {
			return err
		}
		if owner != u.AccountID && !(shared && access.Administer.Allows(u.Administrator, nil)) {
			if seen {
				return notOwner
			}
			return missing()
		}
		if readErr != nil {
			return readErr
		}
		next := auth.User{AccountID: in.AccountId}
		err = tx.QueryRow(ctx, `SELECT administrator FROM users WHERE account_id = $2 AND active
			AND account_id IN (SELECT visible_users($1)) FOR UPDATE`, u.AccountID, in.AccountId).Scan(&next.Administrator)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.Fail(404, "The person was not found.")
		}
		if err != nil || owner == next.AccountID {
			return err
		}
		if owner != u.AccountID {
			// An owner always gets the text, and whoever wrote it doesn't know about this.
			readable, err := search.Readable(ctx, tx, next, []string{query})
			if err != nil {
				return err
			}
			if !readable[0] {
				return httpapi.Invalid(map[string]string{"accountId": "The query names something that was deleted or that this person can't see."})
			}
		}
		if err := checkCount(ctx, tx, next.AccountID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE filters SET owner = $2 WHERE id = $1", id, next.AccountID)
		if nameTaken(err) {
			return httpapi.Invalid(map[string]string{"name": "This person has a filter with the same name."})
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}
