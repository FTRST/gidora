package workflows

import (
	"maps"
	"slices"
	"strconv"

	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
)

func (c *catalog) migrate(projects []string, next scheme, types []api.MappingsByIssueTypeOverride, flows []api.MappingsByWorkflow, preview bool) (any, error) {
	type mapping struct{ kind, from, to, status string }
	targets := map[mapping]string{}
	add := func(key mapping, list []api.WorkflowAssociationStatusMapping) error {
		for _, m := range list {
			key.status = value(m.OldStatusId)
			id := value(m.NewStatusId)
			if targets[key] != "" || !slices.Contains(members(c.find(key.to)), id) || slices.Contains(members(c.find(key.to)), key.status) || !slices.Contains(members(c.find(key.from)), key.status) {
				return bad("Map each removed status once.")
			}
			targets[key] = id
		}
		return nil
	}
	for _, group := range flows {
		if c.find(group.OldWorkflowId) == nil || c.find(group.NewWorkflowId) == nil {
			return nil, bad("Choose workflows.")
		}
		if err := add(mapping{"", group.OldWorkflowId, group.NewWorkflowId, ""}, group.StatusMappings); err != nil {
			return nil, err
		}
	}
	var known []metadata.Type
	if len(types) > 0 {
		var err error
		known, err = metadata.ReadTypes(c.ctx, c.tx, c.user.AccountID)
		if err != nil {
			return nil, err
		}
	}
	for _, group := range types {
		k := value(group.IssueTypeId)
		if len(projects) == 0 || !slices.ContainsFunc(known, func(t metadata.Type) bool { return strconv.Itoa(t.ID) == k }) {
			return nil, bad("Choose an issue type.")
		}
		if err := add(mapping{k, c.effective(projects[0], k), next.flow(k), ""}, value(group.StatusMappings)); err != nil {
			return nil, err
		}
	}
	// Filter before locking. Most issues keep their current status.
	ids := make([]int64, len(projects))
	for n, id := range projects {
		ids[n], _ = strconv.ParseInt(id, 10, 64)
	}
	query := `SELECT i.id,i.project_id::text,i.type_id::text,i.status_id::text,i.in_backlog AND NOT EXISTS (SELECT 1 FROM sprints s WHERE s.project_id=i.project_id) AND NOT ` + issues.Follows("i") + `
 FROM issues i WHERE i.project_id=ANY($1::bigint[]) AND NOT EXISTS (
 SELECT FROM workflow_statuses ws WHERE ws.status_id=i.status_id AND ws.workflow_id=coalesce(($3::jsonb->>i.type_id::text)::uuid,$4::uuid))
 AND ` + access.VisibleIssue("i", "$2") + ` ORDER BY i.id`
	if !preview {
		query += " FOR UPDATE OF i"
	}
	rows, err := c.tx.Query(c.ctx, query, ids, c.user.AccountID, next.Types, next.Flow)
	if err != nil {
		return nil, err
	}
	needs := map[string][]string{}
	_, err = c.applySteps(rows, func(i affected) string {
		to := next.flow(i.Kind)
		if preview {
			if !slices.Contains(needs[i.Kind], i.Status) {
				needs[i.Kind] = append(needs[i.Kind], i.Status)
			}
			return i.Status
		}
		key := mapping{i.Kind, c.effective(i.Project, i.Kind), to, i.Status}
		if id := targets[key]; id != "" {
			return id
		}
		key.kind = ""
		return targets[key]
	})
	if err != nil || !preview {
		return nil, err
	}
	required := []api.RequiredMappingByIssueType{}
	pairs := map[[2]string][]string{}
	for _, k := range slices.Sorted(maps.Keys(needs)) {
		list := needs[k]
		required = append(required, api.RequiredMappingByIssueType{IssueTypeId: &k, StatusIds: &list})
		pair := [2]string{c.effective(projects[0], k), next.flow(k)}
		for _, id := range list {
			if !slices.Contains(pairs[pair], id) {
				pairs[pair] = append(pairs[pair], id)
			}
		}
	}
	groups := []api.RequiredMappingByWorkflows{}
	perFlow := []api.StatusesPerWorkflow{}
	statuses := []api.StatusMetadata{}
	used := map[string]bool{next.Flow: true}
	for _, id := range next.Types {
		used[id] = true
	}
	for pair, list := range pairs {
		used[pair[0]] = true
		groups = append(groups, api.RequiredMappingByWorkflows{SourceWorkflowId: &pair[0], TargetWorkflowId: &pair[1], StatusIds: &list})
	}
	seen := map[string]bool{}
	for _, f := range c.flows {
		if !used[*f.Id] {
			continue
		}
		list := members(&f)
		perFlow = append(perFlow, api.StatusesPerWorkflow{WorkflowId: f.Id, InitialStatusId: ptr(initialStatus(&f)), Statuses: &list})
		for _, id := range list {
			if seen[id] {
				continue
			}
			seen[id] = true
			status := c.statuses[id]
			statuses = append(statuses, api.StatusMetadata{Id: &id, Name: &status.Name, Category: ptr(api.StatusMetadataCategory(categories[status.Category]))})
		}
	}
	return api.WorkflowSchemeUpdateRequiredMappingsResponse{StatusMappingsByIssueTypes: &required, StatusMappingsByWorkflows: &groups, Statuses: &statuses, StatusesPerWorkflow: &perFlow}, nil
}
