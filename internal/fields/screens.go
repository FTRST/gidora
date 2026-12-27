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
	Name string `json:"name,omitempty"`
	Kind string `json:"kind,omitempty"`
}

func Screen(ctx context.Context, db metadata.Querier, viewer string, project int64, kind int) ([]ScreenField, error) {
	return Form(ctx, db, viewer, project, kind, "")
}

// Form uses the assigned screen unless the workflow names one. It leaves out fields
// that don't exist for the project and type, and requires no version if all are
// archived. Only moves take a comment and a resolution.
func Form(ctx context.Context, db metadata.Querier, viewer string, project int64, kind int, screenID string) ([]ScreenField, error) {
	rows, err := db.Query(ctx, `SELECT CASE WHEN item->>'key' IN ('versions', 'fixVersions') AND NOT EXISTS (
			SELECT 1 FROM versions v WHERE v.project_id = $1 AND NOT v.archived) THEN item || '{"required": false}' ELSE item END, coalesce(c.name,''), coalesce(c.kind,'')
		FROM screens s CROSS JOIN LATERAL jsonb_array_elements(s.fields) WITH ORDINALITY AS f(item, pos)
		LEFT JOIN custom_fields c ON 'customfield_' || c.id = item->>'key'
		WHERE $1::bigint IN (SELECT visible_projects($2)) AND s.id = coalesce(nullif($4::text,'')::bigint, (
			SELECT screen_id FROM screen_assignments
			WHERE project_id = $1 AND project_id IN (SELECT visible_projects($2))
				AND type_id IN ('', $3) ORDER BY type_id DESC LIMIT 1), 1)
		AND (item->>'key' <> 'components' OR EXISTS (SELECT 1 FROM components part WHERE part.project_id = $1))
		AND (item->>'key' NOT IN ('versions', 'fixVersions') OR EXISTS (SELECT 1 FROM versions v WHERE v.project_id = $1))
		AND (c.id IS NULL OR NOT c.trashed AND EXISTS (SELECT 1 FROM field_context(c.id, $1, $3::text::integer))) ORDER BY pos`, project, viewer, strconv.Itoa(kind), screenID)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ScreenField, error) {
		var f ScreenField
		err := row.Scan(&f.IssueScreenField, &f.Name, &f.Kind)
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
				rows = append(rows, api.IssueScreenField{Key: f.Key, Create: *f.Create, Edit: *f.Edit, Page: *f.Page, Required: *f.Required})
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
	rows, err := tx.Query(ctx, `SELECT id::text, name, coalesce((
			SELECT jsonb_agg(item ORDER BY pos)
			FROM jsonb_array_elements(fields) WITH ORDINALITY AS f(item,pos)
			WHERE NOT EXISTS (SELECT 1 FROM custom_fields WHERE trashed AND 'customfield_' || id = item->>'key')),'[]')
		FROM screens ORDER BY screens.id`)
	if err != nil {
		return err
	}
	result.Screens, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.IssueScreen, error) {
		var s api.IssueScreen
		err := row.Scan(&s.Id, &s.Name, &s.Fields)
		return s, err
	})
	if err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `SELECT screen_id::text, type_id, project_id::text FROM screen_assignments
		WHERE project_id IN (SELECT visible_projects($1)) ORDER BY project_id, type_id`, viewer)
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
		err := tx.QueryRow(ctx, `SELECT id FROM projects WHERE id::text = $1 AND id IN (SELECT visible_projects($2)) FOR SHARE`, *b.ProjectId, viewer).Scan(&project)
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
			err := tx.QueryRow(ctx, "SELECT name, fields FROM screens WHERE id::text = $1", s.Id).Scan(&s.Name, &s.Fields)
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
		if s.Id == "" {
			_, err = tx.Exec(ctx, `DELETE FROM screen_assignments WHERE project_id = $1 AND type_id = $2 AND project_id IN (SELECT visible_projects($3))`, project, *b.IssueTypeId, viewer)
		} else {
			_, err = tx.Exec(ctx, `INSERT INTO screen_assignments(project_id, type_id, screen_id)
				SELECT $1::bigint, $2, id FROM screens WHERE id::text = $3 AND $1 IN (SELECT visible_projects($4))
				ON CONFLICT(project_id, type_id) DO UPDATE SET screen_id = excluded.screen_id`, project, *b.IssueTypeId, s.Id, viewer)
		}
		return err
	case "delete":
		var names []string
		err := tx.QueryRow(ctx, `SELECT ARRAY(SELECT name FROM workflows w WHERE EXISTS (
			SELECT FROM jsonb_array_elements(w.transitions) t WHERE t #>> '{transitionScreen,parameters,screenId}' = $1)
			ORDER BY name)`, s.Id).Scan(&names)
		if err != nil {
			return err
		}
		if len(names) > 0 {
			return httpapi.Fail(409, "First remove the screen from these workflows: "+strings.Join(names, ", ")+".")
		}
		tag, err := tx.Exec(ctx, `DELETE FROM screens WHERE id::text = $1 AND id <> 1 AND NOT EXISTS
			(SELECT 1 FROM screen_assignments WHERE screen_id = screens.id AND project_id IN (SELECT visible_projects($2)))`, s.Id, viewer)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpapi.Fail(409, "This screen is in use.")
		}
		return nil
	}
	if b.Name != nil {
		s.Name = strings.TrimSpace(*b.Name)
	}
	if !valid(s.Name) {
		return badName
	}
	if b.Fields != nil {
		active, err := List(ctx, tx, nil)
		if err != nil {
			return err
		}
		allowed := map[string]bool{"description": true, "priority": true, "labels": true, "timetracking": true, "components": true, "versions": true, "fixVersions": true, "duedate": true, "assignee": true, "reporter": true, "comment": true, "resolution": true}
		for _, f := range active {
			allowed[f.Key()] = true
		}
		next := *b.Fields
		seen := map[string]bool{}
		for _, f := range next {
			if !allowed[f.Key] || seen[f.Key] {
				return httpapi.Invalid(map[string]string{"fields": "Choose each active field at most once."})
			}
			seen[f.Key] = true
		}
		for j, f := range s.Fields {
			if !allowed[f.Key] {
				next = slices.Insert(next, min(j, len(next)), f)
			}
		}
		s.Fields = next
	}
	if s.Fields == nil {
		return httpapi.Fail(400, "Supply the screen fields.")
	}
	if b.Action == "create" {
		_, err = tx.Exec(ctx, "INSERT INTO screens(name, fields) VALUES ($1, $2)", s.Name, s.Fields)
	} else {
		_, err = tx.Exec(ctx, "UPDATE screens SET name = $1, fields = $2 WHERE id::text = $3", s.Name, s.Fields, s.Id)
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return httpapi.Invalid(map[string]string{"name": "Choose another name."})
	}
	return err
}
