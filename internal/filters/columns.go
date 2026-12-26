package filters

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// maxColumns leaves out the key and the summary, which results always show.
const maxColumns = 10

// noFilter says the same about a missing filter and someone else's. These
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
	var chosen *[]string
	if r.Method == "GET" {
		err = s.DB.QueryRow(ctx, "SELECT columns FROM filters WHERE owner=$1 AND id=$2", u.AccountID, id).Scan(&chosen)
		if errors.Is(err, pgx.ErrNoRows) {
			return noFilter()
		}
		if err != nil {
			return err
		}
		if chosen == nil {
			return httpapi.Fail(404, "This filter has no columns of its own.")
		}
		labels, err := s.labels(ctx, s.Origin(r))
		if err != nil {
			return err
		}
		out := []api.ColumnItem{}
		for _, id := range *chosen {
			// A field can be in the trash or gone since the columns were saved.
			if label, ok := labels[id]; ok {
				out = append(out, api.ColumnItem{Label: &label, Value: &id})
			}
		}
		httpapi.JSON(w, 200, out)
		return nil
	}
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

func checkColumns(ids []string, labels map[string]string) string {
	count := 0
	for n, id := range ids {
		if _, ok := labels[id]; !ok {
			return "Use the IDs of fields that are navigable."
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
