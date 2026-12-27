// Package fields manages the custom fields shared by all projects.
package fields

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

const prefix = "com.atlassian.jira.plugin.system.customfieldtypes:"

var types = map[string]string{
	"textfield": "string", "textarea": "string", "float": "number", "datepicker": "date", "datetime": "datetime",
	"select": "option", "multiselect": "option", "userpicker": "user", "multiuserpicker": "user",
}

// Kind returns the supported kind for a full Jira custom type, or an empty string.
func Kind(custom string) string {
	kind, ok := strings.CutPrefix(custom, prefix)
	if !ok || types[kind] == "" {
		return ""
	}
	return kind
}

type Field struct {
	ID                      int64
	Name, Description, Kind string
}

func (f Field) Key() string    { return "customfield_" + strconv.FormatInt(f.ID, 10) }
func (f Field) Multiple() bool { return strings.HasPrefix(f.Kind, "multi") }
func (f Field) Choices() bool  { return types[f.Kind] == "option" }

func (f Field) Schema() api.JsonTypeBean {
	kind, custom := types[f.Kind], prefix+f.Kind
	s := api.JsonTypeBean{Type: &kind, Custom: &custom, CustomId: &f.ID}
	if f.Multiple() {
		s.Items = &kind
		s.Type = new("array")
	}
	return s
}

func (f Field) Details() api.FieldDetails {
	key, schema := f.Key(), f.Schema()
	return api.FieldDetails{Id: &key, Key: &key, Name: &f.Name, Schema: &schema, Custom: new(true), Navigable: new(true)}
}

// List locks only the requested fields when called from an issue save.
func List(ctx context.Context, db metadata.Querier, lockKeys []string) ([]Field, error) {
	return list(ctx, db, lockKeys, false)
}

func list(ctx context.Context, db metadata.Querier, lockKeys []string, trashed bool) ([]Field, error) {
	query := "SELECT id, name, description, kind FROM custom_fields WHERE trashed = $1"
	args := []any{trashed}
	if lockKeys != nil {
		query += " AND 'customfield_' || id = ANY($2) ORDER BY id FOR SHARE"
		args = append(args, lockKeys)
	} else {
		query += " ORDER BY id"
	}
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Field])
}

// Named locks the fields with these keys, also those in the trash, and returns
// them with the choices of all their contexts.
func Named(ctx context.Context, tx pgx.Tx, keys []string) ([]Field, map[int64][]Option, error) {
	rows, err := tx.Query(ctx, "SELECT id, name, description, kind FROM custom_fields WHERE 'customfield_' || id = ANY($1) ORDER BY id FOR SHARE", keys)
	if err != nil {
		return nil, nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Field])
	if err != nil {
		return nil, nil, err
	}
	var ids []int64
	for _, f := range all {
		if f.Choices() {
			ids = append(ids, f.ID)
		}
	}
	options, err := readOptions(ctx, tx, "field_id", ids)
	return all, options, err
}

// notInMoves refuses to go on if an action of a move names the field, or one of the
// choices unless they are nil. Lock the field first. Someone who saves a workflow
// does that too, so this sees every use.
func notInMoves(ctx context.Context, tx pgx.Tx, what, key string, options []string) error {
	rows, err := tx.Query(ctx, `SELECT w.name FROM workflows w WHERE EXISTS (
		SELECT FROM jsonb_path_query(w.transitions, '$[*].actions[*].parameters') AS p
		WHERE p->>'field' = $1 AND ($2::text[] IS NULL OR $2 && string_to_array(p->>'value', ','))) ORDER BY 1`, key, options)
	if err != nil {
		return err
	}
	flows, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(flows) == 0 {
		return err
	}
	return httpapi.Fail(409, "First remove the "+what+" from the moves of these workflows: "+strings.Join(flows, ", ")+".")
}

type service struct {
	*auth.Service
	system func(string) []api.FieldDetails
	// says what is wrong with the text of a default value, if anything
	checkDefault func(Field, string, []Option) string
}

func Routes(mux *http.ServeMux, accounts *auth.Service, system func(string) []api.FieldDetails, checkDefault func(Field, string, []Option) string) {
	s := service{accounts, system, checkDefault}
	const base = "/rest/api/3/field"
	const one = base + "/{fieldId}"
	const options = one + "/context/{contextId}/option"
	admin := func(pattern string, h func(http.ResponseWriter, *http.Request, auth.User) error) {
		mux.HandleFunc(pattern, s.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			if !access.Administer.Allows(u.Administrator, nil) {
				return httpapi.Fail(403, "Only server administrators can manage custom fields.")
			}
			return h(w, r, u)
		}))
	}
	admin("GET /rest/gidora/1/field/{fieldId}/usage", s.usage)
	admin("POST "+base, s.create)
	for path, trashed := range map[string]bool{"/search": false, "/search/trashed": true} {
		admin("GET "+base+path, func(w http.ResponseWriter, r *http.Request, _ auth.User) error { return s.search(w, r, trashed) })
	}
	admin("PUT "+one, s.change)
	admin("POST "+one+"/trash", s.change)
	admin("POST "+one+"/restore", s.change)
	admin("DELETE "+one, s.change)
	s.contextRoutes(admin)
	admin("GET "+options, s.options)
	admin("POST "+options, s.mutate)
	admin("PUT "+options, s.mutate)
	admin("PUT "+options+"/move", s.mutate)
	admin("DELETE "+options+"/{optionId}", s.mutate)
	mux.HandleFunc("GET /rest/api/3/customFieldOption/{id}", s.Require(s.option))
}

var missing = httpapi.Fail(404, "The field or context was not found.")
var badName = httpapi.Invalid(map[string]string{"name": "Enter a name of 1 to 255 characters."})

func valid(text string) bool {
	return text != "" && utf8.RuneCountInString(text) <= 255 && !strings.ContainsRune(text, 0)
}

func (s service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := httpapi.Read[api.CustomFieldDefinitionJsonBean](w, r)
	if err != nil {
		return err
	}
	f := Field{Name: strings.TrimSpace(b.Name), Kind: Kind(b.Type)}
	if !valid(f.Name) {
		return badName
	}
	if f.Kind == "" {
		return httpapi.Invalid(map[string]string{"type": "Choose a supported field type."})
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(r.Context(), tx, u.AccountID, "api"); err != nil {
			return err
		}
		return Create(r.Context(), tx, &f, b.Description)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return httpapi.Fail(400, "There can be at most 200 fields.")
	}
	if err != nil {
		return err
	}
	httpapi.JSON(w, 201, f.Details())
	return nil
}

// Create inserts a validated field and appends it to the Default screen.
func Create(ctx context.Context, tx pgx.Tx, f *Field, description *string) error {
	if err := changeRevision(ctx, tx); err != nil {
		return err
	}
	// Serialize the count and insert, even for the first field.
	if _, err := tx.Exec(ctx, "LOCK TABLE custom_fields IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return err
	}
	err := tx.QueryRow(ctx, `INSERT INTO custom_fields(name, description, kind)
			SELECT $1, coalesce($2::text, ''), $3 WHERE (SELECT count(*) FROM custom_fields) < 200 RETURNING id`, f.Name, description, f.Kind).Scan(&f.ID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO field_contexts(id, field_id, all_projects) VALUES ($1, $1, true)", f.ID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE screens SET fields = fields || $1::jsonb WHERE id = 1", api.IssueScreenField{Key: f.Key(), Create: true, Edit: true, Page: true})
	return err
}

func (s service) change(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key := r.PathValue("fieldId")
	var b api.UpdateCustomFieldDetails
	if r.Method == "PUT" {
		update, err := httpapi.Read[struct {
			api.UpdateCustomFieldDetails
			Type *string `json:"type"`
		}](w, r)
		if err != nil {
			return err
		}
		b = update.UpdateCustomFieldDetails
		if update.Type != nil {
			return httpapi.Invalid(map[string]string{"type": "A field's type cannot change."})
		}
		if b.Name != nil {
			*b.Name = strings.TrimSpace(*b.Name)
			if !valid(*b.Name) {
				return badName
			}
		}
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		if r.Method != "PUT" {
			if err := changeRevision(ctx, tx); err != nil {
				return err
			}
		}
		var id int64
		var trashed bool
		err := tx.QueryRow(ctx, "SELECT id, trashed FROM custom_fields WHERE 'customfield_' || id = $1 FOR UPDATE", key).Scan(&id, &trashed)
		if errors.Is(err, pgx.ErrNoRows) {
			return missing
		}
		if err != nil {
			return err
		}
		switch r.Method {
		case "PUT":
			if trashed {
				return missing
			}
			_, err = tx.Exec(ctx, "UPDATE custom_fields SET name = coalesce($2, name), description = coalesce($3, description) WHERE id = $1", id, b.Name, b.Description)
			return err
		case "DELETE":
			if !trashed {
				return httpapi.Fail(400, "Move the field to the trash first.")
			}
			if err := notInMoves(ctx, tx, "field", key, nil); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `UPDATE screens SET fields = coalesce((SELECT jsonb_agg(item ORDER BY pos)
				FROM jsonb_array_elements(fields) WITH ORDINALITY AS f(item, pos) WHERE item->>'key' <> $1), '[]')`, key); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, "DELETE FROM custom_fields WHERE id = $1", id)
			return err
		default:
			trash := strings.HasSuffix(r.Pattern, "/trash")
			if trash == trashed {
				return httpapi.Fail(400, "The field is already in that state.")
			}
			_, err = tx.Exec(ctx, "UPDATE custom_fields SET trashed = $2 WHERE id = $1", id, trash)
			return err
		}
	})
	if err != nil {
		return err
	}
	switch r.Method {
	case "PUT":
		w.WriteHeader(204)
	case "DELETE":
		now := time.Now().UnixMilli()
		httpapi.JSON(w, 303, api.TaskProgressBeanObject{Id: key, Self: s.Origin(r) + r.URL.Path, Status: "COMPLETE", Submitted: now, LastUpdate: now, Finished: &now, Progress: 100})
	default:
		httpapi.JSON(w, 200, map[string]any{})
	}
	return nil
}

func page[T any](w http.ResponseWriter, r *http.Request, origin string, all []T) error {
	start, size, err := httpapi.Page(r.URL.Query(), 50, 100)
	if err != nil {
		return err
	}
	part := httpapi.Slice(all, start, size)
	total := int64(len(all))
	self, next, last := httpapi.PageLinks(r, origin, start, size, len(part), total)
	out := map[string]any{"values": part, "total": total, "startAt": start, "maxResults": size, "isLast": last, "self": self}
	if next != nil {
		out["nextPage"] = next
	}
	httpapi.JSON(w, 200, out)
	return nil
}

func (s service) usage(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var count, schemes int64
	err := s.DB.QueryRow(r.Context(), `SELECT (
		SELECT count(DISTINCT v.issue_id) FROM custom_values v
		JOIN issues i ON i.id = v.issue_id
		WHERE v.field_id = f.id AND `+access.VisibleIssue("i", "$1")+`
	), (SELECT count(DISTINCT scheme_id) FROM permission_grants WHERE field_id = f.id) + (SELECT count(DISTINCT scheme_id) FROM notification_lines WHERE field_id = f.id)
		FROM custom_fields f WHERE 'customfield_' || f.id = $2`, u.AccountID, r.PathValue("fieldId")).Scan(&count, &schemes)
	if errors.Is(err, pgx.ErrNoRows) {
		return missing
	}
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, map[string]int64{"count": count, "schemes": schemes})
	return nil
}

func (s service) search(w http.ResponseWriter, r *http.Request, trashed bool) error {
	q := r.URL.Query()
	all, err := list(r.Context(), s.DB, nil, trashed)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), "SELECT field_id, count(*) FROM field_contexts GROUP BY field_id")
	if err != nil {
		return err
	}
	contexts := map[int64]int64{}
	var id, count int64
	if _, err := pgx.ForEachRow(rows, []any{&id, &count}, func() error { contexts[id] = count; return nil }); err != nil {
		return err
	}
	out := []api.Field{}
	match := func(k, v string) bool {
		return !q.Has(k) || slices.Contains(strings.Split(strings.Join(q[k], ","), ","), v)
	}
	add := func(kind string, f api.Field) {
		if match("type", kind) && match("id", f.Id) && strings.Contains(strings.ToLower(f.Name), strings.ToLower(q.Get("query"))) {
			out = append(out, f)
		}
	}
	if !trashed {
		for _, f := range s.system(s.Origin(r)) {
			add("system", api.Field{Id: *f.Id, Key: f.Key, Name: *f.Name, Schema: *f.Schema})
		}
	}
	for _, f := range all {
		add("custom", api.Field{Id: f.Key(), Key: new(f.Key()), Name: f.Name, Description: &f.Description, Schema: f.Schema(), ContextsCount: new(contexts[f.ID])})
	}
	order := strings.TrimSpace(q.Get("orderBy"))
	if order != "" && order != "name" && order != "+name" && order != "-name" {
		return httpapi.Fail(400, "Order fields by name.")
	}
	slices.SortStableFunc(out, func(a, b api.Field) int {
		if order == "-name" {
			a, b = b, a
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return page(w, r, s.Origin(r), out)
}
