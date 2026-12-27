// Package workflows manages shared workflows and their project assignments.
package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

const defaultID = "00000000-0000-4000-8000-000000000001"
const projectPath = "/rest/gidora/1/project/{projectIdOrKey}/workflow"

type catalog struct {
	body       json.RawMessage
	ctx        context.Context
	tx         pgx.Tx
	user       auth.User
	overrides  map[string]map[string]string
	schemes    map[string]string
	projects   map[string]string
	statuses   map[string]metadata.Status
	priorities []metadata.Priority // read by loadNames, for actions that set a priority
	order      []string
	named      map[string][]string // IDs that conditions can name, by parameter. Set by loadNames.
	screens    []string
	flows      []api.JiraWorkflow
	problems   *[]api.WorkflowDraftProblem // while a draft is checked
}

func newCatalog(ctx context.Context, tx pgx.Tx, u auth.User) *catalog {
	return &catalog{ctx: ctx, tx: tx, user: u, projects: map[string]string{}, statuses: map[string]metadata.Status{}}
}

// Routes registers status, workflow and project assignment operations.
func Routes(mux *http.ServeMux, a *auth.Service) {
	operationRoutes(mux, a)
	draftRoutes(mux, a)
	schemeRoutes(mux, a)
	for _, pattern := range []string{
		"GET " + projectPath, "PUT " + projectPath,
		"GET /rest/gidora/1/workflow-projects", "PUT /rest/gidora/1/statuses", "PUT /rest/gidora/1/workflow/{id}/name",
		"GET /rest/api/3/statuses", "DELETE /rest/api/3/statuses", "PUT /rest/api/3/statuses", "POST /rest/api/3/statuses", "GET /rest/api/3/statuses/search",
		"POST /rest/api/3/workflows", "GET /rest/api/3/workflows/search", "POST /rest/api/3/workflows/create", "POST /rest/api/3/workflows/update", "DELETE /rest/api/3/workflow/{entityId}",
	} {
		mux.HandleFunc(pattern, a.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			write := !strings.HasPrefix(pattern, "GET ") && pattern != "POST /rest/api/3/workflows"
			var out any
			opts := pgx.TxOptions{}
			if !write {
				opts.IsoLevel = pgx.RepeatableRead
			}
			err := pgx.BeginTxFunc(r.Context(), a.DB, opts, func(tx pgx.Tx) error {
				if write {
					if err := audit.Record(r.Context(), tx, u.AccountID, "api"); err != nil {
						return err
					}
				}
				c := newCatalog(r.Context(), tx, u)
				key := r.PathValue("projectIdOrKey")
				var project string
				if key != "" {
					var id, name, scheme string
					var overrides map[string]string
					err := tx.QueryRow(c.ctx, `SELECT p.id::text,w.id::text,w.name,p.workflow_scheme_id::text,
 coalesce((SELECT jsonb_object_agg(type_id,workflow_id) FROM workflow_overrides WHERE scheme_id=p.workflow_scheme_id AND type_id IN (SELECT visible_issue_types($2))),'{}')
 FROM projects p JOIN workflows w ON w.id=p.workflow_id
 WHERE (p.id::text=$1 OR p.id=project_with_key($1)) AND p.id IN (SELECT visible_projects($2))`, strings.ToUpper(key), u.AccountID).Scan(&project, &id, &name, &scheme, &overrides)
					if err != nil {
						return err
					}
					if !write {
						out = map[string]any{"workflowId": id, "workflowName": name, "schemeId": scheme, "issueTypeMappings": overrides}
						return nil
					}
				}
				if !access.Administer.Allows(u.Administrator, nil) && (write || key == "" && !strings.Contains(pattern, "/statuses")) {
					return httpapi.Fail(403, "Only server administrators can do this.")
				}
				if strings.HasSuffix(pattern, "/workflow-projects") {
					// One answer for all, because a server can have hundreds of projects.
					rows, err := tx.Query(c.ctx, `SELECT key, name, workflow_id::text AS "workflowId",workflow_scheme_id::text AS "schemeId",
 coalesce((SELECT jsonb_object_agg(type_id,workflow_id) FROM workflow_overrides WHERE scheme_id=workflow_scheme_id),'{}') AS "issueTypeMappings" FROM projects
 WHERE id IN (SELECT visible_projects($1)) ORDER BY lower(name), id`, u.AccountID)
					if err != nil {
						return err
					}
					out, err = pgx.CollectRows(rows, pgx.RowToMap)
					return err
				}
				if r.Method == "PUT" || r.Method == "POST" {
					var err error
					if c.body, err = readBody(w, r); err != nil {
						return err
					}
				}
				if err := c.load(write); err != nil {
					return err
				}
				var err error
				switch {
				case project != "":
					out, err = c.assign(project)
				case strings.HasSuffix(pattern, "/name"):
					out, err = c.rename(r.PathValue("id"))
					if err == nil {
						err = c.snapshot(r.PathValue("id"))
					}
				case strings.Contains(pattern, "/statuses"):
					out, err = c.status(r)
				default:
					out, err = c.workflow(r)
				}
				return err
			})
			return answer(w, out, err)
		}))
	}
}

// readBody returns the body without what isn't supported but empty.
func readBody(w http.ResponseWriter, r *http.Request) (json.RawMessage, error) {
	raw, err := httpapi.Read[map[string]any](w, r)
	if err != nil {
		return nil, err
	}
	if err = clean(raw, false); err != nil {
		return nil, err
	}
	return json.Marshal(raw)
}

func answer(w http.ResponseWriter, out any, err error) error {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return httpapi.Fail(404, "The requested item was not found.")
	case errors.As(err, &pg) && pg.Code == "23505":
		return bad("Choose a unique name.")
	case errors.As(err, &pg) && pg.Code == "23503":
		return httpapi.Fail(409, "This item is still in use.")
	case err != nil:
		return err
	case out == nil:
		w.WriteHeader(204)
	default:
		httpapi.JSON(w, 200, out)
	}
	return nil
}

func decode[T any](data json.RawMessage) (T, error) {
	var in T
	if json.Unmarshal(data, &in) != nil {
		return in, bad("Invalid request body.")
	}
	return in, nil
}

func bad(s string) error { return httpapi.Fail(400, s) }
func ptr[T any](v T) *T  { return &v }
func value[T any](v *T) (z T) {
	if v != nil {
		return *v
	}
	return z
}
func scope() *api.WorkflowScope {
	return &api.WorkflowScope{Type: ptr(api.WorkflowScopeType("GLOBAL"))}
}

// LockChanges serializes status and workflow writes before locking projects.
func LockChanges(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(712403)")
	return err
}

// lock keeps concurrent administrative batches in the same order, and makes sure
// that the person is still an administrator.
func (c *catalog) lock() error {
	if err := LockChanges(c.ctx, c.tx); err != nil {
		return err
	}
	var admin bool
	if err := c.tx.QueryRow(c.ctx, "SELECT active AND administrator FROM users WHERE account_id=$1 FOR SHARE", c.user.AccountID).Scan(&admin); err != nil {
		return err
	}
	if !admin {
		return httpapi.Fail(403, "Only server administrators can do this.")
	}
	return nil
}

func (c *catalog) load(write bool) error {
	if write {
		if err := c.lock(); err != nil {
			return err
		}
		if _, err := c.tx.Exec(c.ctx, "SELECT FROM projects WHERE id IN (SELECT visible_projects($1)) ORDER BY id FOR UPDATE", c.user.AccountID); err != nil {
			return err
		}
		if _, err := c.tx.Exec(c.ctx, "SELECT FROM workflows ORDER BY id FOR UPDATE"); err != nil {
			return err
		}
	}
	c.overrides = map[string]map[string]string{}
	c.schemes = map[string]string{}
	rows, err := c.tx.Query(c.ctx, `SELECT id::text,workflow_id::text,workflow_scheme_id::text,
 coalesce((SELECT jsonb_object_agg(type_id,workflow_id) FROM workflow_overrides WHERE scheme_id=workflow_scheme_id),'{}')
 FROM projects WHERE id IN (SELECT visible_projects($1))`, c.user.AccountID)
	if err != nil {
		return err
	}
	var project, flow, scheme string
	var mappings map[string]string
	_, err = pgx.ForEachRow(rows, []any{&project, &flow, &scheme, &mappings}, func() error {
		c.overrides[project] = mappings
		c.schemes[project] = scheme
		c.projects[project] = flow
		return nil
	})
	if err != nil {
		return err
	}
	all, err := metadata.ReadStatuses(c.ctx, c.tx)
	if err != nil {
		return err
	}
	for _, s := range all {
		id := strconv.Itoa(s.ID)
		c.statuses[id] = s
		c.order = append(c.order, id)
	}
	rows, err = c.tx.Query(c.ctx, `SELECT id::text,name,description,version,transitions,
 ARRAY(SELECT status_id::text FROM workflow_statuses WHERE workflow_id=w.id ORDER BY position,status_id)
 FROM workflows w ORDER BY lower(name)`)
	if err != nil {
		return err
	}
	c.flows, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (f api.JiraWorkflow, err error) {
		var ids []string
		var version int64
		err = row.Scan(&f.Id, &f.Name, &f.Description, &version, &f.Transitions, &ids)
		f.Version = &api.DocumentVersion{Id: f.Id, VersionNumber: &version}
		f.Scope = scope()
		f.IsEditable = &c.user.Administrator
		f.Statuses = refs(ids)
		return f, err
	})
	return err
}

func refs(ids []string) *[]api.WorkflowReferenceStatus {
	out := []api.WorkflowReferenceStatus{}
	for _, id := range ids {
		out = append(out, api.WorkflowReferenceStatus{StatusReference: &id, Properties: &map[string]string{}})
	}
	return &out
}

func (c *catalog) find(id string) *api.JiraWorkflow {
	for i, f := range c.flows {
		if *f.Id == id {
			return &c.flows[i]
		}
	}
	return nil
}

func (c *catalog) details(flows []api.JiraWorkflow) []api.JiraWorkflowStatus {
	seen := map[string]bool{}
	out := []api.JiraWorkflowStatus{}
	for _, f := range flows {
		for _, ref := range *f.Statuses {
			id := *ref.StatusReference
			if seen[id] {
				continue
			}
			seen[id] = true
			s := c.statuses[id]
			out = append(out, api.JiraWorkflowStatus{Id: &id, StatusReference: &id, Name: &s.Name, Description: &s.Description, Scope: scope(), StatusCategory: ptr(api.JiraWorkflowStatusStatusCategory(categories[s.Category]))})
		}
	}
	return out
}

func (c *catalog) assign(p string) (any, error) {
	old := c.projects[p]
	if old == "" {
		return nil, pgx.ErrNoRows
	}
	if err := c.refuseArchived(p); err != nil {
		return nil, err
	}
	in, err := decode[struct {
		WorkflowID string                            `json:"workflowId"`
		Seen       *string                           `json:"seenWorkflowId"`
		SeenScheme string                            `json:"seenSchemeId"`
		Targets    []api.MappingsByIssueTypeOverride `json:"mappingsByIssueTypeOverride"`
		Mappings   []api.StatusMigration             `json:"statusMappings"`
	}](c.body)
	if err != nil {
		return nil, err
	}
	if (len(c.overrides[p]) > 0 || in.SeenScheme != "") && in.SeenScheme != c.schemes[p] || in.Seen != nil && *in.Seen != old {
		return nil, httpapi.Fail(409, "Someone else changed the project's workflow meanwhile.")
	}
	f := c.find(in.WorkflowID)
	if f == nil {
		return nil, pgx.ErrNoRows
	}
	if in.SeenScheme != "" {
		_, err = c.migrate([]string{p}, scheme{Flow: in.WorkflowID}, in.Targets, nil, false)
	} else {
		err = c.remap(p, c.find(old), f, in.Mappings, nil)
	}
	if err != nil {
		return nil, err
	}
	_, err = c.tx.Exec(c.ctx, "UPDATE projects SET workflow_scheme_id=simple_scheme($1) WHERE id::text=$2 AND id IN (SELECT visible_projects($3))", in.WorkflowID, p, c.user.AccountID)
	return nil, err
}

func (c *catalog) rename(id string) (any, error) {
	f := c.find(id)
	if f == nil {
		return nil, pgx.ErrNoRows
	}
	in, err := decode[api.WorkflowName](c.body)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return nil, httpapi.Invalid(map[string]string{"name": "Use 1 to 255 characters."})
	}
	if in.Version == 0 {
		return nil, httpapi.Invalid(map[string]string{"version": "Send the version that you read."})
	}
	if in.Version != *f.Version.VersionNumber {
		return nil, httpapi.Fail(409, "Someone else changed the workflow meanwhile.")
	}
	out := api.WorkflowName{}
	err = c.tx.QueryRow(c.ctx, "UPDATE workflows SET name=$1,version=version+1 WHERE id=$2 RETURNING name,version", name, id).Scan(&out.Name, &out.Version)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return nil, httpapi.Invalid(map[string]string{"name": "Another workflow uses this name."})
	}
	if err != nil {
		return nil, err
	}
	// A name means nothing to an unfinished Jira import or a draft, so they can go on.
	if _, err = c.tx.Exec(c.ctx, "UPDATE workflow_drafts SET base_version=$1 WHERE workflow_id=$2 AND base_version=$3", out.Version, id, in.Version); err != nil {
		return nil, err
	}
	_, err = c.tx.Exec(c.ctx, "UPDATE jira_imports SET workflow_version=$1 WHERE workflow_id=$2 AND workflow_version=$3 AND state='running'", out.Version, id, in.Version)
	return out, err
}

func (c *catalog) workflow(r *http.Request) (any, error) {
	q := r.URL.Query()
	if r.Method == "DELETE" {
		id := r.PathValue("entityId")
		if c.find(id) == nil {
			return nil, pgx.ErrNoRows
		}
		if id == defaultID {
			return nil, httpapi.Fail(409, "Keep the default workflow.")
		}
		if !slices.Contains(slices.Collect(maps.Values(c.projects)), id) {
			if err := access.InTrash(c.ctx, c.tx, "p.workflow_scheme_id IN (SELECT scheme_id FROM scheme_workflows WHERE workflow_id::text=$1)", id); err != nil {
				return nil, err
			}
		}
		if _, err := c.tx.Exec(c.ctx, `DELETE FROM workflow_schemes WHERE automatic AND workflow_id=$1 AND NOT EXISTS (SELECT FROM projects WHERE workflow_scheme_id=workflow_schemes.id AND id IN (SELECT visible_projects($2)))`, id, c.user.AccountID); err != nil {
			return nil, err
		}
		var names []string
		if err := c.tx.QueryRow(c.ctx, `SELECT ARRAY(SELECT name FROM workflow_schemes WHERE id IN (SELECT scheme_id FROM scheme_workflows WHERE workflow_id=$1))`, id).Scan(&names); err != nil {
			return nil, err
		}
		if len(names) > 0 {
			return nil, httpapi.Fail(409, "Used by "+strings.Join(names, ", "))
		}
		_, err := c.tx.Exec(c.ctx, "DELETE FROM workflows WHERE id=$1", id)
		return nil, err
	}
	if strings.HasSuffix(r.URL.Path, "/create") || strings.HasSuffix(r.URL.Path, "/update") {
		return c.publishGraphs(strings.HasSuffix(r.URL.Path, "/create"))
	}
	var in api.WorkflowReadRequest
	if r.Method == "POST" {
		var err error
		in, err = decode[api.WorkflowReadRequest](c.body)
		if err != nil {
			return nil, err
		}
	}
	ids, names := value(in.WorkflowIds), value(in.WorkflowNames)
	pairs := value(in.ProjectAndIssueTypes)
	var types []metadata.Type
	if len(pairs) > 0 {
		var err error
		if types, err = metadata.ReadTypes(c.ctx, c.tx, c.user.AccountID); err != nil {
			return nil, err
		}
	}
	for _, pair := range pairs {
		id := c.effective(pair.ProjectId, pair.IssueTypeId)
		if id == "" {
			return nil, pgx.ErrNoRows
		}
		if _, ok := metadata.FindType(types, pair.IssueTypeId, ""); !ok {
			return nil, bad("Choose an issue type.")
		}
		ids = append(ids, id)
	}
	if q.Has("projectId") && c.projects[q.Get("projectId")] == "" {
		return nil, pgx.ErrNoRows
	}
	if _, err := httpapi.Bool(q, "isActive"); err != nil {
		return nil, err
	}
	if q.Has("scope") && q.Get("scope") != "GLOBAL" {
		return nil, bad("Only GLOBAL scope is supported.")
	}
	out := []api.JiraWorkflow{}
	for _, f := range c.flows {
		if len(ids)+len(names) > 0 && !slices.Contains(ids, *f.Id) && !slices.Contains(names, *f.Name) {
			continue
		}
		if !matches(*f.Name, q.Get("queryString")) || q.Has("projectId") && !c.uses(q.Get("projectId"), *f.Id) {
			continue
		}
		active := false
		for p := range c.projects {
			if c.uses(p, *f.Id) {
				active = true
				break
			}
		}
		if q.Has("isActive") && q.Get("isActive") != strconv.FormatBool(active) {
			continue
		}
		out = append(out, f)
	}
	if r.Method == "POST" {
		return api.WorkflowReadResponse{Workflows: &out, Statuses: ptr(c.details(out))}, nil
	}
	switch q.Get("orderBy") {
	case "-name", "name DESC":
		slices.Reverse(out)
	case "", "name", "+name", "name ASC":
	default:
		return nil, bad("Order by name.")
	}
	start, size, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return nil, err
	}
	total := int64(len(out))
	lo := min(total, start)
	out = out[lo:min(total, lo+int64(size))]
	return api.WorkflowSearchResponse{Values: &out, Statuses: ptr(c.details(out)), Total: &total, StartAt: &start, MaxResults: &size, IsLast: ptr(lo+int64(size) >= total)}, nil
}

func matches(name, q string) bool { return strings.Contains(strings.ToLower(name), strings.ToLower(q)) }

func (c *catalog) refuseArchived(project string) error {
	var archived bool
	err := c.tx.QueryRow(c.ctx, "SELECT archived_at IS NOT NULL FROM projects WHERE id::text=$1 AND id IN (SELECT visible_projects($2))", project, c.user.AccountID).Scan(&archived)
	if err == nil && archived {
		return httpapi.Archived
	}
	return err
}
