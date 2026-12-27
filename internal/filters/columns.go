package filters

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// maxColumns leaves out the key and the summary, which results always show.
const maxColumns = 10

// noFilter says the same about a missing filter and one that is hidden. These
// operations document 400 for both.
func noFilter() error { return httpapi.Fail(400, "Filter not found.") }

// labels names every field that can be a column.
func (s service) labels(ctx context.Context, origin string) (map[string]string, error) {
	out := map[string]string{"issuekey": "Key"}
	for _, f := range s.system(origin) {
		out[*f.Id] = *f.Name
	}
	custom, err := fields.List(ctx, s.DB, nil)
	for _, f := range custom {
		out[f.Key()] = f.Name
	}
	return out, err
}

func (s service) columns(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return noFilter()
	}
	ctx := r.Context()
	var own bool
	var chosen *[]string
	err = s.DB.QueryRow(ctx, "SELECT f.owner = $1, f.columns FROM filters f WHERE f.id = $2 AND "+visible, u.AccountID, id).Scan(&own, &chosen)
	if errors.Is(err, pgx.ErrNoRows) {
		return noFilter()
	}
	if err != nil {
		return err
	}
	if r.Method == "GET" {
		if chosen == nil {
			return httpapi.Fail(404, "This filter has no columns of its own.")
		}
		return s.writeColumns(w, r, *chosen)
	}
	if !own {
		return notOwner
	}
	chosen = nil
	if r.Method == "PUT" {
		in, err := httpapi.Read[api.ColumnRequestBody](w, r)
		if err != nil {
			return err
		}
		chosen = &[]string{}
		if in.Columns != nil {
			chosen = in.Columns
		}
		labels, err := s.labels(ctx, s.Origin(r))
		if err != nil {
			return err
		}
		if message := checkColumns(*chosen, labels); message != "" {
			return httpapi.Invalid(map[string]string{"columns": message})
		}
	}
	tag, err := s.DB.Exec(ctx, "UPDATE filters SET columns=$3 WHERE owner=$1 AND id=$2", u.AccountID, id, chosen)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return noFilter()
	}
	if r.Method == "DELETE" {
		w.WriteHeader(204)
		return nil
	}
	httpapi.JSON(w, 200, map[string]any{})
	return nil
}

// writeColumns leaves out fields that are in the trash or gone since the columns were saved.
func (s service) writeColumns(w http.ResponseWriter, r *http.Request, ids []string) error {
	labels, err := s.labels(r.Context(), s.Origin(r))
	if err != nil {
		return err
	}
	out := []api.ColumnItem{}
	for _, id := range ids {
		if label, ok := labels[id]; ok {
			out = append(out, api.ColumnItem{Label: &label, Value: &id})
		}
	}
	httpapi.JSON(w, 200, out)
	return nil
}

// usual are the columns until an administrator chooses others.
var usual = []string{"issuetype", "issuekey", "summary", "status", "priority", "assignee", "updated"}

func (s service) defaultColumns(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	var chosen *[]string
	if err := s.DB.QueryRow(r.Context(), "SELECT columns FROM search_columns").Scan(&chosen); err != nil {
		return err
	}
	if chosen == nil {
		chosen = &usual
	}
	return s.writeColumns(w, r, *chosen)
}

func (s service) setDefaultColumns(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return httpapi.Fail(403, "Only server administrators can choose the usual columns.")
	}
	ids, err := readColumns(w, r)
	if err != nil {
		return err
	}
	labels, err := s.labels(r.Context(), s.Origin(r))
	if err != nil {
		return err
	}
	if message := checkColumns(ids, labels); message != "" {
		refused := httpapi.Invalid(map[string]string{"columns": message})
		if message == unknownColumn {
			refused.Status = 404 // as published
		}
		return refused
	}
	var chosen *[]string // an empty list goes back to the usual ones
	if len(ids) > 0 {
		chosen = &ids
	}
	if _, err := s.DB.Exec(r.Context(), "UPDATE search_columns SET columns = $1", chosen); err != nil {
		return err
	}
	w.WriteHeader(200) // published without a body
	return nil
}

// readColumns takes a form, as in the example of the published description, or JSON.
func readColumns(w http.ResponseWriter, r *http.Request) ([]string, error) {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != "multipart/form-data" && kind != "application/x-www-form-urlencoded" {
		in, err := httpapi.Read[api.ColumnRequestBody](w, r)
		if err != nil || in.Columns == nil {
			return nil, err
		}
		return *in.Columns, nil
	}
	const limit = 1 << 20
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	err := r.ParseForm()
	if err == nil && kind == "multipart/form-data" {
		err = r.ParseMultipartForm(limit)
	}
	if err != nil {
		return nil, httpapi.Fail(400, "The form can't be read.")
	}
	return r.PostForm["columns"], nil
}

const unknownColumn = "Use the IDs of fields that are navigable."

func checkColumns(ids []string, labels map[string]string) string {
	count := 0
	for n, id := range ids {
		if _, ok := labels[id]; !ok {
			return unknownColumn
		}
		if slices.Contains(ids[:n], id) {
			return "Use each field once."
		}
		if id != "issuekey" && id != "summary" {
			count++
		}
	}
	if count > maxColumns {
		return "Choose up to 10 columns besides the key and the summary."
	}
	return ""
}
