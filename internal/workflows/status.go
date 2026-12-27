package workflows

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
)

var categories = map[metadata.Category]string{metadata.ToDo: "TODO", metadata.InProgress: "IN_PROGRESS", metadata.Finished: "DONE"}

func (c *catalog) storeStatus(id, name, description, category string) (string, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > 60 || strings.TrimFunc(name, unicode.IsDigit) == "" {
		return "", bad("Use 1 to 60 characters and include a non-digit in the status name.")
	}
	s := metadata.Status{}
	s.Name = name
	s.Description = description
	for k, v := range categories {
		if v == category {
			s.Category = k
		}
	}
	if s.Category == "" {
		return "", bad("Choose a statusCategory.")
	}
	if id == "" {
		err := c.tx.QueryRow(c.ctx, `INSERT INTO statuses(name,description,category,position)
 SELECT $1,$2,$3,coalesce(max(position),0)+1 FROM statuses RETURNING id`, name, description, s.Category).Scan(&s.ID)
		if err != nil {
			return "", err
		}
		id = strconv.Itoa(s.ID)
		c.order = append(c.order, id)
	} else {
		old, ok := c.statuses[id]
		if !ok {
			return "", pgx.ErrNoRows
		}
		s.ID = old.ID
		if _, err := c.tx.Exec(c.ctx, "UPDATE statuses SET name=$1,description=$2,category=$3 WHERE id=$4", name, description, s.Category, s.ID); err != nil {
			return "", err
		}
		if old.Category == metadata.ToDo && s.Category != metadata.ToDo {
			if _, err := c.leaveBacklog(s.ID, 0); err != nil {
				return "", err
			}
		}
		if (old.Category == metadata.Finished) != (s.Category == metadata.Finished) {
			if err := issues.SettleResolutions(c.ctx, c.tx, c.user, "i.status_id = $3", s.ID); err != nil {
				return "", err
			}
		}
	}
	c.statuses[id] = s
	return id, nil
}

// leaveBacklog moves issues that are no longer to do from the backlog to the
// board: those with a status, or those of a project. It returns how many moved.
func (c *catalog) leaveBacklog(status int, project int64) (int, error) {
	if err := access.Upkeep(c.ctx, c.tx); err != nil {
		return 0, err
	}
	// On a board with sprints they stay in the backlog.
	rows, err := c.tx.Query(c.ctx, `WITH left_backlog AS (
		UPDATE issues SET in_backlog=false,updated_at=clock_timestamp()
		WHERE in_backlog AND ($1::integer=0 OR status_id=$1) AND ($3::bigint=0 OR project_id=$3)
			AND status_id IN (SELECT id FROM statuses WHERE category<>'new') AND NOT `+issues.Follows("issues")+` AND `+access.VisibleIssue("issues", "$2")+` RETURNING id,project_id)
		SELECT id FROM left_backlog WHERE project_id NOT IN (SELECT project_id FROM sprints)`, status, c.user.AccountID, project)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return 0, err
	}
	_, err = issues.RecordAll(c.ctx, c.tx, ids, c.user, returned())
	return len(ids), err
}

func returned() issues.Change {
	return issues.Change{Field: "location", FromText: "Backlog", ToText: "Board"}
}

func (c *catalog) status(r *http.Request) (any, error) {
	q := r.URL.Query()
	ids := []string{}
	for _, v := range q["id"] {
		ids = append(ids, strings.Split(v, ",")...)
	}
	search := strings.HasSuffix(r.URL.Path, "/search")
	switch r.Method {
	case "POST":
		in, err := decode[api.StatusCreateRequest](c.body)
		if err != nil {
			return nil, err
		}
		if in.Scope.Type != "GLOBAL" || in.Scope.Project != nil {
			return nil, bad("Only GLOBAL scope is supported.")
		}
		ids = nil
		for _, s := range in.Statuses {
			id, err := c.storeStatus("", s.Name, value(s.Description), string(s.StatusCategory))
			if err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
	case "PUT":
		if strings.HasPrefix(r.URL.Path, "/rest/gidora/") {
			if err := c.unchanged(); err != nil {
				return nil, err
			}
		}
		in, err := decode[api.StatusUpdateRequest](c.body)
		if err != nil {
			return nil, err
		}
		if len(in.Statuses) == 0 {
			return nil, bad("Send statuses.")
		}
		seen := map[string]bool{}
		for _, s := range in.Statuses {
			if s.Id == "" || seen[s.Id] {
				return nil, bad("Send distinct status IDs.")
			}
			seen[s.Id] = true
			if _, err := c.storeStatus(s.Id, s.Name, value(s.Description), string(s.StatusCategory)); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}
	if !search && (len(ids) == 0 || slices.Contains(ids, "")) {
		return nil, bad("Supply status IDs.")
	}
	if r.Method == "DELETE" {
		for _, id := range ids {
			s, ok := c.statuses[id]
			if !ok {
				return nil, pgx.ErrNoRows
			}
			if err := access.InTrash(c.ctx, c.tx, "EXISTS (SELECT 1 FROM issues i WHERE i.project_id = p.id AND i.status_id = $1)", s.ID); err != nil {
				return nil, err
			}
			if _, err := c.tx.Exec(c.ctx, "DELETE FROM statuses WHERE id=$1", s.ID); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}
	if search {
		ids = c.order
		if q.Has("projectId") {
			f := c.find(c.projects[q.Get("projectId")])
			if f == nil {
				return nil, pgx.ErrNoRows
			}
			include, err := httpapi.Bool(q, "includeGlobalStatuses")
			if err != nil {
				return nil, err
			}
			if !include {
				ids = members(f)
				for _, flow := range c.overrides[q.Get("projectId")] {
					for _, id := range members(c.find(flow)) {
						if !slices.Contains(ids, id) {
							ids = append(ids, id)
						}
					}
				}
			}
		}
	}
	out := []api.JiraStatus{}
	for _, id := range ids {
		s, ok := c.statuses[id]
		if !ok {
			continue
		}
		cat := categories[s.Category]
		if search && (!matches(s.Name, q.Get("searchString")) || q.Has("statusCategory") && q.Get("statusCategory") != cat) {
			continue
		}
		out = append(out, api.JiraStatus{Id: &id, Name: &s.Name, Description: &s.Description, Scope: &api.StatusScope{Type: "GLOBAL"}, StatusCategory: ptr(api.JiraStatusStatusCategory(cat))})
	}
	if !search {
		return out, nil
	}
	start, size, err := httpapi.Page(q, 200, 200)
	if err != nil {
		return nil, err
	}
	total := int64(len(out))
	lo := min(total, start)
	out = out[lo:min(total, lo+int64(size))]
	return api.PageOfStatuses{Values: &out, Total: &total, StartAt: &start, MaxResults: &size, IsLast: ptr(lo+int64(size) >= total)}, nil
}

// unchanged refuses edits of statuses that differ from what the person saw.
// The rest of the body is the same as for the documented operation.
func (c *catalog) unchanged() error {
	in, err := decode[api.StatusEdits](c.body)
	if err != nil {
		return err
	}
	for _, edit := range in.Statuses {
		if !edit.Seen.StatusCategory.Valid() {
			return bad("Send each status as you saw it.")
		}
		s, ok := c.statuses[edit.Id]
		if !ok {
			return pgx.ErrNoRows
		}
		if edit.Seen.Name != s.Name || edit.Seen.Description != s.Description || string(edit.Seen.StatusCategory) != categories[s.Category] {
			return httpapi.Fail(409, "Someone else changed a status meanwhile.")
		}
	}
	return nil
}

func members(f *api.JiraWorkflow) []string {
	ids := []string{}
	for _, s := range *f.Statuses {
		ids = append(ids, *s.StatusReference)
	}
	return ids
}

func (c *catalog) remap(project string, old, next *api.JiraWorkflow, defaults []api.StatusMigration, overrides []api.StatusMappingDTO) error {
	keep := members(next)
	from := members(old)
	replacements := map[string]string{}
	add := func(kind string, list []api.StatusMigration) error {
		for _, m := range list {
			key := kind + "/" + m.OldStatusReference
			if replacements[key] != "" || !slices.Contains(from, m.OldStatusReference) || slices.Contains(keep, m.OldStatusReference) || !slices.Contains(keep, m.NewStatusReference) {
				return bad("Map each removed status once to a status in the workflow.")
			}
			replacements[key] = m.NewStatusReference
		}
		return nil
	}
	if err := add("", defaults); err != nil {
		return err
	}
	var types []metadata.Type
	if len(overrides) > 0 {
		var err error
		if types, err = metadata.ReadTypes(c.ctx, c.tx, c.user.AccountID); err != nil {
			return err
		}
	}
	for _, m := range overrides {
		if c.effective(m.ProjectId, m.IssueTypeId) != *old.Id {
			return pgx.ErrNoRows
		}
		if _, ok := metadata.FindType(types, m.IssueTypeId, ""); !ok {
			return bad("Choose an issue type.")
		}
		if err := add(m.ProjectId+"/"+m.IssueTypeId, m.StatusMigrations); err != nil {
			return err
		}
	}
	_, err := c.replace(project, *old.Id, keep, replacements)
	return err
}

// step is a change that several issues have in common.
type step struct {
	from, to string
	returns  bool // to the board
}

// replace gives the issues of a workflow, or of one of its projects, another
// status if theirs is not in keep. The keys of replacements are project/type/status
// or /status.
func (c *catalog) replace(project, flow string, keep []string, replacements map[string]string) (map[step][]int64, error) {
	rows, err := c.tx.Query(c.ctx, `SELECT i.id,i.project_id::text,i.type_id::text,i.status_id::text,i.in_backlog AND NOT EXISTS (SELECT 1 FROM sprints s WHERE s.project_id=i.project_id) AND NOT `+issues.Follows("i")+`
 FROM issues i JOIN projects p ON p.id=i.project_id WHERE issue_workflow(p,i.type_id)=$1 AND ($2='' OR p.id::text=$2)
 AND `+access.VisibleIssue("i", "$3")+` AND NOT(i.status_id::text=ANY($4::text[])) ORDER BY i.id FOR UPDATE OF i`, flow, project, c.user.AccountID, keep)
	if err != nil {
		return nil, err
	}
	return c.applySteps(rows, func(i affected) string {
		id := replacements[i.Project+"/"+i.Kind+"/"+i.Status]
		if id == "" {
			id = replacements["/"+i.Status]
		}
		return id
	})
}

type affected struct {
	ID                    int64
	Project, Kind, Status string
	Backlog               bool
}

func (c *catalog) applySteps(rows pgx.Rows, target func(affected) string) (map[step][]int64, error) {
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[affected])
	if err != nil {
		return nil, err
	}
	// Issues that change in the same way are saved together, because the projects stay locked.
	steps := map[step][]int64{}
	missing := []string{}
	for _, i := range all {
		id := target(i)
		if id == i.Status {
			continue
		}
		before := c.statuses[i.Status]
		if id == "" {
			if !slices.Contains(missing, before.Name) {
				missing = append(missing, before.Name)
			}
			continue
		}
		s := step{i.Status, id, i.Backlog && c.statuses[id].Category != metadata.ToDo}
		steps[s] = append(steps[s], i.ID)
	}
	if len(missing) > 0 {
		return nil, bad("Choose replacements for " + strings.Join(missing, ", ") + ".")
	}
	if err := access.Upkeep(c.ctx, c.tx); err != nil {
		return nil, err
	}
	for s, ids := range steps {
		after := c.statuses[s.to]
		changes := []issues.Change{{Field: "status", From: s.from, FromText: c.statuses[s.from].Name, To: s.to, ToText: after.Name}}
		if s.returns {
			changes = append(changes, returned())
		}
		if _, err := c.tx.Exec(c.ctx, `UPDATE issues SET status_id=$1,in_backlog=in_backlog AND $2,updated_at=clock_timestamp()
			WHERE id=ANY($3) AND `+access.VisibleIssue("issues", "$4"), after.ID, after.Category == metadata.ToDo, ids, c.user.AccountID); err != nil {
			return nil, err
		}
		if _, err := issues.RecordAll(c.ctx, c.tx, ids, c.user, changes...); err != nil {
			return nil, err
		}
		if (c.statuses[s.from].Category == metadata.Finished) != (after.Category == metadata.Finished) {
			if err := issues.SettleResolutions(c.ctx, c.tx, c.user, "i.id = ANY($3)", ids); err != nil {
				return nil, err
			}
		}
	}
	return steps, nil
}
