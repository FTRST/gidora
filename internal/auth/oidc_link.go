package auth

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/httpapi"
)

func (o *openID) linkInfo(w http.ResponseWriter, r *http.Request, u User) error {
	var hash string
	var linked bool
	err := o.accounts.DB.QueryRow(r.Context(), `SELECT password_hash,
		EXISTS (SELECT FROM oidc_links WHERE account_id = $1 AND issuer = $2)
		FROM users WHERE account_id = $1`, u.AccountID, o.config.Issuer).Scan(&hash, &linked)
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, map[string]any{
		"name": o.config.Name, "linked": linked, "hasPassword": parsePassword(hash) != nil,
	})
	return nil
}

var missingLink = httpapi.Fail(404, "The sign-in link was not found.")

// The caller holds the user lock. Administrators can also remove links to a former issuer.
func removeLink(ctx context.Context, tx pgx.Tx, id, issuer string) error {
	tag, err := tx.Exec(ctx, "DELETE FROM oidc_links WHERE account_id = $1 AND ($2 = '' OR issuer = $2)", id, issuer)
	if err == nil && tag.RowsAffected() == 0 {
		return missingLink
	}
	return err
}

func (o *openID) unlink(w http.ResponseWriter, r *http.Request, u User) error {
	if o.config.Issuer == "" {
		return missingLink
	}
	body, err := httpapi.Read[struct {
		Current string `json:"current"`
	}](w, r)
	if err != nil {
		return err
	}
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return errSignIn
	}
	ctx, id := r.Context(), u.AccountID
	keep := hashSecret(cookie.Value)
	err = pgx.BeginFunc(ctx, o.accounts.DB, func(tx pgx.Tx) error {
		if err := passwordsAllowed(ctx, tx); err != nil {
			return err
		}
		var hash string
		err := tx.QueryRow(ctx, "SELECT password_hash FROM users WHERE account_id = $1 AND active FOR UPDATE", id).Scan(&hash)
		if err == pgx.ErrNoRows {
			return errSignIn
		}
		if err != nil {
			return err
		}
		var valid bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM sessions WHERE account_id = $1 AND token_hash = $2 AND expires_at > now())", id, keep).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return errSignIn
		}
		h := parsePassword(hash)
		if h == nil {
			return httpapi.Fail(409, "Set a password before removing the link.")
		}
		if body.Current == "" || len(body.Current) > 4000 || !h.matches(body.Current) {
			return httpapi.Invalid(map[string]string{"current": "Enter your current password."})
		}
		if err := removeLink(ctx, tx, id, o.config.Issuer); err != nil {
			return err
		}
		return endSessions(ctx, tx, id, keep)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s *Service) OIDCAdminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("DELETE /rest/gidora/1/people/{accountId}/oidc-link", s.Require(signedInOnly(s.unlinkPerson)))
}

func (s *Service) unlinkPerson(w http.ResponseWriter, r *http.Request, u User) error {
	ctx, id := r.Context(), r.PathValue("accountId")
	if id == u.AccountID {
		return httpapi.Fail(403, "Use your account page to remove your own link.")
	}
	err := s.administer(ctx, u, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT FROM users WHERE account_id = $1 FOR UPDATE", id); err != nil {
			return err
		}
		if err := removeLink(ctx, tx, id, ""); err != nil {
			return err
		}
		return endSessions(ctx, tx, id, nil)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}
