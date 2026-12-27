package workflows

import (
	"encoding/json"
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
	"github.com/occupysaas/gidora/internal/rules"
)

func operationRoutes(mux *http.ServeMux, a *auth.Service) {
	for _, route := range []string{
		"GET status/{idOrName}", "GET statuscategory/{idOrKey}", "GET statuses/byNames",
		"GET statuses/{statusId}/project/{projectId}/issueTypeUsages", "GET statuses/{statusId}/projectUsages", "GET statuses/{statusId}/workflowUsages",
		"GET workflow/{workflowId}/project/{projectId}/issueTypeUsages", "GET workflow/{workflowId}/projectUsages", "GET workflow/{workflowId}/workflowSchemes",
		"POST workflow/history", "POST workflow/history/list", "POST workflows/preview", "GET workflows/capabilities",
		"POST workflows/copy", "POST workflows/create/validation", "POST workflows/update/validation",
	} {
		method, path, _ := strings.Cut(route, " ")
		mux.HandleFunc(method+" /rest/api/3/"+path, a.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			validate := strings.HasSuffix(path, "/validation")
			copyFlow := path == "workflows/copy"
			opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
			if validate || copyFlow {
				opts = pgx.TxOptions{}
			}
			tx, err := a.DB.BeginTx(r.Context(), opts)
			if err != nil {
				return err
			}
			defer func() { _ = tx.Rollback(r.Context()) }()
			c := newCatalog(r.Context(), tx, u)
			public := strings.HasPrefix(path, "status") && !strings.HasSuffix(path, "/workflowUsages")
			if !u.Administrator && !public && path != "workflows/preview" {
				project := r.PathValue("projectId")
				if path == "workflows/capabilities" {
					project = r.URL.Query().Get("projectId")
				}
				if project != "" {
					if err := tx.QueryRow(c.ctx, "SELECT 1 FROM projects WHERE id::text=$1 AND id IN (SELECT visible_projects($2))", project, u.AccountID).Scan(new(int)); err != nil {
						return answer(w, nil, err)
					}
				}
				return access.Forbidden
			}
			if validate || copyFlow {
				if err := audit.Record(c.ctx, tx, u.AccountID, "api"); err != nil {
					return err
				}
			}
			if method == "POST" {
				c.body, err = readBody(w, r)
				if err != nil {
					return err
				}
			}
			if path == "statuscategory/{idOrKey}" {
				cat, ok := metadata.FindCategory(r.PathValue("idOrKey"))
				if !ok {
					return answer(w, nil, pgx.ErrNoRows)
				}
				return answer(w, cat.API(a.Origin(r)), nil)
			}
			if err := c.load(validate || copyFlow); err != nil {
				return err
			}
			var out any
			switch path {
			case "status/{idOrName}", "statuses/byNames":
				out, err = c.lookupStatus(r, a.Origin(r))
			case "workflow/history", "workflow/history/list":
				out, err = c.history(strings.HasSuffix(path, "/list"))
			case "workflows/preview":
				out, err = c.preview()
			case "workflows/capabilities":
				out, err = c.capabilities(r)
			case "workflows/copy":
				out, err = c.copyFlow()
				if err == nil {
					err = tx.Commit(c.ctx)
				}
			case "workflows/create/validation", "workflows/update/validation":
				out, err = c.validate(strings.Contains(path, "/create/"))
				if rollback := tx.Rollback(c.ctx); rollback != nil {
					return rollback
				}
			default:
				out, err = c.usages(r, path)
			}
			return answer(w, out, err)
		}))
	}
}

func (c *catalog) lookupStatus(r *http.Request, origin string) (any, error) {
	q := r.URL.Query()
	project := q.Get("projectId")
	if project != "" && c.projects[project] == "" {
		return nil, pgx.ErrNoRows
	}
	name := r.PathValue("idOrName")
	if name == "" && (len(q["name"]) == 0 || len(q["name"]) > 50 || slices.Contains(q["name"], "")) {
		return nil, bad("Supply status names.")
	}
	found := []api.JiraStatus{}
	for _, id := range c.order {
		s := c.statuses[id]
		if name != "" {
			if name != id && (c.statuses[name].ID != 0 || !strings.EqualFold(name, s.Name)) {
				continue
			}
			for p := range c.projects {
				if c.hasStatus(p, id) {
					return s.API(origin), nil
				}
			}
			return nil, pgx.ErrNoRows
		}
		if slices.ContainsFunc(q["name"], func(n string) bool { return strings.EqualFold(n, s.Name) }) && (project == "" || c.hasStatus(project, id)) {
			found = append(found, api.JiraStatus{Id: &id, Name: &s.Name, Description: &s.Description, Scope: &api.StatusScope{Type: "GLOBAL"}, StatusCategory: new(api.JiraStatusStatusCategory(categories[s.Category]))})
		}
	}
	if name != "" {
		return nil, pgx.ErrNoRows
	}
	return found, nil
}

func (c *catalog) hasStatus(project, status string) bool {
	for _, f := range c.flows {
		if c.uses(project, *f.Id) && slices.Contains(members(&f), status) {
			return true
		}
	}
	return false
}

func (c *catalog) usages(r *http.Request, path string) (any, error) {
	q := r.URL.Query()
	_, size, err := httpapi.Page(q, 50, 201)
	if err != nil {
		return nil, err
	}
	if size < 1 || size > 200 {
		return nil, bad("Use 1 to 200 results.")
	}
	start := 0
	if q.Has("nextPageToken") {
		start, err = strconv.Atoi(q.Get("nextPageToken"))
		if err != nil || start < 0 {
			return nil, bad("Invalid page token.")
		}
	}
	status, flow, project := r.PathValue("statusId"), r.PathValue("workflowId"), r.PathValue("projectId")
	out := map[string]any{}
	if status != "" {
		if c.statuses[status].ID == 0 {
			return nil, pgx.ErrNoRows
		}
		out["statusId"] = status
	} else {
		if c.find(flow) == nil {
			return nil, pgx.ErrNoRows
		}
		out["workflowId"] = flow
	}
	var ids []string
	key := "projects"
	switch {
	case project != "":
		if c.projects[project] == "" {
			return nil, pgx.ErrNoRows
		}
		key = "issueTypes"
		out["projectId"] = project
		id, _ := strconv.ParseInt(project, 10, 64)
		types, err := metadata.ProjectTypes(c.ctx, c.tx, c.user.AccountID, id)
		if err != nil {
			return nil, err
		}
		for _, t := range types[id] {
			k := strconv.Itoa(t.ID)
			f := c.effective(project, k)
			if f == flow || status != "" && slices.Contains(members(c.find(f)), status) {
				ids = append(ids, k)
			}
		}
	case strings.HasSuffix(path, "/workflowUsages"):
		key = "workflows"
		for _, f := range c.flows {
			if slices.Contains(members(&f), status) {
				ids = append(ids, *f.Id)
			}
		}
	case strings.HasSuffix(path, "/workflowSchemes"):
		key = "workflowSchemes"
		rows, err := c.tx.Query(c.ctx, "SELECT scheme_id::text FROM scheme_workflows WHERE workflow_id=$1", flow)
		if err != nil {
			return nil, err
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
	default:
		for p := range c.projects {
			if status != "" && c.hasStatus(p, status) || flow != "" && c.uses(p, flow) {
				ids = append(ids, p)
			}
		}
	}
	slices.Sort(ids)
	start = min(start, len(ids))
	end := min(start+int(size), len(ids))
	values := []map[string]string{}
	for _, id := range ids[start:end] {
		values = append(values, map[string]string{"id": id})
	}
	page := map[string]any{"values": values}
	if end < len(ids) {
		page["nextPageToken"] = strconv.Itoa(end)
	}
	out[key] = page
	return out, nil
}

func (c *catalog) copyFlow() (any, error) {
	in, err := decode[api.WorkflowCopyRequest](c.body)
	if err != nil {
		return nil, err
	}
	if in.WorkflowId == "" {
		return nil, bad("Supply a workflow ID.")
	}
	f := c.find(in.WorkflowId)
	if f == nil {
		return nil, pgx.ErrNoRows
	}
	c.body, err = json.Marshal(map[string]any{"workflows": []any{map[string]any{
		"name": in.WorkflowName, "description": in.Description, "statuses": f.Statuses, "transitions": f.Transitions,
	}}})
	if err != nil {
		return nil, err
	}
	return c.publishGraphs(true)
}

func (c *catalog) validate(create bool) (any, error) {
	var in struct {
		Payload json.RawMessage                `json:"payload"`
		Options api.ValidationOptionsForCreate `json:"validationOptions"`
	}
	if json.Unmarshal(c.body, &in) != nil || in.Payload == nil {
		return nil, bad("Supply a payload.")
	}
	levels := value(in.Options.Levels)
	if len(levels) > 2 || slices.ContainsFunc(levels, func(l api.ValidationOptionsForCreateLevels) bool { return !l.Valid() }) {
		return nil, bad("Choose ERROR or WARNING.")
	}
	c.body = in.Payload
	_, err := c.save(create)
	problems := []api.WorkflowValidationError{}
	if err != nil {
		var known *httpapi.Error
		var pg *pgconn.PgError
		message := "Invalid workflow."
		switch {
		case errors.As(err, &known) && known.Status != 403:
			if known.Message != "" {
				message = known.Message
			}
		case errors.Is(err, pgx.ErrNoRows):
			message = "A referenced item was not found."
		case errors.As(err, &pg) && pg.Code == "23505":
			message = "Choose a unique name."
		default:
			return nil, err
		}
		if len(levels) == 0 || slices.Contains(levels, "ERROR") {
			problems = append(problems, api.WorkflowValidationError{Level: new(api.WorkflowValidationErrorLevel("ERROR")), Message: &message})
		}
	}
	return api.WorkflowValidationErrorList{Errors: &problems}, nil
}

func (c *catalog) capabilities(r *http.Request) (any, error) {
	q := r.URL.Query()
	id, p, k := q.Get("workflowId"), q.Get("projectId"), q.Get("issueTypeId")
	if id == "" {
		if p == "" || k == "" {
			return nil, bad("Supply a workflow or a project and issue type.")
		}
		if c.projects[p] == "" {
			return nil, pgx.ErrNoRows
		}
		project, _ := strconv.ParseInt(p, 10, 64)
		types, err := metadata.ProjectTypes(c.ctx, c.tx, c.user.AccountID, project)
		if err != nil {
			return nil, err
		}
		if _, ok := metadata.FindType(types[project], k, ""); !ok {
			return nil, pgx.ErrNoRows
		}
		id = c.effective(p, k)
	} else if p != "" || k != "" {
		return nil, bad("Supply only one lookup.")
	}
	if c.find(id) == nil {
		return nil, pgx.ErrNoRows
	}
	available := []api.AvailableWorkflowSystemRule{}
	for _, rule := range []struct{ key, name, kind string }{
		{"system:restrict-issue-transition", "Restrict transition", "Condition"},
		{rules.ChangeAssignee, "Change assignee", "Function"},
		{rules.UpdateField, "Update field", "Function"},
		{"system:transition-screen", "Show screen", "Screen"},
	} {
		available = append(available, api.AvailableWorkflowSystemRule{RuleKey: rule.key, Name: rule.name, Description: rule.name, RuleType: api.AvailableWorkflowSystemRuleRuleType(rule.kind), IsVisible: true, IsAvailableForInitialTransition: rule.kind == "Function", IncompatibleRuleKeys: []string{}})
	}
	return api.WorkflowCapabilities{EditorScope: new(api.WorkflowCapabilitiesEditorScope("GLOBAL")), ProjectTypes: &[]api.WorkflowCapabilitiesProjectTypes{"software"}, SystemRules: &available}, nil
}

func (c *catalog) preview() (any, error) {
	in, err := decode[api.WorkflowPreviewRequest](c.body)
	if err != nil {
		return nil, err
	}
	ids, names, kinds := value(in.WorkflowIds), value(in.WorkflowNames), value(in.IssueTypeIds)
	if in.ProjectId == "" || len(ids)+len(names)+len(kinds) == 0 || max(len(ids), len(names), len(kinds)) > 25 {
		return nil, bad("Supply a project and up to 25 of each lookup.")
	}
	if c.projects[in.ProjectId] == "" {
		return nil, pgx.ErrNoRows
	}
	p, _ := strconv.ParseInt(in.ProjectId, 10, 64)
	if !c.user.Administrator {
		var allowed bool
		if err := c.tx.QueryRow(c.ctx, `SELECT EXISTS (SELECT FROM project_permissions
 WHERE project_id=$1 AND account_id=$2 AND permission=$3 AND project_id IN (SELECT visible_projects($2)))`, p, c.user.AccountID, access.AdministerProjects).Scan(&allowed); err != nil {
			return nil, err
		}
		if !allowed {
			return nil, access.Forbidden
		}
	}
	types, err := metadata.ProjectTypes(c.ctx, c.tx, c.user.AccountID, p)
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{}
	for _, t := range types[p] {
		k := strconv.Itoa(t.ID)
		f := c.find(c.effective(in.ProjectId, k))
		if slices.Contains(ids, *f.Id) || slices.Contains(names, *f.Name) || slices.Contains(kinds, k) {
			wanted[*f.Id] = true
		}
	}
	if len(wanted) == 0 {
		return nil, pgx.ErrNoRows
	}
	flows := []api.WorkflowPreview{}
	statuses := []api.JiraWorkflowPreviewStatus{}
	seen := map[string]bool{}
	scope := &api.WorkflowPreviewScope{Type: new(api.WorkflowPreviewScopeType("GLOBAL"))}
	for _, f := range c.flows {
		if !wanted[*f.Id] {
			continue
		}
		refs := []api.WorkflowPreviewStatus{}
		for _, id := range members(&f) {
			refs = append(refs, api.WorkflowPreviewStatus{StatusReference: &id})
			if !seen[id] {
				seen[id] = true
				s := c.statuses[id]
				statuses = append(statuses, api.JiraWorkflowPreviewStatus{Id: &id, StatusReference: &id, Name: &s.Name, Description: &s.Description, Scope: scope, StatusCategory: new(api.JiraWorkflowPreviewStatusStatusCategory(categories[s.Category]))})
			}
		}
		moves := []api.TransitionPreview{}
		for _, m := range value(f.Transitions) {
			links := []api.TransitionLink{}
			for _, l := range value(m.Links) {
				if l != nil {
					links = append(links, api.TransitionLink{FromStatusReference: l.FromStatusReference})
				}
			}
			moves = append(moves, api.TransitionPreview{Id: m.Id, Name: m.Name, Type: new(api.TransitionPreviewType(value(m.Type))), Links: &links, ToStatusReference: m.ToStatusReference})
		}
		flows = append(flows, api.WorkflowPreview{Id: f.Id, Name: f.Name, Description: f.Description, Scope: scope, Statuses: &refs, Transitions: &moves, Version: &api.WorkflowDocumentVersionBean{Id: f.Id, VersionNumber: f.Version.VersionNumber}})
	}
	return api.WorkflowPreviewResponse{Workflows: &flows, Statuses: &statuses}, nil
}
