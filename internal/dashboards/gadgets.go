package dashboards

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

var modules = map[string]string{
	"gidora:filter-results":   "Filter results",
	"gidora:sprint-burndown":  "Sprint burndown",
	"gidora:velocity":         "Velocity",
	"gidora:status-history":   "Issues by status",
	"gidora:created-finished": "Created and finished",
	"gidora:field-counts":     "Issues by field",
	"gidora:my-issues":        "My open issues",
	"gidora:text":             "Text",
}
var noGadget = httpapi.Fail(404, "Gadget not found.")

func available(w http.ResponseWriter, r *http.Request, u auth.User) error {
	list := []api.AvailableDashboardGadget{}
	for key, title := range modules {
		list = append(list, api.AvailableDashboardGadget{ModuleKey: &key, Title: &title})
	}
	slices.SortFunc(list, func(a, b api.AvailableDashboardGadget) int { return strings.Compare(*a.ModuleKey, *b.ModuleKey) })
	httpapi.JSON(w, 200, api.AvailableDashboardGadgetsResponse{Gadgets: &list})
	return nil
}

func copyGadgets(ctx context.Context, tx pgx.Tx, source, target int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO dashboard_gadgets(dashboard_id, module_key, title, color, col, pos)
		SELECT $2, module_key, title, color, col, pos FROM dashboard_gadgets WHERE dashboard_id = $1`, source, target)
	if err != nil {
		return err
	}
	// Positions identify the matching gadget in the new layout.
	_, err = tx.Exec(ctx, `INSERT INTO dashboard_properties(gadget_id, key, value)
		SELECT b.id, p.key, p.value FROM dashboard_gadgets a JOIN dashboard_properties p ON p.gadget_id = a.id
		JOIN dashboard_gadgets b ON b.col = a.col AND b.pos = a.pos WHERE a.dashboard_id = $1 AND b.dashboard_id = $2`, source, target)
	return err
}

func (s service) gadgets(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var list []api.DashboardGadget
	err := s.with(r, u, false, func(tx pgx.Tx, id int64) error {
		q := r.URL.Query()
		if q.Has("uri") {
			return invalid("uri", "Use a local module.")
		}
		var keys []string
		var ids []int64
		for _, v := range q["moduleKey"] {
			for _, k := range strings.Split(v, ",") {
				if modules[k] == "" {
					return invalid("moduleKey", "Unknown gadget.")
				}
				keys = append(keys, k)
			}
		}
		for _, v := range q["gadgetId"] {
			for _, n := range strings.Split(v, ",") {
				if number(n) == 0 {
					return invalid("gadgetId", "Invalid gadget ID.")
				}
				ids = append(ids, number(n))
			}
		}
		rows, err := tx.Query(r.Context(), `SELECT id, module_key, title, color, col, pos FROM dashboard_gadgets
		WHERE dashboard_id = $1 AND ($2::text[] IS NULL OR module_key = ANY($2))
		AND ($3::bigint[] IS NULL OR id = ANY($3)) ORDER BY col, pos`, id, keys, ids)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.DashboardGadget, error) {
			var g api.DashboardGadget
			g.Position = &api.DashboardGadgetPosition{}
			err := row.Scan(&g.Id, &g.ModuleKey, &g.Title, &g.Color, &g.Position.Column, &g.Position.Row)
			return g, err
		})
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, api.DashboardGadgetResponse{Gadgets: &list})
	return nil
}

// Distinguish an omitted coordinate from zero.
type settings struct {
	api.DashboardGadgetSettings
	Position *struct{ Column, Row *int32 } `json:"position"`
}

func (s service) changeGadget(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	var in settings
	var readErr error
	if r.Method != "DELETE" {
		in, readErr = httpapi.Read[settings](w, r)
	}
	add := r.Method == "POST"
	item := number(r.PathValue("gadgetId"))
	var g api.DashboardGadget
	err := s.with(r, u, true, func(tx pgx.Tx, id int64) error {
		var col, pos int32
		var key, title, color string
		if !add {
			err := tx.QueryRow(ctx, `SELECT module_key, title, color, col, pos FROM dashboard_gadgets
		WHERE dashboard_id = $1 AND id = $2`, id, item).Scan(&key, &title, &color, &col, &pos)
			if errors.Is(err, pgx.ErrNoRows) {
				return noGadget
			}
			if err != nil {
				return err
			}
		}
		if readErr != nil {
			return readErr
		}
		if in.Uri != nil {
			return invalid("uri", "Use a local module.")
		}
		if add {
			if in.ModuleKey == nil || modules[*in.ModuleKey] == "" {
				return invalid("moduleKey", "Choose a local module.")
			}
			key, title, color = *in.ModuleKey, modules[*in.ModuleKey], "blue"
		} else if in.ModuleKey != nil {
			return invalid("moduleKey", "The module cannot change.")
		}
		if in.Title != nil {
			title = strings.TrimSpace(*in.Title)
			if title == "" || utf8.RuneCountInString(title) > 255 {
				return invalid("title", "Give a title of up to 255 characters.")
			}
		}
		if in.Color != nil {
			color = *in.Color
			if !api.DashboardGadgetColor(color).Valid() {
				return invalid("color", "Unknown color.")
			}
		}
		// The unique position constraint is deferred until the neighbours have moved.
		if !add && (in.Position != nil || r.Method == "DELETE") {
			if _, err := tx.Exec(ctx, `UPDATE dashboard_gadgets SET pos = pos-1 WHERE dashboard_id = $1 AND col = $2 AND pos > $3`, id, col, pos); err != nil {
				return err
			}
		}
		if r.Method == "DELETE" {
			_, err := tx.Exec(ctx, "DELETE FROM dashboard_gadgets WHERE dashboard_id = $1 AND id = $2", id, item)
			return err
		}
		if add || in.Position != nil {
			if p := in.Position; p != nil {
				if p.Column == nil || p.Row == nil || *p.Column < 0 || *p.Column > 2 || *p.Row < 0 {
					return invalid("position", "Give a column from 0 to 2 and a row from 0.")
				}
				col, pos = *p.Column, *p.Row
			}
			var total, rows int32
			if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE col = $2) FROM dashboard_gadgets WHERE dashboard_id = $1 AND id <> $3`, id, col, item).Scan(&total, &rows); err != nil {
				return err
			}
			if total >= 50 {
				return invalid("gadget", "A dashboard can have at most 50 gadgets.")
			}
			if in.Position == nil {
				pos = rows
			}
			if pos > rows {
				return invalid("position", "Choose an existing row or the next one.")
			}
			if _, err := tx.Exec(ctx, `UPDATE dashboard_gadgets SET pos = pos+1 WHERE dashboard_id = $1 AND col = $2 AND pos >= $3 AND id <> $4`, id, col, pos, item); err != nil {
				return err
			}
		}
		if !add {
			_, err := tx.Exec(ctx, "UPDATE dashboard_gadgets SET title = $3, color = $4, col = $5, pos = $6 WHERE dashboard_id = $1 AND id = $2", id, item, title, color, col, pos)
			return err
		}
		err := tx.QueryRow(ctx, `INSERT INTO dashboard_gadgets(dashboard_id, module_key, title, color, col, pos)
		VALUES($1, $2, $3, $4, $5, $6) RETURNING id`, id, key, title, color, col, pos).Scan(&item)
		g = api.DashboardGadget{Id: &item, Title: &title, ModuleKey: &key, Color: new(api.DashboardGadgetColor(color)), Position: &api.DashboardGadgetPosition{Column: col, Row: pos}}
		return err
	})
	if err != nil {
		return err
	}
	if add {
		httpapi.JSON(w, 200, g)
	} else {
		w.WriteHeader(204)
	}
	return nil
}
