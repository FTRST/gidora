// Package linktypes lets administrators manage the kinds of links between issues.
package linktypes

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

type service struct{ *auth.Service }

// Routes adds the operations.
func Routes(mux *http.ServeMux, accounts *auth.Service) {
	s := service{accounts}
	const path = "/rest/api/3/issueLinkType"
	mux.HandleFunc("GET "+path, accounts.Require(s.list))
	mux.HandleFunc("POST "+path, accounts.Require(s.create))
	mux.HandleFunc("GET "+path+"/{id}", accounts.Require(s.get))
	mux.HandleFunc("PUT "+path+"/{id}", accounts.Require(s.update))
	mux.HandleFunc("DELETE "+path+"/{id}", accounts.Require(s.remove))
	mux.HandleFunc("GET /rest/gidora/1/issue-link-types", accounts.Require(s.inUse))
}

// The published operations answer 404 for these too.
var (
	missing    = httpapi.Fail(http.StatusNotFound, "The kind of link was not found.")
	adminsOnly = httpapi.Fail(http.StatusNotFound, "Only server administrators can manage kinds of links.")
	nameTaken  = &httpapi.Error{Status: http.StatusNotFound, Fields: map[string]string{"name": "Another kind of link has this name."}}
)

func (s service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	all, err := metadata.ReadLinkTypes(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	out := make([]api.IssueLinkType, len(all))
	for n, t := range all {
		out[n] = t.API(s.Origin(r))
	}
	httpapi.JSON(w, http.StatusOK, api.IssueLinkTypes{IssueLinkTypes: &out})
	return nil
}

func (s service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	all, err := metadata.ReadLinkTypes(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	found, ok := metadata.FindLinkType(all, r.PathValue("id"), "")
	if !ok {
		return missing
	}
	httpapi.JSON(w, http.StatusOK, found.API(s.Origin(r)))
	return nil
}

// inUse also counts the links of each kind, for the page of administrators.
func (s service) inUse(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return httpapi.Fail(http.StatusForbidden, adminsOnly.Message)
	}
	rows, err := s.DB.Query(r.Context(), `SELECT id::text, name, inward, outward, (SELECT count(*) FROM issue_links l WHERE l.type_id = t.id)
		FROM issue_link_types t ORDER BY lower(name)`)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (t api.IssueLinkTypeInUse, err error) {
		return t, row.Scan(&t.Id, &t.Name, &t.Inward, &t.Outward, &t.Links)
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, append([]api.IssueLinkTypeInUse{}, out...))
	return nil
}

// read returns the texts in the request without the spaces around them. Without
// partial, all of them have to be there.
func read(w http.ResponseWriter, r *http.Request, u auth.User, partial bool) (api.IssueLinkType, error) {
	if !access.Administer.Allows(u.Administrator, nil) {
		return api.IssueLinkType{}, adminsOnly
	}
	in, err := httpapi.Read[api.IssueLinkType](w, r)
	if err != nil {
		return in, err
	}
	errs := map[string]string{}
	for name, text := range map[string]*string{"name": in.Name, "inward": in.Inward, "outward": in.Outward} {
		if text == nil {
			if !partial {
				errs[name] = "Enter a text."
			}
			continue
		}
		*text = strings.TrimSpace(*text)
		if n := utf8.RuneCountInString(*text); n == 0 || n > 60 || strings.ContainsAny(*text, "\r\n\x00") {
			errs[name] = "Use 1 to 60 characters on one line."
		}
	}
	if len(errs) > 0 {
		return in, httpapi.Invalid(errs)
	}
	return in, nil
}

// change runs do for someone who still is an administrator.
func (s service) change(ctx context.Context, u auth.User, do func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		var admin bool
		if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1 FOR SHARE", u.AccountID).Scan(&admin); err != nil {
			return err
		}
		if !access.Administer.Allows(admin, nil) {
			return adminsOnly
		}
		return do(tx)
	})
}

// scan reads the kind that a change returned.
func scan(row pgx.Row) (t metadata.LinkType, err error) {
	err = row.Scan(&t.ID, &t.Name, &t.Inward, &t.Outward)
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return t, missing
	case errors.As(err, &pg) && pg.ConstraintName == "issue_link_types_name":
		return t, nameTaken
	}
	return t, err
}

func (s service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := read(w, r, u, false)
	if err != nil {
		return err
	}
	var t metadata.LinkType
	err = s.change(r.Context(), u, func(tx pgx.Tx) (err error) {
		t, err = scan(tx.QueryRow(r.Context(), `INSERT INTO issue_link_types (name, inward, outward) VALUES ($1, $2, $3)
			RETURNING id, name, inward, outward`, in.Name, in.Inward, in.Outward))
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, t.API(s.Origin(r)))
	return nil
}

// update keeps the texts that the request doesn't have.
func (s service) update(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := read(w, r, u, true)
	if err != nil {
		return err
	}
	var t metadata.LinkType
	err = s.change(r.Context(), u, func(tx pgx.Tx) (err error) {
		t, err = scan(tx.QueryRow(r.Context(), `UPDATE issue_link_types
			SET name = coalesce($2, name), inward = coalesce($3, inward), outward = coalesce($4, outward)
			WHERE id::text = $1 RETURNING id, name, inward, outward`, r.PathValue("id"), in.Name, in.Inward, in.Outward))
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, t.API(s.Origin(r)))
	return nil
}

// remove also deletes the links of this kind.
func (s service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminsOnly
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return missing
	}
	err = s.change(r.Context(), u, func(tx pgx.Tx) error {
		// Someone who deletes issues deletes links too, in another order.
		if _, err := tx.Exec(r.Context(), "LOCK TABLE issue_links IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return err
		}
		tag, err := tx.Exec(r.Context(), "DELETE FROM issue_link_types WHERE id = $1", id)
		if err == nil && tag.RowsAffected() == 0 {
			return missing
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
