package fields

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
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

// The revision also locks the absence of a project or type override.
func LockScreens(ctx context.Context, tx pgx.Tx) (int, error) {
	var v int
	err := tx.QueryRow(ctx, "SELECT version FROM screen_revision FOR SHARE").Scan(&v)
	return v, err
}

func changeRevision(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "UPDATE screen_revision SET version = version + 1")
	return err
}

type ScreenField struct {
	api.IssueScreenField
	Tab  string `json:"tab,omitempty"`
	Name string `json:"name,omitempty"`
	Kind string `json:"kind,omitempty"`
}

func Screen(ctx context.Context, db metadata.Querier, viewer string, project int64, kind int) ([]ScreenField, error) {
	return Form(ctx, db, viewer, project, kind, "", "edit")
}

// Form uses the assigned screen unless the workflow names one. It leaves out fields
// that don't exist for the project and type, and requires no version if all are
// archived. Only moves take a comment and a resolution.
func Form(ctx context.Context, db metadata.Querier, viewer string, project int64, kind int, screenID, operation string) ([]ScreenField, error) {
	rows, err := db.Query(ctx, `SELECT CASE WHEN coalesce(specific.required, base.required, false) THEN item || '{"required":true}'
			WHEN item->>'key' IN ('versions', 'fixVersions') AND NOT EXISTS (
			SELECT 1 FROM versions v WHERE v.project_id = $1 AND NOT v.archived) THEN item || '{"required": false}' ELSE item END, coalesce(c.name,''), coalesce(c.kind,''), CASE WHEN jsonb_array_length(s.tabs)>1 THEN tab->>'name' ELSE '' END
		FROM screens s CROSS JOIN LATERAL jsonb_array_elements(s.fields) WITH ORDINALITY AS f(item, pos)
		JOIN LATERAL jsonb_array_elements(s.tabs) WITH ORDINALITY AS t(tab,place)
			ON tab->>'id' = coalesce(item->>'tabId',s.tabs->0->>'id')
		LEFT JOIN custom_fields c ON 'customfield_' || c.id = item->>'key'
		LEFT JOIN field_scheme_projects fp ON fp.project_id=$1
		LEFT JOIN field_parameters base ON base.scheme_id=coalesce(fp.scheme_id,1) AND base.field_id=c.id AND base.type_id IS NULL
		LEFT JOIN field_parameters specific ON specific.scheme_id=coalesce(fp.scheme_id,1) AND specific.field_id=c.id AND specific.type_id=$3::text::integer
		WHERE $1::bigint IN (SELECT visible_projects($2)) AND s.id = coalesce(nullif($4::text,'')::bigint, (
			SELECT coalesce(ss.screens->>$5::text,ss.screens->>'default')::bigint
			FROM projects p JOIN type_screen_schemes ts ON ts.id=p.type_screen_scheme_id
			JOIN screen_schemes ss ON ss.id=coalesce(ts.mappings->>$3::text,ts.mappings->>'default')::bigint
			WHERE p.id=$1 AND p.id IN (SELECT visible_projects($2))))
		AND (item->>'key' <> 'components' OR EXISTS (SELECT 1 FROM components part WHERE part.project_id = $1))
		AND (item->>'key' NOT IN ('versions', 'fixVersions') OR EXISTS (SELECT 1 FROM versions v WHERE v.project_id = $1))
		AND (c.id IS NULL OR NOT c.trashed AND EXISTS (SELECT 1 FROM field_context(c.id, $1, $3::text::integer))) ORDER BY place,pos`, project, viewer, strconv.Itoa(kind), screenID, operation)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ScreenField, error) {
		var f ScreenField
		err := row.Scan(&f.IssueScreenField, &f.Name, &f.Kind, &f.Tab)
		return f, err
	})
	if screenID == "" {
		all = slices.DeleteFunc(all, func(f ScreenField) bool { return f.Key == "comment" || f.Key == "resolution" })
	}
	return all, err
}

func ScreenRoutes(mux *http.ServeMux, accounts *auth.Service) {
	admin := func(method string, h func(http.ResponseWriter, *http.Request, auth.User) error) {
		mux.HandleFunc(method+" /rest/gidora/1/screens", accounts.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			if !access.Administer.Allows(u.Administrator, nil) {
				return httpapi.Fail(403, "Only server administrators can manage screens.")
			}
			return h(w, r, u)
		}))
	}
	admin("GET", func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var result api.ScreenCatalogue
		err := pgx.BeginFunc(r.Context(), accounts.DB, func(tx pgx.Tx) error {
			return readScreens(r.Context(), tx, u.AccountID, &result)
		})
		if err != nil {
			return err
		}
		httpapi.JSON(w, 200, result)
		return nil
	})
	admin("POST", func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		// Distinguish an omitted checkbox from an explicit false in a replacement list.
		change, err := httpapi.Read[struct {
			api.ScreenChange
			Fields *[]struct {
				Key                          string
				TabId                        *string
				Create, Edit, Page, Required *bool
			} `json:"fields"`
		}](w, r)
		if err != nil {
			return err
		}
		if change.Fields != nil {
			rows := make([]api.IssueScreenField, 0, len(*change.Fields))
			for _, f := range *change.Fields {
				if f.Create == nil || f.Edit == nil || f.Page == nil || f.Required == nil {
					return httpapi.Invalid(map[string]string{"fields": "Supply all four settings for each field."})
				}
				rows = append(rows, api.IssueScreenField{Key: f.Key, TabId: f.TabId, Create: *f.Create, Edit: *f.Edit, Page: *f.Page, Required: *f.Required})
			}
			change.ScreenChange.Fields = &rows
		}
		err = pgx.BeginFunc(r.Context(), accounts.DB, func(tx pgx.Tx) error {
			if err := audit.Record(r.Context(), tx, u.AccountID, "api"); err != nil {
				return err
			}
			return saveScreen(r.Context(), tx, u.AccountID, change.ScreenChange)
		})
		if err != nil {
			return err
		}
		w.WriteHeader(204)
		return nil
	})
}

func readScreens(ctx context.Context, tx pgx.Tx, viewer string, result *api.ScreenCatalogue) error {
	version, err := LockScreens(ctx, tx)
	if err != nil {
		return err
	}
	result.Version = version
	rows, err := tx.Query(ctx, `SELECT id::text, name,tabs, coalesce((
			SELECT jsonb_agg(item ORDER BY pos)
			FROM jsonb_array_elements(fields) WITH ORDINALITY AS f(item,pos)
			WHERE NOT EXISTS (SELECT 1 FROM custom_fields WHERE trashed AND 'customfield_' || id = item->>'key')),'[]')
		FROM screens ORDER BY screens.id`)
	if err != nil {
		return err
	}
	result.Screens, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.IssueScreen, error) {
		var s api.IssueScreen
		err := row.Scan(&s.Id, &s.Name, &s.Tabs, &s.Fields)
		return s, err
	})
	if err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `SELECT ss.screens->>'create', ss.screens->>'edit', ss.screens->>'default',
            CASE WHEN m.key='default' THEN '' ELSE m.key END, p.id::text, ts.id::text, ss.screens->>'view'
        FROM projects p JOIN type_screen_schemes ts ON ts.id=p.type_screen_scheme_id
        CROSS JOIN LATERAL jsonb_each_text(ts.mappings) m JOIN screen_schemes ss ON ss.id=m.value::bigint
        WHERE p.id IN (SELECT visible_projects($1))
            AND NOT (m.key='default' AND ss.screens='{"default":1}'::jsonb AND (ts.automatic OR ts.id=1))
        ORDER BY p.id,4`, viewer)
	if err != nil {
		return err
	}
	result.Assignments, err = pgx.CollectRows(rows, pgx.RowToStructByPos[api.ScreenAssignment])
	return err
}

func saveScreen(ctx context.Context, tx pgx.Tx, viewer string, b api.ScreenChange) error {
	if !b.Action.Valid() || b.Version < 1 || b.Version > 2147483647 ||
		b.Id != nil && strings.ContainsRune(*b.Id, 0) || b.ProjectId != nil && strings.ContainsRune(*b.ProjectId, 0) {
		return httpapi.Fail(400, "Invalid screen change.")
	}
	// Issue writes also take the project lock before the revision lock.
	var project int64
	if b.Action == "assign" {
		if b.ProjectId == nil || b.IssueTypeId == nil {
			return httpapi.Fail(400, "Choose a project and scope.")
		}
		err := tx.QueryRow(ctx, `SELECT id FROM projects WHERE id::text = $1 AND id IN (SELECT visible_projects($2)) FOR UPDATE`, *b.ProjectId, viewer).Scan(&project)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.Fail(404, "Project not found.")
		}
		if err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, "UPDATE screen_revision SET version = version + 1 WHERE version = $1", b.Version)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpapi.Fail(409, "Reload the screens and try again.")
	}
	// Whoever deletes a type takes this lock too.
	if b.Action == "assign" && *b.IssueTypeId != "" {
		types, err := metadata.ReadTypes(ctx, tx, viewer)
		if err != nil {
			return err
		}
		if _, ok := metadata.FindType(types, *b.IssueTypeId, ""); !ok {
			return httpapi.Fail(400, "Unknown issue type.")
		}
	}
	var s api.IssueScreen
	if b.Action != "create" {
		if b.Id == nil {
			return httpapi.Invalid(map[string]string{"id": "Choose a screen."})
		}
		s.Id = *b.Id
		if b.Action != "assign" || s.Id != "" {
			err := tx.QueryRow(ctx, "SELECT name, fields,tabs FROM screens WHERE id::text = $1", s.Id).Scan(&s.Name, &s.Fields, &s.Tabs)
			if errors.Is(err, pgx.ErrNoRows) {
				return httpapi.Fail(404, "Screen not found.")
			}
			if err != nil {
				return err
			}
		}
	}
	switch b.Action {
	case "assign":
		return assignScreen(ctx, tx, viewer, project, b)
	case "delete":
		return deleteScreen(ctx, tx, s.Id, 409)
	}
	if b.Name != nil {
		s.Name = strings.TrimSpace(*b.Name)
	}
	if !valid(s.Name) {
		return badName
	}
	if b.Fields != nil {
		allowed, err := screenFields(ctx, tx)
		if err != nil {
			return err
		}
		next := *b.Fields
		seen := map[string]bool{}
		for _, f := range next {
			if allowed[f.Key] == "" || seen[f.Key] {
				return httpapi.Invalid(map[string]string{"fields": "Choose each active field at most once."})
			}
			seen[f.Key] = true
		}
		for j, f := range s.Fields {
			if allowed[f.Key] == "" {
				next = slices.Insert(next, min(j, len(next)), f)
			}
		}
		s.Fields = next
	}
	if s.Fields == nil {
		return httpapi.Fail(400, "Supply the screen fields.")
	}
	if b.Tabs == nil && s.Tabs == nil {
		b.Tabs = &[]api.ScreenableTab{{Id: new(int64(-1)), Name: "Main"}}
	}
	if b.Tabs != nil {
		if err := setTabs(ctx, tx, &s, *b.Tabs); err != nil {
			return err
		}
	}
	if err := normalizeTabs(&s); err != nil {
		return err
	}
	if b.Action == "create" {
		_, err = tx.Exec(ctx, "INSERT INTO screens(name,fields,tabs) VALUES ($1,$2,$3)", s.Name, s.Fields, s.Tabs)
	} else {
		_, err = tx.Exec(ctx, "UPDATE screens SET name=$1,fields=$2,tabs=$3 WHERE id::text=$4", s.Name, s.Fields, s.Tabs, s.Id)
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return httpapi.Invalid(map[string]string{"name": "Choose another name."})
	}
	return err
}
