// Package filters stores private saved searches.
package filters

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
)

type service struct {
	*auth.Service
	system func(string) []api.FieldDetails
}

const base = "/rest/api/3/filter"

func Routes(mux *http.ServeMux, accounts *auth.Service, system func(string) []api.FieldDetails) {
	s := service{accounts, system}
	mux.HandleFunc("POST "+base, s.Require(s.save))
	mux.HandleFunc("PUT "+base+"/{id}", s.Require(s.save))
	mux.HandleFunc("GET "+base+"/{id}", s.Require(s.one))
	mux.HandleFunc("DELETE "+base+"/{id}", s.Require(s.one))
	for _, method := range []string{"PUT", "DELETE"} {
		mux.HandleFunc(method+" "+base+"/{id}/favourite", s.Require(s.one))
	}
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		mux.HandleFunc(method+" "+base+"/{id}/columns", s.Require(s.columns))
	}
	for _, path := range []string{"/my", "/favourite", "/search"} {
		mux.HandleFunc("GET "+base+path, s.Require(s.list))
	}
}

const columns = "id::text, name, description, jql, favourite"

func scan(row pgx.Row, origin string, u auth.User) (api.Filter, error) {
	var f api.Filter
	err := row.Scan(&f.Id, &f.Name, &f.Description, &f.Jql, &f.Favourite)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, missing()
	}
	if err != nil {
		return f, err
	}
	self, view := origin+base+"/"+*f.Id, origin+"/search?filter="+*f.Id
	owner := u.API(origin, u)
	count := int64(0)
	if *f.Favourite {
		count++
	}
	f.Self, f.ViewUrl, f.Owner, f.FavouritedCount = &self, &view, &owner, &count
	return f, nil
}

func missing() error { return httpapi.Fail(404, "Filter not found.") }

func (s service) one(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return missing()
	}
	ctx := r.Context()
	const where = " WHERE owner=$1 AND id=$2"
	var row pgx.Row
	switch {
	case strings.HasSuffix(r.Pattern, "/favourite"):
		row = s.DB.QueryRow(ctx, "UPDATE filters SET favourite=$3"+where+" RETURNING "+columns, u.AccountID, id, r.Method == "PUT")
	case r.Method == "DELETE":
		tag, err := s.DB.Exec(ctx, "DELETE FROM filters"+where, u.AccountID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return missing()
		}
		w.WriteHeader(204)
		return nil
	default:
		row = s.DB.QueryRow(ctx, "SELECT "+columns+" FROM filters"+where, u.AccountID, id)
	}
	f, err := scan(row, s.Origin(r), u)
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, f)
	return nil
}

func (s service) save(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, readErr := httpapi.Read[struct {
		api.Filter
		Share     json.RawMessage `json:"sharePermissions"`
		Edit      json.RawMessage `json:"editPermissions"`
		Subscribe json.RawMessage `json:"subscriptions"`
		Shared    json.RawMessage `json:"sharedUsers"`
	}](w, r)
	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	create := r.Method == "POST"
	var id int64
	if !create {
		id, err = strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			return missing()
		}
		err = tx.QueryRow(ctx, "SELECT id FROM filters WHERE owner=$1 AND id=$2 FOR UPDATE", u.AccountID, id).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return missing()
		}
		if err != nil {
			return err
		}
	}
	if readErr != nil {
		return readErr
	}
	bad := map[string]string{}
	for field, value := range map[string]json.RawMessage{
		"sharePermissions": in.Share, "editPermissions": in.Edit,
		"subscriptions": in.Subscribe, "sharedUsers": in.Shared,
	} {
		if value != nil {
			bad[field] = "Filters are private."
		}
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 255 {
		bad["name"] = "Enter a name of up to 255 characters."
	}
	if in.Jql != nil {
		all, err := fields.List(ctx, tx, nil)
		if err != nil {
			return err
		}
		if _, err := jql.NewCatalog(all, u.Administrator).Parse(*in.Jql); err != nil {
			bad["jql"] = err.Error()
		}
	}
	if len(bad) > 0 {
		return httpapi.Invalid(bad)
	}
	args := []any{u.AccountID, in.Name, in.Description, in.Jql, in.Favourite}
	var row pgx.Row
	if create {
		// Count in a fresh statement after the previous creator commits.
		if _, err = tx.Exec(ctx, "SELECT account_id FROM users WHERE account_id=$1 FOR UPDATE", u.AccountID); err != nil {
			return err
		}
		var count int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM filters WHERE owner=$1", u.AccountID).Scan(&count); err != nil {
			return err
		}
		if count >= 500 {
			return httpapi.Invalid(map[string]string{"filter": "You can save at most 500 filters."})
		}
		row = tx.QueryRow(ctx, `INSERT INTO filters (owner,name,description,jql,favourite)
			VALUES ($1,$2,coalesce($3,''),coalesce($4,''),coalesce($5,false)) RETURNING `+columns, args...)
	} else {
		row = tx.QueryRow(ctx, `UPDATE filters SET name=$2,description=coalesce($3,description),
			jql=coalesce($4,jql),favourite=coalesce($5,favourite)
			WHERE owner=$1 AND id=$6 RETURNING `+columns, append(args, id)...)
	}
	f, err := scan(row, s.Origin(r), u)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return httpapi.Invalid(map[string]string{"name": "Choose a different name."})
	}
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	httpapi.JSON(w, 200, f)
	return nil
}
