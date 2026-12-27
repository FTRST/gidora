package fields

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

type Option = api.CustomFieldContextOption

var badOptions = httpapi.Invalid(map[string]string{"options": "Use distinct choices with 1 to 255 characters each."})
var noOption = httpapi.Fail(404, "The choice was not found.")

func (s service) option(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var value string
	err := s.DB.QueryRow(r.Context(), `SELECT o.value FROM custom_options o JOIN custom_fields f ON f.id = o.field_id
		WHERE NOT f.trashed AND o.id::text = $2 AND `+VisibleOption("$1"), u.AccountID, r.PathValue("id")).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return noOption
	}
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, api.CustomFieldOption{Self: new(s.Origin(r) + r.URL.Path), Value: &value})
	return nil
}

// Options reads all the choices of these contexts in one query.
func Options(ctx context.Context, db metadata.Querier, contexts []int64) (map[int64][]Option, error) {
	return readOptions(ctx, db, "context_id", contexts)
}

// readOptions reads the choices by context_id or field_id. Those that lost their
// context are never offered.
func readOptions(ctx context.Context, db metadata.Querier, by string, ids []int64) (map[int64][]Option, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := db.Query(ctx, `SELECT `+by+`, id::text, value, disabled FROM custom_options
		WHERE `+by+` = ANY($1) AND context_id IS NOT NULL ORDER BY context_id, position`, ids)
	if err != nil {
		return nil, err
	}
	out := map[int64][]Option{}
	var id int64
	var o Option
	_, err = pgx.ForEachRow(rows, []any{&id, &o.Id, &o.Value, &o.Disabled}, func() error {
		out[id] = append(out[id], o)
		return nil
	})
	return out, err
}

// choices returns the IDs of the field and the context that r names, and the choices.
func choices(r *http.Request, db metadata.Querier, lock bool) (field, id int64, all []Option, err error) {
	query := `SELECT f.id, c.id FROM custom_fields f JOIN field_contexts c ON c.field_id = f.id
		WHERE NOT f.trashed AND 'customfield_' || f.id = $1 AND c.id::text = $2 AND f.kind IN ('select', 'multiselect')`
	if lock {
		query += " FOR UPDATE"
	}
	rows, err := db.Query(r.Context(), query, r.PathValue("fieldId"), r.PathValue("contextId"))
	if err != nil {
		return 0, 0, nil, err
	}
	ids, err := pgx.CollectOneRow(rows, pgx.RowToStructByPos[struct{ Field, Context int64 }])
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, nil, missing
	}
	if err != nil {
		return 0, 0, nil, err
	}
	options, err := Options(r.Context(), db, []int64{ids.Context})
	return ids.Field, ids.Context, options[ids.Context], err
}

func (s service) options(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	_, _, all, err := choices(r, s.DB, false)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	out := []Option{}
	for _, o := range all {
		if (!q.Has("optionId") || q.Get("optionId") == o.Id) && strings.Contains(strings.ToLower(o.Value), strings.ToLower(q.Get("query"))) {
			out = append(out, o)
		}
	}
	return page(w, r, s.Origin(r), out)
}

func (s service) mutate(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	var out []Option
	var create api.BulkCustomFieldOptionCreateRequest
	var update api.BulkCustomFieldOptionUpdateRequest
	var reorder api.OrderOfCustomFieldOptions
	var err error
	moving := strings.HasSuffix(r.Pattern, "/move")
	switch {
	case r.Method == "POST":
		create, err = httpapi.Read[api.BulkCustomFieldOptionCreateRequest](w, r)
	case moving:
		reorder, err = httpapi.Read[api.OrderOfCustomFieldOptions](w, r)
	case r.Method == "PUT":
		update, err = httpapi.Read[api.BulkCustomFieldOptionUpdateRequest](w, r)
	}
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		field, id, all, err := choices(r, tx, true)
		if err != nil {
			return err
		}
		switch {
		case r.Method == "DELETE":
			if err := notInMoves(ctx, tx, "choice", r.PathValue("fieldId"), []string{r.PathValue("optionId")}); err != nil {
				return err
			}
			if err := access.InTrash(ctx, tx, `EXISTS (SELECT 1 FROM custom_values v JOIN issues i ON i.id = v.issue_id
				WHERE i.project_id = p.id AND v.field_id = $1 AND v.option_id::text = $2)`, field, r.PathValue("optionId")); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, "DELETE FROM custom_options WHERE context_id = $1 AND id::text = $2", id, r.PathValue("optionId"))
			if err == nil && tag.RowsAffected() == 0 {
				return noOption
			}
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE field_contexts SET default_value =
				nullif(array_to_string(array_remove(string_to_array(default_value, ','), $2), ','), '') WHERE id = $1`, id, r.PathValue("optionId"))
			return err
		case r.Method == "POST":
			b := create
			if b.Options == nil || len(*b.Options) == 0 {
				return badOptions
			}
			if len(all)+len(*b.Options) > 1000 {
				return httpapi.Fail(400, "There can be at most 1000 choices.")
			}
			var values []string
			var disabled []bool
			for _, o := range *b.Options {
				v := strings.TrimSpace(o.Value)
				if o.OptionId != nil || !valid(v) {
					return badOptions
				}
				values = append(values, v)
				disabled = append(disabled, o.Disabled != nil && *o.Disabled)
			}
			rows, err := tx.Query(ctx, `INSERT INTO custom_options(field_id, context_id, value, disabled, position)
				SELECT $4, $1, v, d, n + coalesce((SELECT max(position) FROM custom_options WHERE context_id = $1), 0)
				FROM unnest($2::text[], $3::boolean[]) WITH ORDINALITY AS a(v, d, n)
				RETURNING id::text, value, disabled`, id, values, disabled, field)
			if err != nil {
				return err
			}
			out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (o Option, err error) {
				err = row.Scan(&o.Id, &o.Value, &o.Disabled)
				return
			})
			return err
		case moving:
			ordered := move(all, reorder)
			if ordered == nil {
				return httpapi.Fail(400, "Choose distinct options and a position or an anchor.")
			}
			_, err = tx.Exec(ctx, `UPDATE custom_options SET position = a.n FROM unnest($2::text[]) WITH ORDINALITY AS a(key, n)
				WHERE context_id = $1 AND id::text = a.key`, id, ordered)
			return err
		default:
			b := update
			if b.Options == nil || len(*b.Options) == 0 {
				return badOptions
			}
			byID := map[string]Option{}
			for _, o := range all {
				byID[o.Id] = o
			}
			var ids, values []string
			var disabled []bool
			for _, change := range *b.Options {
				o, ok := byID[change.Id]
				if !ok {
					return badOptions
				}
				delete(byID, o.Id)
				if change.Value != nil {
					o.Value = strings.TrimSpace(*change.Value)
				}
				if !valid(o.Value) {
					return badOptions
				}
				if change.Disabled != nil {
					o.Disabled = *change.Disabled
				}
				out = append(out, o)
				ids = append(ids, o.Id)
				values = append(values, o.Value)
				disabled = append(disabled, o.Disabled)
			}
			_, err = tx.Exec(ctx, `UPDATE custom_options SET value = a.v, disabled = a.d
				FROM unnest($2::text[], $3::text[], $4::boolean[]) AS a(key, v, d)
				WHERE context_id = $1 AND id::text = a.key`, id, ids, values, disabled)
			return err
		}
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return badOptions
		case "23503":
			return httpapi.Fail(400, "This choice is in use. Disable it instead.")
		}
	}
	if err != nil {
		return err
	}
	if out == nil {
		w.WriteHeader(204)
	} else {
		httpapi.JSON(w, 200, api.CustomFieldCreatedContextOptionsList{Options: &out})
	}
	return nil
}

func move(all []Option, b api.OrderOfCustomFieldOptions) []string {
	if b.CustomFieldOptionIds == nil || len(*b.CustomFieldOptionIds) == 0 || (b.After == nil) == (b.Position == nil) {
		return nil
	}
	moving := *b.CustomFieldOptionIds
	rest := []string{}
	for _, o := range all {
		if !slices.Contains(moving, o.Id) {
			rest = append(rest, o.Id)
		}
	}
	if len(rest)+len(moving) != len(all) {
		return nil
	}
	at := 0
	switch {
	case b.After != nil:
		at = slices.Index(rest, *b.After) + 1
		if at == 0 {
			return nil
		}
	case *b.Position == "Last":
		at = len(rest)
	case *b.Position != "First":
		return nil
	}
	return slices.Insert(rest, at, moving...)
}
