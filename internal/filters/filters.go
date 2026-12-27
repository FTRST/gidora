// Package filters stores saved searches and whom they are shared with.
package filters

import (
	"context"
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
	"github.com/occupysaas/gidora/internal/search"
)

type service struct {
	*auth.Service
	system func(string) []api.FieldDetails
}

const (
	base = "/rest/api/3/filter"

	// maxFilters is how many filters one person can own.
	maxFilters = 500
)

func Routes(mux *http.ServeMux, accounts *auth.Service, system func(string) []api.FieldDetails) {
	s := service{accounts, system}
	mux.HandleFunc("POST "+base, s.Require(s.save))
	mux.HandleFunc("PUT "+base+"/{id}", s.Require(s.save))
	mux.HandleFunc("GET "+base+"/{id}", s.Require(s.one))
	mux.HandleFunc("DELETE "+base+"/{id}", s.Require(s.remove))
	for _, method := range []string{"PUT", "DELETE"} {
		mux.HandleFunc(method+" "+base+"/{id}/favourite", s.Require(s.star))
	}
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		mux.HandleFunc(method+" "+base+"/{id}/columns", s.Require(s.columns))
	}
	mux.HandleFunc("GET "+base+"/my", s.Require(s.list))
	mux.HandleFunc("GET "+base+"/favourite", s.Require(s.list))
	mux.HandleFunc("GET "+base+"/search", s.Require(s.search))
	mux.HandleFunc("GET "+base+"/defaultShareScope", s.Require(s.scope))
	mux.HandleFunc("PUT "+base+"/defaultShareScope", s.Require(s.setScope))
	mux.HandleFunc("PUT "+base+"/{id}/owner", s.Require(s.give))
	mux.HandleFunc("GET "+base+"/{id}/permission", s.Require(s.shares))
	mux.HandleFunc("POST "+base+"/{id}/permission", s.Require(s.addShare))
	mux.HandleFunc("GET "+base+"/{id}/permission/{permissionId}", s.Require(s.shares))
	mux.HandleFunc("DELETE "+base+"/{id}/permission/{permissionId}", s.Require(s.removeShare))
	mux.HandleFunc("GET /rest/gidora/1/filter/{id}/progress", s.Require(s.progress))
	mux.HandleFunc("POST /rest/gidora/1/issue-counts", s.Require(s.counts))
	mux.HandleFunc("GET /rest/api/3/settings/columns", s.Require(s.defaultColumns))
	mux.HandleFunc("PUT /rest/api/3/settings/columns", s.Require(s.setDefaultColumns))
}

const (
	// In these $1 is the viewer.
	visible   = "f.id IN (SELECT visible_filters($1))"
	favourite = "EXISTS (SELECT 1 FROM filter_favourites v WHERE v.filter_id = f.id AND v.account_id = $1)"
	from      = " FROM filters f JOIN users u ON u.account_id = f.owner WHERE "
)

// read returns filters for u, who is $1 in rest. A filter that isn't visible to
// them, which only the list for administrators has, comes without its query and
// description. So does a query of someone else that names what u can't see.
func (s service) read(ctx context.Context, tx pgx.Tx, origin string, u auth.User, rest string, args ...any) ([]api.Filter, error) {
	rows, err := tx.Query(ctx, "SELECT f.id, f.name, f.description, f.jql, "+favourite+", "+visible+", "+auth.Columns+from+rest,
		append([]any{u.AccountID}, args...)...)
	if err != nil {
		return nil, err
	}
	ids, all := []int64{}, []int64{}
	queries, others := []string{}, []int{}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (f api.Filter, err error) {
		var id int64
		var text, query string
		var star, seen bool
		var owner auth.User
		if err := row.Scan(&id, &f.Name, &text, &query, &star, &seen,
			&owner.AccountID, &owner.Email, &owner.DisplayName, &owner.Administrator, &owner.Active, &owner.TimeZone); err != nil {
			return f, err
		}
		if owner.AccountID == u.AccountID {
			f.Jql = &query
		} else if seen {
			queries, others = append(queries, query), append(others, len(ids))
		}
		if owner.AccountID == u.AccountID || !seen {
			all = append(all, id)
		}
		if seen {
			f.Description = &text
		}
		// Other people's stars would say that there are other people.
		count := int64(0)
		if star {
			count++
		}
		number := strconv.FormatInt(id, 10)
		self, view, person := origin+base+"/"+number, origin+"/search?filter="+number, owner.API(origin, u)
		f.Id, f.Self, f.ViewUrl, f.Owner, f.Favourite, f.FavouritedCount = &number, &self, &view, &person, &star, &count
		ids = append(ids, id)
		return f, nil
	})
	if err != nil {
		return nil, err
	}
	readable, err := search.Readable(ctx, tx, u, queries)
	if err != nil {
		return nil, err
	}
	for i, n := range others {
		if readable[i] {
			out[n].Jql = &queries[i]
		}
	}
	shares, err := readShares(ctx, tx, origin, u, ids, all)
	if err != nil {
		return nil, err
	}
	for i, id := range ids {
		list := append([]api.SharePermission{}, shares[id]...)
		out[i].SharePermissions = &list
	}
	return out, nil
}

// readOne is read for one filter that u can see.
func (s service) readOne(ctx context.Context, tx pgx.Tx, r *http.Request, u auth.User, id int64) (api.Filter, error) {
	found, err := s.read(ctx, tx, s.Origin(r), u, "f.id = $2 AND "+visible, id)
	if err == nil && len(found) == 0 {
		err = missing()
	}
	if err != nil {
		return api.Filter{}, err
	}
	return found[0], nil
}

// view runs fn with one snapshot, so that a filter isn't shown with a query or
// sharing from another moment.
func (s service) view(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, fn)
}

func missing() error { return httpapi.Fail(404, "Filter not found.") }

var notOwner = httpapi.Fail(403, "Only the owner of a filter can change it.")

func filterID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, missing()
	}
	return id, nil
}

// lockOwn locks a filter of u. It returns missing or notOwner for others.
func lockOwn(ctx context.Context, tx pgx.Tx, u auth.User, id int64) error {
	var own bool
	err := tx.QueryRow(ctx, "SELECT f.owner = $1 FROM filters f WHERE f.id = $2 AND "+visible+" FOR UPDATE", u.AccountID, id).Scan(&own)
	if errors.Is(err, pgx.ErrNoRows) {
		return missing()
	}
	if err == nil && !own {
		return notOwner
	}
	return err
}

func (s service) one(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := filterID(r)
	if err != nil {
		return err
	}
	var f api.Filter
	err = s.view(r.Context(), func(tx pgx.Tx) (err error) {
		f, err = s.readOne(r.Context(), tx, r, u, id)
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, f)
	return nil
}

func (s service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := filterID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := lockOwn(ctx, tx, u, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM filters WHERE id = $1", id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func setStar(ctx context.Context, tx pgx.Tx, u auth.User, id int64, on bool) error {
	query := "INSERT INTO filter_favourites (account_id, filter_id) SELECT $1, f.id FROM filters f WHERE f.id = $2 AND " + visible + " ON CONFLICT DO NOTHING"
	if !on {
		query = "DELETE FROM filter_favourites f WHERE f.account_id = $1 AND f.filter_id = $2 AND f.filter_id IN (SELECT visible_filters($1))"
	}
	_, err := tx.Exec(ctx, query, u.AccountID, id)
	return err
}

func (s service) star(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := filterID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var f api.Filter
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) (err error) {
		if err := setStar(ctx, tx, u, id, r.Method == "PUT"); err != nil {
			return err
		}
		f, err = s.readOne(ctx, tx, r, u, id)
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, f)
	return nil
}

func (s service) save(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, readErr := httpapi.Read[struct {
		api.Filter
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
		if id, err = filterID(r); err != nil {
			return err
		}
		if err = lockOwn(ctx, tx, u, id); err != nil {
			return err
		}
	}
	if readErr != nil {
		return readErr
	}
	bad := map[string]string{}
	for field, value := range map[string]json.RawMessage{
		"editPermissions": in.Edit, "subscriptions": in.Subscribe, "sharedUsers": in.Shared,
	} {
		if value != nil {
			bad[field] = "This can't be set. Only the owner of a filter can change it."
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
	var shares []Share
	if in.SharePermissions != nil {
		if shares, err = resolveShares(ctx, tx, u, fromList(*in.SharePermissions)); err != nil {
			return err
		}
	}
	if create {
		var everyone bool
		// Count in a fresh statement after the previous creator commits.
		if err = tx.QueryRow(ctx, "SELECT share_filters FROM users WHERE account_id=$1 FOR UPDATE", u.AccountID).Scan(&everyone); err != nil {
			return err
		}
		if everyone && in.SharePermissions == nil {
			shares = []Share{{}}
		}
		if err = checkCount(ctx, tx, u.AccountID); err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO filters (owner,name,description,jql)
			VALUES ($1,$2,coalesce($3,''),coalesce($4,'')) RETURNING id`, u.AccountID, in.Name, in.Description, in.Jql).Scan(&id)
	} else {
		_, err = tx.Exec(ctx, "UPDATE filters SET name=$2, description=coalesce($3,description), jql=coalesce($4,jql) WHERE id=$1",
			id, in.Name, in.Description, in.Jql)
	}
	if nameTaken(err) {
		return httpapi.Invalid(map[string]string{"name": "Choose a different name."})
	}
	if err != nil {
		return err
	}
	if create || in.SharePermissions != nil {
		if err = replaceShares(ctx, tx, id, shares); err != nil {
			return err
		}
	}
	if in.Favourite != nil {
		if err = setStar(ctx, tx, u, id, *in.Favourite); err != nil {
			return err
		}
	}
	f, err := s.readOne(ctx, tx, r, u, id)
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	httpapi.JSON(w, 200, f)
	return nil
}

func nameTaken(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.ConstraintName == "filters_owner_name"
}

// checkCount says whether someone, whose account is locked, can own another filter.
func checkCount(ctx context.Context, tx pgx.Tx, owner string) error {
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM filters WHERE owner=$1", owner).Scan(&count); err != nil {
		return err
	}
	if count >= maxFilters {
		return httpapi.Invalid(map[string]string{"filter": "A person can have at most 500 filters."})
	}
	return nil
}
