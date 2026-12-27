package fields

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

const maxContexts = 200

// fieldContext is one set of choices and a default value, and where they count.
type fieldContext struct {
	ID                int64
	Name, Description string
	General           bool    // for all projects without a context of their own
	Projects          []int64 // that the viewer sees, in order
	Hidden            int     // how many more there are, in the trash
	Types             []int   // in order, empty for all
	Default           string  // as in actions of workflows
}

func (c fieldContext) id() string { return strconv.FormatInt(c.ID, 10) }

func (s service) contextRoutes(admin func(string, func(http.ResponseWriter, *http.Request, auth.User) error)) {
	const all = "/rest/api/3/field/{fieldId}/context"
	const one = all + "/{contextId}"
	const own = "/rest/gidora/1/field/{fieldId}/context"
	admin("GET "+all, s.contexts)
	admin("POST "+all, s.addContext)
	admin("PUT "+one, s.renameContext)
	admin("DELETE "+one, s.deleteContext)
	admin("GET "+all+"/projectmapping", s.projectMapping)
	admin("GET "+all+"/issuetypemapping", s.typeMapping)
	admin("POST "+all+"/mapping", s.mapping)
	admin("PUT "+one+"/project", s.addProjects)
	admin("POST "+one+"/project/remove", s.removeProjects)
	admin("PUT "+one+"/issuetype", s.addTypes)
	admin("POST "+one+"/issuetype/remove", s.removeTypes)
	admin("GET "+all+"/defaultValues", s.defaults)
	admin("PUT "+all+"/defaultValues", s.setDefaults)
	admin("GET "+own, s.settings)
	admin("POST "+own, s.addSettings)
	admin("PUT "+own+"/{contextId}", s.changeSettings)
}

// readContexts returns the field that r names with its contexts, by ID.
func readContexts(ctx context.Context, db metadata.Querier, viewer, key string) (Field, []fieldContext, error) {
	rows, err := db.Query(ctx, "SELECT id, name, description, kind FROM custom_fields WHERE NOT trashed AND 'customfield_' || id = $1", key)
	if err != nil {
		return Field{}, nil, err
	}
	f, err := pgx.CollectOneRow(rows, pgx.RowToStructByPos[Field])
	if errors.Is(err, pgx.ErrNoRows) {
		err = missing
	}
	if err != nil {
		return f, nil, err
	}
	rows, err = db.Query(ctx, `WITH seen AS MATERIALIZED (SELECT visible_projects($1) AS id)
		SELECT c.id, coalesce(c.name, $3), coalesce(c.description, $4), c.all_projects,
			ARRAY(SELECT p.project_id FROM field_context_projects p WHERE p.context_id = c.id AND p.project_id IN (SELECT id FROM seen) ORDER BY 1),
			(SELECT count(*) FROM field_context_projects p WHERE p.context_id = c.id AND p.project_id NOT IN (SELECT id FROM seen))::int,
			c.type_ids, coalesce(c.default_value, '')
		FROM field_contexts c WHERE c.field_id = $2 ORDER BY c.id`, viewer, f.ID, f.Name, f.Description)
	if err != nil {
		return f, nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[fieldContext])
	return f, all, err
}

func (s service) read(r *http.Request, u auth.User) (Field, []fieldContext, error) {
	return readContexts(r.Context(), s.DB, u.AccountID, r.PathValue("fieldId"))
}

// edit reads the contexts under the locks that issue saves take too, lets change
// work on them, and saves the one that change returns.
func (s service) edit(r *http.Request, u auth.User, projects []string, change func(pgx.Tx, Field, []fieldContext, []int64) (*fieldContext, error)) error {
	ctx := r.Context()
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		named, err := lockProjects(ctx, tx, u.AccountID, projects)
		if err != nil {
			return err
		}
		if err := changeRevision(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT FROM custom_fields WHERE 'customfield_' || id = $1 FOR UPDATE", r.PathValue("fieldId")); err != nil {
			return err
		}
		f, all, err := readContexts(ctx, tx, u.AccountID, r.PathValue("fieldId"))
		if err != nil {
			return err
		}
		c, err := change(tx, f, all, named)
		if err != nil || c == nil {
			return err
		}
		return s.save(ctx, tx, u, f, all, c)
	})
}

// lockProjects returns the IDs in order.
func lockProjects(ctx context.Context, tx pgx.Tx, viewer string, ids []string) ([]int64, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, "SELECT id FROM projects WHERE id::text = ANY($1) AND id IN (SELECT visible_projects($2)) ORDER BY id FOR SHARE", ids, viewer)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	for n, id := range ids {
		if slices.Contains(ids[:n], id) {
			return nil, badProjects("Name each project once.")
		}
	}
	if len(found) < len(ids) {
		return nil, httpapi.Fail(404, "A project was not found.")
	}
	return found, nil
}

func badProjects(message string) error {
	return httpapi.Invalid(map[string]string{"projectIds": message})
}
func badTypes(message string) error {
	return httpapi.Invalid(map[string]string{"issueTypeIds": message})
}

var missingType = httpapi.Fail(404, "An issue type was not found.")

func typeIDs(ctx context.Context, db metadata.Querier, viewer string, ids []string) ([]int, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	all, err := metadata.ReadTypes(ctx, db, viewer)
	if err != nil {
		return nil, err
	}
	var out []int
	for _, id := range ids {
		found, ok := metadata.FindType(all, id, "")
		if !ok || id == "" {
			return nil, missingType
		}
		if slices.Contains(out, found.ID) {
			return nil, badTypes("Name each issue type once.")
		}
		out = append(out, found.ID)
	}
	slices.Sort(out)
	return out, nil
}

// find returns the context with this ID.
func find(all []fieldContext, id string) (*fieldContext, error) {
	for n := range all {
		if all[n].id() == id {
			return &all[n], nil
		}
	}
	return nil, missing
}

// save checks c against the other contexts and writes it. A new one has no ID.
func (s service) save(ctx context.Context, tx pgx.Tx, u auth.User, f Field, all []fieldContext, c *fieldContext) error {
	if c.General {
		// Do not silently replace the settings that a named list still shares.
		var other bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM field_contexts WHERE field_id=$1 AND detached AND id<>$2)", f.ID, c.ID).Scan(&other); err != nil {
			return err
		}
		if other {
			return sharedContext
		}
	}
	if len(c.Projects) > 0 {
		var conflict bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM field_scheme_projects WHERE project_id=ANY($1) AND project_id IN (SELECT visible_projects($2)))
			OR EXISTS(SELECT FROM field_scheme_items WHERE context_id=$3)`, c.Projects, u.AccountID, c.ID).Scan(&conflict); err != nil {
			return err
		}
		if conflict {
			return sharedContext
		}
	}
	c.Name = strings.TrimSpace(c.Name)
	if !valid(c.Name) {
		return badName
	}
	if c.ID == 0 && len(all) >= maxContexts {
		return httpapi.Fail(400, "A field can have at most 200 contexts.")
	}
	for _, other := range all {
		if other.ID == c.ID {
			continue
		}
		if strings.EqualFold(other.Name, c.Name) {
			return httpapi.Invalid(map[string]string{"name": "Choose another name."})
		}
		if other.General && c.General {
			return badProjects("Another context is for all projects already.")
		}
		if slices.ContainsFunc(c.Projects, func(id int64) bool { return slices.Contains(other.Projects, id) }) {
			return badProjects("A project can be in one context of a field.")
		}
	}
	if c.Types == nil {
		c.Types = []int{}
	}
	// Whoever deletes a type takes the lock on screens too.
	var known int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM issue_types WHERE id = ANY($1)", c.Types).Scan(&known); err != nil {
		return err
	}
	if known < len(c.Types) {
		return missingType
	}
	// A context keeps following the name of its field until it gets its own.
	args := []any{f.ID, c.Name, f.Name, c.Description, f.Description, c.General, c.Types, c.Default}
	if c.ID == 0 {
		err := tx.QueryRow(ctx, `INSERT INTO field_contexts(field_id, name, description, all_projects, type_ids, default_value)
			VALUES ($1, nullif($2, $3), nullif($4, $5), $6, $7, nullif($8, '')) RETURNING id`, args...).Scan(&c.ID)
		if err != nil {
			return err
		}
	} else if _, err := tx.Exec(ctx, `UPDATE field_contexts SET name = nullif($2, $3), description = nullif($4, $5), all_projects = $6,
			detached = detached AND NOT $6 AND NOT $10, type_ids = $7, default_value = nullif($8, '') WHERE field_id = $1 AND id = $9`, append(args, c.ID, len(c.Projects) > 0)...); err != nil {
		return err
	}
	// Projects in the trash stay, unless the context is for all.
	if _, err := tx.Exec(ctx, `DELETE FROM field_context_projects WHERE context_id = $1
		AND ($2 OR project_id <> ALL($3::bigint[]) AND project_id IN (SELECT visible_projects($4)))`, c.ID, c.General, append([]int64{}, c.Projects...), u.AccountID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO field_context_projects(field_id, project_id, context_id)
		SELECT $1, id, $2 FROM projects WHERE id = ANY($3) AND id IN (SELECT visible_projects($4)) ON CONFLICT DO NOTHING`, f.ID, c.ID, c.Projects, u.AccountID)
	return err
}

// chosen reads a filter by contextId. Unknown IDs find nothing.
func chosen(q url.Values, c fieldContext) bool {
	return !q.Has("contextId") || slices.Contains(q["contextId"], c.id())
}

func (s service) contexts(w http.ResponseWriter, r *http.Request, u auth.User) error {
	_, all, err := s.read(r, u)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	is := func(name string, value bool) bool { return !q.Has(name) || q.Get(name) == strconv.FormatBool(value) }
	out := []api.CustomFieldContext{}
	for _, c := range all {
		if chosen(q, c) && is("isGlobalContext", c.General) && is("isAnyIssueType", len(c.Types) == 0) {
			out = append(out, api.CustomFieldContext{Id: c.id(), Name: c.Name, Description: c.Description, IsGlobalContext: c.General, IsAnyIssueType: len(c.Types) == 0})
		}
	}
	return page(w, r, s.Origin(r), out)
}

func deref[T any](values *[]T) []T {
	if values == nil {
		return []T{}
	}
	return *values
}

func (s service) addContext(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := httpapi.Read[api.CreateCustomFieldContext](w, r)
	if err != nil {
		return err
	}
	c := fieldContext{Name: b.Name}
	if b.Description != nil {
		c.Description = *b.Description
	}
	if c.Types, err = typeIDs(r.Context(), s.DB, u.AccountID, deref(b.IssueTypeIds)); err != nil {
		return err
	}
	err = s.edit(r, u, deref(b.ProjectIds), func(_ pgx.Tx, _ Field, _ []fieldContext, projects []int64) (*fieldContext, error) {
		c.Projects, c.General = projects, len(projects) == 0
		return &c, nil
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 201, map[string]any{"id": c.id(), "name": c.Name, "description": c.Description, "projectIds": deref(b.ProjectIds), "issueTypeIds": deref(b.IssueTypeIds)})
	return nil
}

// changeOne edits the context that r names and answers with 204.
func (s service) changeOne(w http.ResponseWriter, r *http.Request, u auth.User, projects []string, change func(c *fieldContext, projects []int64) error) error {
	err := s.edit(r, u, projects, func(_ pgx.Tx, _ Field, all []fieldContext, named []int64) (*fieldContext, error) {
		c, err := find(all, r.PathValue("contextId"))
		if err != nil {
			return nil, err
		}
		next := *c // all keeps the old one
		return &next, change(&next, named)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s service) renameContext(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := httpapi.Read[api.CustomFieldContextUpdateDetails](w, r)
	if err != nil {
		return err
	}
	return s.changeOne(w, r, u, nil, func(c *fieldContext, _ []int64) error {
		if b.Name != nil {
			c.Name = *b.Name
		}
		if b.Description != nil {
			c.Description = *b.Description
		}
		return nil
	})
}

func (s service) deleteContext(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	err := s.edit(r, u, nil, func(tx pgx.Tx, f Field, all []fieldContext, _ []int64) (*fieldContext, error) {
		c, err := find(all, r.PathValue("contextId"))
		if err != nil {
			return nil, err
		}
		var shared bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM field_scheme_items WHERE context_id=$1)", c.ID).Scan(&shared); err != nil {
			return nil, err
		}
		if shared {
			return nil, sharedContext
		}
		if len(all) == 1 {
			return nil, httpapi.Fail(400, "This is the only context. Move the field to the trash instead.")
		}
		options, err := Options(ctx, tx, []int64{c.ID})
		if err != nil {
			return nil, err
		}
		ids := []string{}
		for _, o := range options[c.ID] {
			ids = append(ids, o.Id)
		}
		if err := notInMoves(ctx, tx, "choice", f.Key(), ids); err != nil {
			return nil, err
		}
		// Those that issues have stay, without a context.
		if _, err := tx.Exec(ctx, `DELETE FROM custom_options o WHERE o.context_id = $1
			AND NOT EXISTS (SELECT 1 FROM custom_values v WHERE v.field_id = o.field_id AND v.option_id = o.id)`, c.ID); err != nil {
			return nil, err
		}
		_, err = tx.Exec(ctx, "DELETE FROM field_contexts WHERE field_id = $1 AND id = $2", f.ID, c.ID)
		return nil, err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s service) addProjects(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := httpapi.Read[api.ProjectIds](w, r)
	if err != nil {
		return err
	}
	if len(deref(b.ProjectIds)) == 0 {
		return badProjects("Name at least one project.")
	}
	return s.changeOne(w, r, u, deref(b.ProjectIds), func(c *fieldContext, projects []int64) error {
		for _, id := range projects {
			if slices.Contains(c.Projects, id) {
				return badProjects("A project is in this context already.")
			}
		}
		c.General = false
		c.Projects = append(slices.Clone(c.Projects), projects...)
		return nil
	})
}

func (s service) removeProjects(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := httpapi.Read[api.ProjectIds](w, r)
	if err != nil {
		return err
	}
	if len(deref(b.ProjectIds)) == 0 {
		return badProjects("Name at least one project.")
	}
	return s.changeOne(w, r, u, deref(b.ProjectIds), func(c *fieldContext, projects []int64) error {
		for _, id := range projects {
			if !slices.Contains(c.Projects, id) {
				return badProjects("A project isn't in this context.")
			}
		}
		c.Projects = slices.DeleteFunc(slices.Clone(c.Projects), func(id int64) bool { return slices.Contains(projects, id) })
		c.General = len(c.Projects)+c.Hidden == 0
		return nil
	})
}

func (s service) addTypes(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := httpapi.Read[api.AddIssueTypesToContext](w, r)
	if err != nil {
		return err
	}
	ids := []string{}
	if b.IssueTypeIds != nil {
		for _, id := range *b.IssueTypeIds {
			if id == nil {
				return badTypes("Name each issue type by its ID.")
			}
			ids = append(ids, *id)
		}
	}
	types, err := typeIDs(r.Context(), s.DB, u.AccountID, ids)
	if err != nil {
		return err
	}
	every := b.IsAnyIssueType != nil && *b.IsAnyIssueType
	if every == (len(types) > 0) {
		return badTypes("Name issue types, or set isAnyIssueType.")
	}
	return s.changeOne(w, r, u, nil, func(c *fieldContext, _ []int64) error {
		if every {
			if len(c.Types) == 0 {
				return badTypes("This context is for all issue types already.")
			}
			c.Types = nil
			return nil
		}
		for _, id := range types {
			if slices.Contains(c.Types, id) {
				return badTypes("An issue type is in this context already.")
			}
		}
		c.Types = append(slices.Clone(c.Types), types...)
		slices.Sort(c.Types)
		return nil
	})
}

func (s service) removeTypes(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := httpapi.Read[api.IssueTypeIds](w, r)
	if err != nil {
		return err
	}
	types, err := typeIDs(r.Context(), s.DB, u.AccountID, deref(b.IssueTypeIds))
	if err != nil {
		return err
	}
	if len(types) == 0 {
		return badTypes("Name at least one issue type.")
	}
	return s.changeOne(w, r, u, nil, func(c *fieldContext, _ []int64) error {
		for _, id := range types {
			if !slices.Contains(c.Types, id) {
				return badTypes("An issue type isn't in this context.")
			}
		}
		c.Types = slices.DeleteFunc(slices.Clone(c.Types), func(id int) bool { return slices.Contains(types, id) })
		return nil
	})
}

func (s service) projectMapping(w http.ResponseWriter, r *http.Request, u auth.User) error {
	_, all, err := s.read(r, u)
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for _, c := range all {
		if !chosen(r.URL.Query(), c) {
			continue
		}
		if c.General {
			out = append(out, map[string]any{"contextId": c.id(), "isGlobalContext": true})
		}
		for _, id := range c.Projects {
			out = append(out, map[string]any{"contextId": c.id(), "projectId": strconv.FormatInt(id, 10)})
		}
	}
	return page(w, r, s.Origin(r), out)
}

func (s service) typeMapping(w http.ResponseWriter, r *http.Request, u auth.User) error {
	_, all, err := s.read(r, u)
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for _, c := range all {
		if !chosen(r.URL.Query(), c) {
			continue
		}
		if len(c.Types) == 0 {
			out = append(out, map[string]any{"contextId": c.id(), "isAnyIssueType": true})
		}
		for _, id := range c.Types {
			out = append(out, map[string]any{"contextId": c.id(), "issueTypeId": strconv.Itoa(id)})
		}
	}
	return page(w, r, s.Origin(r), out)
}

func (s service) mapping(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := httpapi.Read[struct {
		Mappings []struct{ ProjectID, IssueTypeID string }
	}](w, r)
	if err != nil {
		return err
	}
	f, _, err := s.read(r, u)
	if err != nil {
		return err
	}
	var projects, kinds []string
	for n, m := range b.Mappings {
		if slices.Contains(b.Mappings[:n], m) {
			return httpapi.Invalid(map[string]string{"mappings": "Name each project and issue type once."})
		}
		if !slices.Contains(kinds, m.IssueTypeID) {
			kinds = append(kinds, m.IssueTypeID)
		}
		if !slices.Contains(projects, m.ProjectID) {
			projects = append(projects, m.ProjectID)
		}
	}
	if _, err := typeIDs(r.Context(), s.DB, u.AccountID, kinds); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), "SELECT id FROM projects WHERE id::text = ANY($1) AND id IN (SELECT visible_projects($2))", projects, u.AccountID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	if len(ids) < len(projects) {
		return httpapi.Fail(404, "A project was not found.")
	}
	uses, err := ReadUses(r.Context(), s.DB, u.AccountID, ids, []int64{f.ID})
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for _, m := range b.Mappings {
		// Both were found by their text above.
		project, _ := strconv.ParseInt(m.ProjectID, 10, 64)
		kind, _ := strconv.Atoi(m.IssueTypeID)
		row := map[string]any{"projectId": m.ProjectID, "issueTypeId": m.IssueTypeID, "contextId": nil}
		if use, ok := uses.Of(project, kind)[f.ID]; ok {
			row["contextId"] = strconv.FormatInt(use.Context, 10)
		}
		out = append(out, row)
	}
	return page(w, r, s.Origin(r), out)
}

// The published name of each kind of default value, and where it has the value.
var defaultKinds = map[string]struct{ kind, value string }{
	"textfield": {"textfield", "text"}, "textarea": {"textarea", "text"}, "float": {"float", "number"},
	"datepicker": {"datepicker", "date"}, "datetime": {"datetimepicker", "dateTime"},
	"select": {"option.single", "optionId"}, "multiselect": {"option.multiple", "optionIds"},
}

var noDefaults = httpapi.Fail(400, "Fields of this type have no default value.")

func badDefault(message string) error {
	return httpapi.Invalid(map[string]string{"defaultValue": message})
}

func (s service) defaults(w http.ResponseWriter, r *http.Request, u auth.User) error {
	f, all, err := s.read(r, u)
	if err != nil {
		return err
	}
	names, ok := defaultKinds[f.Kind]
	if !ok {
		return noDefaults
	}
	out := []map[string]any{}
	for _, c := range all {
		if !chosen(r.URL.Query(), c) {
			continue
		}
		var value any
		if c.Default != "" {
			var v any = c.Default
			switch f.Kind {
			case "float":
				v = json.Number(c.Default)
			case "multiselect":
				v = strings.Split(c.Default, ",")
			}
			value = map[string]any{"type": names.kind, names.value: v}
		}
		out = append(out, map[string]any{"contextId": c.ID, "defaultValues": []any{map[string]any{"isAnyIssueType": true, "value": value}}})
	}
	return page(w, r, s.Origin(r), out)
}

// defaultText turns a published default value into our text. Null is no value.
func defaultText(f Field, raw json.RawMessage) (string, error) {
	names := defaultKinds[f.Kind]
	bad := badDefault("Send the type " + names.kind + " with " + names.value + ".")
	if string(raw) == "null" {
		return "", nil
	}
	var parts map[string]json.RawMessage
	var kind, text string
	if json.Unmarshal(raw, &parts) != nil || json.Unmarshal(parts["type"], &kind) != nil || kind != names.kind {
		return "", bad
	}
	for name, part := range parts {
		if name != "type" && name != names.value && !(name == "useCurrent" && string(part) == "false") {
			return "", badDefault(name + " isn't supported.")
		}
	}
	value := parts[names.value]
	switch f.Kind {
	case "float":
		var n json.Number
		if json.Unmarshal(value, &n) != nil || len(value) == 0 || value[0] == '"' {
			return "", bad
		}
		return n.String(), nil
	case "multiselect":
		var ids []string
		if json.Unmarshal(value, &ids) != nil {
			return "", bad
		}
		return strings.Join(ids, ","), nil
	}
	if json.Unmarshal(value, &text) != nil {
		return "", bad
	}
	return text, nil
}

// setDefault checks the text and puts it into c.
func (s service) setDefault(ctx context.Context, tx pgx.Tx, f Field, c *fieldContext, text string) error {
	if strings.TrimSpace(text) == "" {
		c.Default = ""
		return nil
	}
	if text == c.Default {
		return nil // a choice in it may have been disabled since
	}
	if _, ok := defaultKinds[f.Kind]; !ok {
		return noDefaults
	}
	var options []Option
	if f.Choices() {
		all, err := Options(ctx, tx, []int64{c.ID})
		if err != nil {
			return err
		}
		options = all[c.ID]
		for _, id := range strings.Split(text, ",") {
			if !slices.ContainsFunc(options, func(o Option) bool { return o.Id == id }) {
				return noOption
			}
		}
	}
	if message := s.checkDefault(f, text, options); message != "" {
		return badDefault(message)
	}
	c.Default = text
	return nil
}

func (s service) setDefaults(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := httpapi.Read[struct {
		Contexts []struct {
			ContextID     int64 `json:"contextId"`
			Mode          *string
			DefaultValues *[]struct {
				IsAnyIssueType *bool
				IssueTypeID    *string `json:"issueTypeId"`
				Operation      *string
				Value          json.RawMessage
			}
		}
	}](w, r)
	if err != nil {
		return err
	}
	if len(b.Contexts) == 0 {
		return httpapi.Invalid(map[string]string{"contexts": "Name at least one context."})
	}
	err = s.edit(r, u, nil, func(tx pgx.Tx, f Field, all []fieldContext, _ []int64) (*fieldContext, error) {
		if _, ok := defaultKinds[f.Kind]; !ok {
			return nil, noDefaults
		}
		seen := map[int64]bool{}
		for _, in := range b.Contexts {
			c, err := find(all, strconv.FormatInt(in.ContextID, 10))
			if err != nil {
				return nil, err
			}
			replace := in.Mode != nil && *in.Mode == "replace"
			if seen[c.ID] || in.DefaultValues == nil || in.Mode != nil && !replace && *in.Mode != "merge" {
				return nil, httpapi.Invalid(map[string]string{"contexts": "Name each context once, with defaultValues and a mode of merge or replace."})
			}
			seen[c.ID] = true
			text := c.Default
			if replace {
				text = ""
			}
			for n, v := range *in.DefaultValues {
				if n > 0 || v.IssueTypeID != nil || v.IsAnyIssueType == nil || !*v.IsAnyIssueType || v.Operation != nil && *v.Operation != "set" || v.Value == nil {
					return nil, badDefault("Set one value for all issue types of the context, with isAnyIssueType.")
				}
				if text, err = defaultText(f, v.Value); err != nil {
					return nil, err
				}
			}
			if err := s.setDefault(r.Context(), tx, f, c, text); err != nil {
				return nil, err
			}
			if err := s.save(r.Context(), tx, u, f, all, c); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

// The operations below are our own. They change everything about a context at once.

func (s service) settings(w http.ResponseWriter, r *http.Request, u auth.User) error {
	_, all, err := s.read(r, u)
	if err != nil {
		return err
	}
	out := []api.FieldSettings{}
	for _, c := range all {
		row := api.FieldSettings{Id: new(c.id()), Name: c.Name, IssueTypeIds: []string{}, DefaultValue: c.Default}
		if !c.General {
			row.ProjectIds = &[]string{}
			for _, id := range c.Projects {
				*row.ProjectIds = append(*row.ProjectIds, strconv.FormatInt(id, 10))
			}
		}
		for _, id := range c.Types {
			row.IssueTypeIds = append(row.IssueTypeIds, strconv.Itoa(id))
		}
		out = append(out, row)
	}
	httpapi.JSON(w, 200, out)
	return nil
}

func (s service) apply(ctx context.Context, tx pgx.Tx, u auth.User, f Field, c *fieldContext, b api.FieldSettings, projects []int64) (err error) {
	if b.ProjectIds != nil && len(projects)+c.Hidden == 0 {
		return badProjects("Name at least one project.")
	}
	c.Name, c.Projects, c.General = b.Name, projects, b.ProjectIds == nil
	if c.Types, err = typeIDs(ctx, tx, u.AccountID, b.IssueTypeIds); err != nil {
		return err
	}
	return s.setDefault(ctx, tx, f, c, b.DefaultValue)
}

func (s service) addSettings(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := httpapi.Read[api.FieldSettings](w, r)
	if err != nil {
		return err
	}
	var c fieldContext
	err = s.edit(r, u, deref(b.ProjectIds), func(tx pgx.Tx, f Field, _ []fieldContext, projects []int64) (*fieldContext, error) {
		return &c, s.apply(r.Context(), tx, u, f, &c, b, projects)
	})
	if err != nil {
		return err
	}
	b.Id, b.Name, b.DefaultValue = new(c.id()), c.Name, c.Default
	httpapi.JSON(w, 201, b)
	return nil
}

func (s service) changeSettings(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := httpapi.Read[api.FieldSettings](w, r)
	if err != nil {
		return err
	}
	err = s.edit(r, u, deref(b.ProjectIds), func(tx pgx.Tx, f Field, all []fieldContext, projects []int64) (*fieldContext, error) {
		c, err := find(all, r.PathValue("contextId"))
		if err != nil {
			return nil, err
		}
		next := *c
		return &next, s.apply(r.Context(), tx, u, f, &next, b, projects)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}
