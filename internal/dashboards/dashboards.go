// Package dashboards stores layouts and settings. Reports run separately as the reader.
package dashboards

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

type service struct{ *auth.Service }

const base = "/rest/api/3/dashboard"
const properties = base + "/{id}/items/{itemId}/properties"

func Routes(mux *http.ServeMux, accounts *auth.Service) {
	s := service{accounts}
	mux.HandleFunc("GET "+base, s.Require(s.list))
	mux.HandleFunc("GET "+base+"/search", s.Require(s.list))
	mux.HandleFunc("GET "+base+"/{id}", s.Require(s.one))
	mux.HandleFunc("POST "+base, s.Require(s.save))
	mux.HandleFunc("PUT "+base+"/{id}", s.Require(s.save))
	mux.HandleFunc("POST "+base+"/{id}/copy", s.Require(s.save))
	mux.HandleFunc("DELETE "+base+"/{id}", s.Require(s.remove))
	mux.HandleFunc("PUT "+base+"/bulk/edit", s.Require(s.bulk))
	mux.HandleFunc("GET "+base+"/gadgets", s.Require(available))
	mux.HandleFunc("GET "+base+"/{id}/gadget", s.Require(s.gadgets))
	mux.HandleFunc("POST "+base+"/{id}/gadget", s.Require(s.changeGadget))
	mux.HandleFunc("GET "+properties, s.Require(s.property))
	mux.HandleFunc("GET "+properties+"/{propertyKey}", s.Require(s.property))
	for _, method := range []string{"PUT ", "DELETE "} {
		mux.HandleFunc(method+base+"/{id}/gadget/{gadgetId}", s.Require(s.changeGadget))
		mux.HandleFunc(method+properties+"/{propertyKey}", s.Require(s.property))
		mux.HandleFunc(method+"/rest/gidora/1/dashboard/{id}/favourite", s.Require(s.star))
		mux.HandleFunc(method+"/rest/gidora/1/dashboard/{id}/home", s.Require(s.setHome))
	}
	mux.HandleFunc("GET /rest/gidora/1/home", s.Require(s.home))
}

var missing = httpapi.Fail(404, "Dashboard not found.")
var forbidden = httpapi.Fail(403, "Only the owner can change this dashboard.")

func invalid(key, message string) error { return httpapi.Invalid(map[string]string{key: message}) }

func number(text string) int64 {
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n < 1 {
		return 0
	}
	return n
}

// Writers lock the parent first. Check grants in a fresh statement after any wait.
func (s service) with(r *http.Request, u auth.User, owner bool, fn func(pgx.Tx, int64) error) error {
	ctx := r.Context()
	id := number(r.PathValue("id"))
	opts := pgx.TxOptions{}
	read := r.Method == "GET" || r.Method == "HEAD"
	if read {
		opts = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	}
	return pgx.BeginTxFunc(ctx, s.DB, opts, func(tx pgx.Tx) error {
		if id == 0 {
			return missing
		}
		if !read {
			tag, err := tx.Exec(ctx, "SELECT d.id FROM dashboards d WHERE d.id = $2 AND "+visible+" FOR UPDATE", u.AccountID, id)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return missing
			}
		}
		var own bool
		err := tx.QueryRow(ctx, "SELECT d.owner = $1 FROM dashboards d WHERE d.id = $2 AND "+visible, u.AccountID, id).Scan(&own)
		if errors.Is(err, pgx.ErrNoRows) {
			return missing
		}
		if err != nil {
			return err
		}
		if owner && !own {
			return forbidden
		}
		return fn(tx, id)
	})
}

func recipient(ctx context.Context, tx pgx.Tx, u auth.User, next string, ids []int64) error {
	var account string
	err := tx.QueryRow(ctx, `SELECT account_id FROM users WHERE account_id = $2 AND active
		AND account_id IN (SELECT visible_users($1)) FOR UPDATE`, u.AccountID, next).Scan(&account)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpapi.Fail(404, "Person not found.")
	}
	if err != nil {
		return err
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM dashboards WHERE owner = $1 AND NOT (id = ANY($2))", next, ids).Scan(&count); err != nil {
		return err
	}
	if count+max(1, len(ids)) > 500 {
		return invalid("owner", "A person can have at most 500 dashboards.")
	}
	return nil
}

func checkName(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "dashboards_owner_name" {
		return invalid("name", "This person already has a dashboard with that name.")
	}
	return err
}

func (s service) save(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	in, readErr := httpapi.Read[api.DashboardDetails](w, r)
	var out api.Dashboard
	update := r.Method == "PUT"
	save := func(tx pgx.Tx, id int64) error {
		if readErr != nil {
			return readErr
		}
		extend, err := httpapi.Bool(r.URL.Query(), "extendAdminPermissions")
		if err != nil {
			return err
		}
		if extend || len(in.EditPermissions) > 0 {
			return invalid("editPermissions", "Only the owner can edit a dashboard.")
		}
		in.Name = strings.TrimSpace(in.Name)
		if in.Name == "" || utf8.RuneCountInString(in.Name) > 255 {
			return invalid("name", "Give a name of up to 255 characters.")
		}
		if in.Description != nil && utf8.RuneCountInString(*in.Description) > 10000 {
			return invalid("description", "Use up to 10000 characters.")
		}
		source := id
		if !update && source != 0 {
			if len(in.SharePermissions) > 0 {
				return invalid("sharePermissions", "A copy must be private.")
			}
			if in.Description == nil {
				if err := tx.QueryRow(ctx, "SELECT description FROM dashboards WHERE id = $1", source).Scan(&in.Description); err != nil {
					return err
				}
			}
		}
		shares, kept, err := replacement(ctx, tx, u, []int64{id}, in.SharePermissions)
		if err != nil {
			return err
		}
		if update {
			_, err = tx.Exec(ctx, "UPDATE dashboards SET name = $2, description = coalesce($3, '') WHERE id = $1", id, in.Name, in.Description)
		} else {
			if err := recipient(ctx, tx, u, u.AccountID, []int64{}); err != nil {
				return err
			}
			err = tx.QueryRow(ctx, "INSERT INTO dashboards(owner, name, description) VALUES ($1, $2, coalesce($3, '')) RETURNING id", u.AccountID, in.Name, in.Description).Scan(&id)
		}
		if err != nil {
			return checkName(err)
		}
		if !update && source != 0 {
			if err := copyGadgets(ctx, tx, source, id); err != nil {
				return err
			}
		}
		if err := changeShares(ctx, tx, []int64{id}, "changePermission", shares, kept...); err != nil {
			return err
		}
		out, err = s.readOne(r, tx, u, id)
		return err
	}
	var err error
	if r.PathValue("id") == "" {
		err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error { return save(tx, 0) })
	} else {
		err = s.with(r, u, update, save)
	}
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, out)
	return nil
}

func (s service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	err := s.with(r, u, true, func(tx pgx.Tx, id int64) error {
		_, err := tx.Exec(r.Context(), "DELETE FROM dashboards WHERE id = $1", id)
		return err
	})
	if err == nil {
		w.WriteHeader(204)
	}
	return err
}

func (s service) star(w http.ResponseWriter, r *http.Request, u auth.User) error {
	query := "DELETE FROM dashboard_favourites WHERE dashboard_id = $1 AND account_id = $2"
	if r.Method == "PUT" {
		query = "INSERT INTO dashboard_favourites VALUES($1, $2) ON CONFLICT DO NOTHING"
	}
	err := s.with(r, u, false, func(tx pgx.Tx, id int64) error {
		_, err := tx.Exec(r.Context(), query, id, u.AccountID)
		return err
	})
	if err == nil {
		w.WriteHeader(204)
	}
	return err
}
