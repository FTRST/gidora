package workflows

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

const base = "/rest/api/3/workflowscheme"

type scheme struct {
	ID, Name, Description, Flow string
	Version                     int64
	Types                       map[string]string
}

func (c *catalog) effective(p, k string) string {
	if id := c.overrides[p][k]; id != "" {
		return id
	}
	return c.projects[p]
}

func (c *catalog) uses(p, id string) bool {
	for _, flow := range c.overrides[p] {
		if flow == id {
			return true
		}
	}
	return c.projects[p] == id
}

func (s scheme) flow(k string) string {
	if id := s.Types[k]; id != "" {
		return id
	}
	return s.Flow
}

func schemeRoutes(mux *http.ServeMux, a *auth.Service) {
	for _, route := range []string{
		"GET", "POST", "GET /project", "PUT /project", "POST /project/switch", "POST /read", "POST /update", "POST /update/mappings", "GET /{id}/projectUsages",
		"GET /{id}", "PUT /{id}", "DELETE /{id}", "GET /{id}/default", "PUT /{id}/default", "DELETE /{id}/default",
		"GET /{id}/issuetype/{issueType}", "PUT /{id}/issuetype/{issueType}", "DELETE /{id}/issuetype/{issueType}",
		"GET /{id}/workflow", "PUT /{id}/workflow", "DELETE /{id}/workflow",
	} {
		method, path, _ := strings.Cut(route, " ")
		mux.HandleFunc(method+" "+base+path, a.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			write := method != "GET" && path != "/read" && path != "/update/mappings"
			var out any
			opts := pgx.TxOptions{}
			if !write {
				opts.IsoLevel = pgx.RepeatableRead
			}
			err := pgx.BeginTxFunc(r.Context(), a.DB, opts, func(tx pgx.Tx) error {
				c := newCatalog(r.Context(), tx, u)
				if write {
					if err := audit.Record(c.ctx, tx, u.AccountID, "api"); err != nil {
						return err
					}
				}
				if method == "POST" || method == "PUT" {
					var err error
					c.body, err = readBody(w, r)
					if err != nil {
						return err
					}
				}
				if !u.Administrator {
					if strings.HasPrefix(path, "/project") {
						p := r.URL.Query().Get("projectId")
						if write {
							in, err := decode[api.WorkflowSchemeProjectAssociation](c.body)
							if err != nil {
								return err
							}
							p = in.ProjectId
						}
						if err := tx.QueryRow(c.ctx, "SELECT 1 FROM projects WHERE id::text=$1 AND id IN (SELECT visible_projects($2))", p, u.AccountID).Scan(new(int)); err != nil {
							return err
						}
					}
					return httpapi.Fail(403, "Only server administrators can do this.")
				}
				if err := c.load(write); err != nil {
					return err
				}
				rows, err := tx.Query(c.ctx, `SELECT id::text,name,description,workflow_id::text,version,
 coalesce((SELECT jsonb_object_agg(type_id,workflow_id) FROM workflow_overrides WHERE scheme_id=s.id),'{}')
 FROM workflow_schemes s ORDER BY lower(name)`)
				if err != nil {
					return err
				}
				all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[scheme])
				if err != nil {
					return err
				}
				out, err = c.schemeRequest(r, path, all)
				return err
			})
			if err == nil && path == "" && method == "POST" {
				httpapi.JSON(w, 201, out)
				return nil
			}
			if err == nil && (path == "/update" || path == "/{id}/workflow" && method == "DELETE") {
				w.WriteHeader(200)
				return nil
			}
			return answer(w, out, err)
		}))
	}
}

func (c *catalog) legacy(s scheme) api.WorkflowScheme {
	id, _ := strconv.ParseInt(s.ID, 10, 64)
	types := map[string]string{}
	for k, f := range s.Types {
		types[k] = *c.find(f).Name
	}
	return api.WorkflowScheme{Id: &id, Name: &s.Name, Description: &s.Description, DefaultWorkflow: c.find(s.Flow).Name, IssueTypeMappings: &types, Draft: ptr(false)}
}

func (c *catalog) modern(s scheme) api.WorkflowSchemeReadResponse {
	meta := func(id string) api.WorkflowMetadataRestModel {
		f := c.find(id)
		return api.WorkflowMetadataRestModel{Id: id, Name: *f.Name, Description: value(f.Description), Version: *f.Version}
	}
	out := api.WorkflowSchemeReadResponse{Id: s.ID, Name: s.Name, Description: &s.Description, Scope: *scope(), Version: api.DocumentVersion{Id: &s.ID, VersionNumber: &s.Version}, DefaultWorkflow: ptr(meta(s.Flow)), WorkflowsForIssueTypes: []api.WorkflowMetadataAndIssueTypeRestModel{}}
	for _, f := range c.flows {
		kinds := s.kinds(*f.Id)
		if len(kinds) > 0 {
			out.WorkflowsForIssueTypes = append(out.WorkflowsForIssueTypes, api.WorkflowMetadataAndIssueTypeRestModel{Workflow: meta(*f.Id), IssueTypeIds: kinds})
		}
	}
	return out
}

func (s scheme) kinds(flow string) []string {
	kinds := []string{}
	for k, id := range s.Types {
		if id == flow {
			kinds = append(kinds, k)
		}
	}
	slices.Sort(kinds)
	return kinds
}

func (c *catalog) schemeRequest(r *http.Request, path string, all []scheme) (any, error) {
	q := r.URL.Query()
	id := r.PathValue("id")
	get := r.Method == "GET"
	var update api.WorkflowSchemeUpdateRequest
	var project string
	var targets []api.MappingsByIssueTypeOverride
	switch path {
	case "":
		if get {
			start, size, err := httpapi.Page(q, 50, 100)
			if err != nil {
				return nil, err
			}
			total := int64(len(all))
			lo := min(start, total)
			hi := min(lo+int64(size), total)
			out := []api.WorkflowScheme{}
			for _, s := range all[lo:hi] {
				out = append(out, c.legacy(s))
			}
			return api.PageBeanWorkflowScheme{Values: &out, Total: &total, StartAt: &start, MaxResults: &size, IsLast: ptr(hi == total)}, nil
		}
		return c.editLegacy(r, path, scheme{Flow: defaultID, Types: map[string]string{}})
	case "/read":
		in, err := decode[api.WorkflowSchemeReadRequest](c.body)
		if err != nil {
			return nil, err
		}
		ids := map[string]bool{}
		for _, p := range value(in.ProjectIds) {
			if c.schemes[value(p)] == "" {
				return nil, pgx.ErrNoRows
			}
			ids[c.schemes[value(p)]] = true
		}
		for _, i := range value(in.WorkflowSchemeIds) {
			ids[value(i)] = true
		}
		out := []api.WorkflowSchemeReadResponse{}
		for _, s := range all {
			if len(ids) == 0 || ids[s.ID] {
				out = append(out, c.modern(s))
			}
		}
		if len(ids) > len(out) {
			return nil, pgx.ErrNoRows
		}
		return out, nil
	case "/project":
		if get {
			groups := map[string][]string{}
			for _, p := range q["projectId"] {
				i := c.schemes[p]
				if i == "" {
					return nil, pgx.ErrNoRows
				}
				groups[i] = append(groups[i], p)
			}
			out := []api.WorkflowSchemeAssociations{}
			for _, s := range all {
				if ps := groups[s.ID]; len(ps) > 0 {
					out = append(out, api.WorkflowSchemeAssociations{ProjectIds: ps, WorkflowScheme: c.legacy(s)})
				}
			}
			return map[string]any{"values": out}, nil
		}
		in, err := decode[api.WorkflowSchemeProjectAssociation](c.body)
		if err != nil {
			return nil, err
		}
		project, id = in.ProjectId, value(in.WorkflowSchemeId)
		if id == "" {
			id = "1"
		}
	case "/project/switch":
		in, err := decode[api.WorkflowSchemeProjectSwitchBean](c.body)
		if err != nil {
			return nil, err
		}
		project, id, targets = value(in.ProjectId), value(in.TargetSchemeId), value(in.MappingsByIssueTypeOverride)
	case "/update", "/update/mappings":
		var err error
		update, err = decode[api.WorkflowSchemeUpdateRequest](c.body)
		if err != nil {
			return nil, err
		}
		id = update.Id
	}
	n := slices.IndexFunc(all, func(s scheme) bool { return s.ID == id })
	if n < 0 {
		return nil, pgx.ErrNoRows
	}
	s := all[n]
	projects := []string{}
	for p, i := range c.schemes {
		if i == id {
			projects = append(projects, p)
		}
	}
	slices.Sort(projects)
	switch path {
	case "/project", "/project/switch":
		if c.projects[project] == "" {
			return nil, pgx.ErrNoRows
		}
		if err := c.refuseArchived(project); err != nil {
			return nil, err
		}
		if seen := r.Header.Get("If-Match"); seen != "" && seen != c.schemes[project]+"/"+strconv.FormatInt(s.Version, 10) {
			return nil, httpapi.Fail(409, "Reload the scheme.")
		}
		if _, err := c.migrate([]string{project}, s, targets, nil, false); err != nil {
			return nil, err
		}
		_, err := c.tx.Exec(c.ctx, `UPDATE projects SET workflow_scheme_id=$1 WHERE id::text=$2 AND id IN (SELECT visible_projects($3))`, id, project, c.user.AccountID)
		return nil, err
	case "/{id}/projectUsages":
		if token := q.Get("nextPageToken"); token != "" {
			q.Set("startAt", token)
		}
		start, size, err := httpapi.Page(q, 50, 100)
		if err != nil {
			return nil, err
		}
		lo := min(int64(len(projects)), start)
		hi := min(int64(len(projects)), lo+int64(size))
		items := []api.ProjectUsage{}
		for _, p := range projects[lo:hi] {
			items = append(items, api.ProjectUsage{Id: &p})
		}
		page := api.ProjectUsagePage{Values: &items}
		if hi < int64(len(projects)) {
			page.NextPageToken = ptr(strconv.FormatInt(hi, 10))
		}
		return api.WorkflowSchemeProjectUsageDTO{WorkflowSchemeId: &id, Projects: &page}, nil
	case "/update", "/update/mappings":
		if update.DefaultWorkflowId != nil {
			s.Flow = *update.DefaultWorkflowId
		}
		if update.WorkflowsForIssueTypes != nil {
			s.Types = map[string]string{}
			for _, group := range *update.WorkflowsForIssueTypes {
				if c.find(group.WorkflowId) == nil {
					return nil, bad("Choose a workflow.")
				}
				for _, k := range group.IssueTypeIds {
					if s.Types[k] != "" {
						return nil, bad("Choose one workflow per issue type.")
					}
					s.Types[k] = group.WorkflowId
				}
			}
		}
		if err := c.validateScheme(s); err != nil {
			return nil, err
		}
		if path == "/update/mappings" {
			return c.migrate(projects, s, nil, nil, true)
		}
		if id == "1" || value(update.Version.VersionNumber) != s.Version || value(update.Version.Id) != id {
			return nil, httpapi.Fail(409, "Keep the built-in scheme or reload the version.")
		}
		if err := access.InTrash(c.ctx, c.tx, "p.workflow_scheme_id::text=$1", id); err != nil {
			return nil, err
		}
		s.Name, s.Description = update.Name, update.Description
		if _, err := c.migrate(projects, s, value(update.StatusMappingsByIssueTypeOverride), value(update.StatusMappingsByWorkflows), false); err != nil {
			return nil, err
		}
		return nil, c.saveScheme(&s)
	}
	if !get {
		draft, err := httpapi.Bool(q, "updateDraftIfNeeded")
		if err != nil {
			return nil, err
		}
		var request struct{ UpdateDraftIfNeeded bool }
		if c.body != nil && json.Unmarshal(c.body, &request) != nil {
			return nil, bad("Invalid scheme.")
		}
		if draft || request.UpdateDraftIfNeeded {
			return nil, bad("Scheme drafts are unavailable. Use a versioned update.")
		}
	}
	if !get && (len(projects) > 0 || id == "1") {
		return nil, httpapi.Fail(409, "Use a versioned update for an active scheme.")
	}
	if !get {
		if err := access.InTrash(c.ctx, c.tx, "p.workflow_scheme_id::text=$1", id); err != nil {
			return nil, err
		}
	}
	return c.editLegacy(r, path, s)
}

func (c *catalog) validateScheme(s scheme) error {
	if c.find(s.Flow) == nil {
		return bad("Choose a default workflow.")
	}
	types, err := metadata.ReadTypes(c.ctx, c.tx, c.user.AccountID)
	if err != nil {
		return err
	}
	for k, id := range s.Types {
		if c.find(id) == nil || !slices.ContainsFunc(types, func(t metadata.Type) bool { return strconv.Itoa(t.ID) == k }) {
			return bad("Choose an issue type and workflow.")
		}
	}
	return nil
}

func (c *catalog) saveScheme(s *scheme) error {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" || utf8.RuneCountInString(s.Name) > 255 {
		return httpapi.Invalid(map[string]string{"name": "Use 1 to 255 characters."})
	}
	if err := c.validateScheme(*s); err != nil {
		return err
	}
	if s.ID == "" {
		if err := c.tx.QueryRow(c.ctx, `INSERT INTO workflow_schemes(name,description,workflow_id) VALUES ($1,$2,$3) RETURNING id::text`, s.Name, s.Description, s.Flow).Scan(&s.ID); err != nil {
			return err
		}
	} else {
		if _, err := c.tx.Exec(c.ctx, `UPDATE workflow_schemes SET name=$1,description=$2,workflow_id=$3,automatic=false,version=version+1 WHERE id=$4`, s.Name, s.Description, s.Flow, s.ID); err != nil {
			return err
		}
		// Leave what stays the same, so that the administration log only has real changes.
		if _, err := c.tx.Exec(c.ctx, "DELETE FROM workflow_overrides WHERE scheme_id=$1 AND ($2::jsonb->>type_id::text)::uuid IS DISTINCT FROM workflow_id", s.ID, s.Types); err != nil {
			return err
		}
		if _, err := c.tx.Exec(c.ctx, "UPDATE projects SET workflow_scheme_id=$1 WHERE workflow_scheme_id=$1 AND id IN (SELECT visible_projects($2))", s.ID, c.user.AccountID); err != nil {
			return err
		}
	}
	for k, id := range s.Types {
		if _, err := c.tx.Exec(c.ctx, "INSERT INTO workflow_overrides(scheme_id,type_id,workflow_id) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING", s.ID, k, id); err != nil {
			return err
		}
	}
	return nil
}

func (c *catalog) editLegacy(r *http.Request, path string, s scheme) (any, error) {
	q := r.URL.Query()
	get, remove := r.Method == "GET", r.Method == "DELETE"
	var in struct {
		Name, Description, DefaultWorkflow, Workflow *string
		IssueTypeMappings                            *map[string]string
		IssueTypes                                   []string
		DefaultMapping, UpdateDraftIfNeeded, Draft   bool
	}
	if c.body != nil && json.Unmarshal(c.body, &in) != nil {
		return nil, bad("Invalid scheme.")
	}
	if in.Draft || in.UpdateDraftIfNeeded || q.Get("updateDraftIfNeeded") == "true" {
		return nil, bad("Scheme drafts are unavailable. Use a versioned update.")
	}
	lookup := func(name string) string {
		for _, f := range c.flows {
			if strings.EqualFold(*f.Name, name) {
				return *f.Id
			}
		}
		return ""
	}
	switch path {
	case "", "/{id}":
		if get {
			return c.legacy(s), nil
		}
		if remove {
			if seen := r.Header.Get("If-Match"); seen != "" && seen != strconv.FormatInt(s.Version, 10) {
				return nil, httpapi.Fail(409, "Reload the scheme.")
			}
			_, err := c.tx.Exec(c.ctx, "DELETE FROM workflow_schemes WHERE id=$1", s.ID)
			return nil, err
		}
		if in.Name != nil {
			s.Name = *in.Name
		}
		if in.Description != nil {
			s.Description = *in.Description
		}
		if in.DefaultWorkflow != nil {
			s.Flow = lookup(*in.DefaultWorkflow)
		}
		if in.IssueTypeMappings != nil {
			s.Types = map[string]string{}
			for k, name := range *in.IssueTypeMappings {
				s.Types[k] = lookup(name)
			}
		}
	case "/{id}/default":
		if get {
			return api.DefaultWorkflow{Workflow: *c.find(s.Flow).Name}, nil
		}
		s.Flow = lookup(value(in.Workflow))
		if remove {
			s.Flow = defaultID
		}
	case "/{id}/issuetype/{issueType}":
		k := r.PathValue("issueType")
		if get || remove {
			var known bool
			if err := c.tx.QueryRow(c.ctx, `SELECT EXISTS(SELECT FROM issue_types WHERE id::text=$1 AND id IN (SELECT visible_issue_types($2)))`, k, c.user.AccountID).Scan(&known); err != nil {
				return nil, err
			}
			if !known {
				return nil, pgx.ErrNoRows
			}
		}
		if get {
			return api.IssueTypeWorkflowMapping{IssueType: &k, Workflow: c.find(s.flow(k)).Name}, nil
		}
		if remove {
			delete(s.Types, k)
		} else {
			s.Types[k] = lookup(value(in.Workflow))
		}
	case "/{id}/workflow":
		name := q.Get("workflowName")
		if name == "" {
			name = value(in.Workflow)
		}
		id := lookup(name)
		if id == "" {
			return nil, pgx.ErrNoRows
		}
		if get {
			return api.IssueTypesWorkflowMapping{Workflow: &name, IssueTypes: ptr(s.kinds(id)), DefaultMapping: ptr(id == s.Flow)}, nil
		}
		for _, k := range s.kinds(id) {
			delete(s.Types, k)
		}
		if remove {
			if id == s.Flow {
				s.Flow = defaultID
			}
		} else {
			if in.DefaultMapping {
				s.Flow = id
			}
			for _, k := range in.IssueTypes {
				s.Types[k] = id
			}
		}
	}
	if err := c.saveScheme(&s); err != nil {
		return nil, err
	}
	return c.legacy(s), nil
}
