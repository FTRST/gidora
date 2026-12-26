package workflows

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const restrict = "system:restrict-issue-transition"

// Inspect unsupported fields before decoding. Some clients send empty objects
// even for settings that the contract represents as arrays.
func clean(node any, inMove bool) error {
	switch x := node.(type) {
	case string:
		if strings.ContainsRune(x, 0) {
			return bad("Text can't contain null characters.")
		}
	case []any:
		for _, child := range x {
			if err := clean(child, inMove); err != nil {
				return err
			}
		}
	case map[string]any:
		for key, v := range x {
			if key == "transitionScreen" && inMove {
				continue
			}
			if key == "conditions" && inMove {
				group, err := condition(v)
				if err != nil {
					return err
				}
				if group != nil {
					x[key] = group
				} else {
					delete(x, key)
				}
				continue
			}
			switch key {
			case "scope":
				scope, ok := v.(map[string]any)
				if !ok || scope["type"] != "GLOBAL" || scope["project"] != nil {
					return bad("Only GLOBAL scope is supported.")
				}
			case "layout", "startPointLayout", "loopedTransitionContainerLayout", "fromPort", "toPort":
				delete(x, key)
			case "rules", "actions", "triggers", "screens", "screen", "transitionScreen", "conditions", "validators", "properties", "approvalConfiguration", "customIssueEventId":
				if !empty(v) {
					return bad("Unsupported field " + key + ".")
				}
				delete(x, key)
			default:
				if err := clean(v, key == "transitions"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// condition reads who may make a move, or returns nil if anyone may. It refuses
// what the server doesn't enforce: dropping it would allow more than was meant.
func condition(v any) (*api.ConditionGroupUpdate, error) {
	if empty(v) {
		return nil, nil
	}
	refused := bad("A move can have one condition, " + restrict + ", with roleIds, and accountIds of allow-assignee and allow-reporter.")
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var in struct {
		Operation       api.ConditionGroupUpdateOperation `json:"operation"`
		ConditionGroups []any                             `json:"conditionGroups"`
		Conditions      []struct {
			ID         *string           `json:"id"`
			RuleKey    string            `json:"ruleKey"`
			Parameters map[string]string `json:"parameters"`
		} `json:"conditions"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || in.Operation != "ANY" && in.Operation != "ALL" || len(in.ConditionGroups) > 0 {
		return nil, refused
	}
	if len(in.Conditions) == 0 {
		return nil, nil
	}
	who := map[string]string{}
	for name, list := range in.Conditions[0].Parameters {
		if list == "" {
			continue
		}
		ids := strings.Split(list, ",")
		for i := range ids {
			ids[i] = strings.TrimSpace(ids[i])
			id, err := strconv.ParseInt(ids[i], 10, 64)
			role := name == "roleIds" && err == nil && id > 0 && strconv.FormatInt(id, 10) == ids[i]
			person := name == "accountIds" && (ids[i] == "allow-assignee" || ids[i] == "allow-reporter")
			if !role && !person {
				return nil, refused
			}
		}
		slices.Sort(ids)
		who[name] = strings.Join(slices.Compact(ids), ",")
	}
	if len(in.Conditions) > 1 || in.Conditions[0].RuleKey != restrict || len(who) == 0 {
		return nil, refused
	}
	return &api.ConditionGroupUpdate{Operation: in.Operation, Conditions: &[]*api.WorkflowRuleConfiguration{{RuleKey: restrict, Parameters: &who}}}, nil
}

func empty(v any) bool {
	switch x := v.(type) {
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return v == nil || v == ""
}

// Keep the distinction between an omitted screen and an explicit null.
type moveDefinition api.TransitionUpdateDTO
type moveInput struct {
	moveDefinition
	Screen json.RawMessage `json:"transitionScreen"`
}

func (c *catalog) save(r *http.Request) (any, error) {
	// Both operations share the graph fields. The create request adds a name.
	type definition api.WorkflowUpdate
	var in struct {
		Statuses  []api.WorkflowStatusUpdate `json:"statuses"`
		Workflows []struct {
			definition
			Name        string      `json:"name"`
			Transitions []moveInput `json:"transitions"`
		} `json:"workflows"`
	}
	if json.Unmarshal(c.body, &in) != nil || len(in.Workflows) == 0 {
		return nil, bad("Send workflows.")
	}
	// The locks keep the roles that conditions name from being deleted meanwhile.
	rows, err := c.tx.Query(c.ctx, "SELECT id::text FROM roles ORDER BY id FOR SHARE")
	if err != nil {
		return nil, err
	}
	if c.roles, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, err
	}
	if _, err := fields.LockScreens(c.ctx, c.tx); err != nil {
		return nil, err
	}
	rows, err = c.tx.Query(c.ctx, "SELECT id::text FROM screens")
	if err != nil {
		return nil, err
	}
	if c.screens, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, err
	}
	aliases := map[string]string{}
	for _, s := range in.Statuses {
		id := value(s.Id)
		if id == "" {
			id, err = c.storeStatus("", s.Name, value(s.Description), string(s.StatusCategory))
			if err != nil {
				return nil, err
			}
		}
		ref := s.StatusReference
		if ref == "" || aliases[ref] != "" || c.statuses[id].ID == 0 || c.statuses[ref].ID != 0 && ref != id {
			return nil, bad("Invalid statusReference.")
		}
		aliases[ref] = id
	}
	resolve := func(ref string) string {
		if id := aliases[ref]; id != "" {
			return id
		}
		return ref
	}
	create := strings.HasSuffix(r.URL.Path, "/create")
	out := []api.JiraWorkflow{}
	for _, input := range in.Workflows {
		f := api.JiraWorkflow{Scope: scope(), IsEditable: ptr(true), Name: ptr(strings.TrimSpace(input.Name)), Description: ptr(value(input.Description))}
		ids := []string{}
		for _, s := range input.Statuses {
			id := resolve(s.StatusReference)
			if c.statuses[id].ID == 0 || slices.Contains(ids, id) {
				return nil, bad("Choose distinct statuses.")
			}
			ids = append(ids, id)
		}
		f.Statuses = refs(ids)
		moves, err := c.graph(input.Transitions, ids, resolve, c.find(input.Id))
		if err != nil {
			return nil, err
		}
		f.Transitions = &moves
		version := int64(1)
		if create {
			if *f.Name == "" || utf8.RuneCountInString(*f.Name) > 255 || input.Id != "" {
				return nil, bad("Supply a workflow name of 1 to 255 characters, without an ID.")
			}
			err = c.tx.QueryRow(c.ctx, "INSERT INTO workflows(name,description,transitions) VALUES ($1,$2,$3) RETURNING id::text", *f.Name, *f.Description, moves).Scan(&f.Id)
			if err != nil {
				return nil, err
			}
		} else {
			old := c.find(input.Id)
			if old == nil {
				return nil, pgx.ErrNoRows
			}
			if input.Version.VersionNumber == nil {
				return nil, bad("Supply versionNumber.")
			}
			if *input.Version.VersionNumber != *old.Version.VersionNumber || input.Version.Id != nil && *input.Version.Id != input.Id {
				return nil, httpapi.Fail(409, "Reload the workflow before saving.")
			}
			f.Id = old.Id
			f.Name = old.Name
			version = *old.Version.VersionNumber + 1
			normalize := func(list []api.StatusMigration) {
				for i, m := range list {
					list[i].OldStatusReference = resolve(m.OldStatusReference)
					list[i].NewStatusReference = resolve(m.NewStatusReference)
				}
			}
			normalize(value(input.DefaultStatusMappings))
			for _, m := range value(input.StatusMappings) {
				normalize(m.StatusMigrations)
			}
			if err = c.remap("", old, &f, value(input.DefaultStatusMappings), value(input.StatusMappings)); err != nil {
				return nil, err
			}
			if _, err = c.tx.Exec(c.ctx, "UPDATE workflows SET description=$1,version=$2,transitions=$3 WHERE id=$4", *f.Description, version, moves, *f.Id); err != nil {
				return nil, err
			}
			if _, err = c.tx.Exec(c.ctx, "DELETE FROM workflow_statuses WHERE workflow_id=$1", *f.Id); err != nil {
				return nil, err
			}
		}
		f.Version = &api.DocumentVersion{Id: f.Id, VersionNumber: &version}
		for pos, id := range ids {
			if _, err = c.tx.Exec(c.ctx, "INSERT INTO workflow_statuses(workflow_id,status_id,position) VALUES($1,$2,$3)", *f.Id, c.statuses[id].ID, pos); err != nil {
				return nil, err
			}
		}
		if !create {
			*c.find(input.Id) = f
		}
		out = append(out, f)
	}
	return api.WorkflowReadResponse{Workflows: &out, Statuses: ptr(c.details(out))}, nil
}

func (c *catalog) graph(input []moveInput, ids []string, resolve func(string) string, old *api.JiraWorkflow) ([]api.WorkflowTransitions, error) {
	previous := map[string]*api.WorkflowRuleConfiguration{}
	if old != nil {
		for _, m := range value(old.Transitions) {
			previous[value(m.Id)] = m.TransitionScreen
		}
	}
	moves := []api.WorkflowTransitions{}
	used := map[string]bool{}
	edges := map[string][]string{}
	queue := []string{}
	initial := 0
	for _, t := range input {
		id := value(t.Id)
		name := strings.TrimSpace(value(t.Name))
		target := resolve(value(t.ToStatusReference))
		n, err := strconv.ParseUint(id, 10, 63)
		if err != nil || strconv.FormatUint(n, 10) != id || used[id] || name == "" || utf8.RuneCountInString(name) > 255 || !slices.Contains(ids, target) {
			return nil, bad("Each move needs a unique numeric ID, name and valid target.")
		}
		used[id] = true
		kind := api.WorkflowTransitionsType(value(t.Type))
		links := value(t.Links)
		if (kind == "DIRECTED") != (len(links) > 0) {
			return nil, bad("Only directed moves need sources.")
		}
		switch kind {
		case "INITIAL":
			initial++
			queue = append(queue, target)
		case "GLOBAL":
			queue = append(queue, target)
		case "DIRECTED":
			seen := map[string]bool{}
			for _, link := range links {
				if link == nil {
					return nil, bad("Missing source.")
				}
				source := resolve(value(link.FromStatusReference))
				if !slices.Contains(ids, source) || seen[source] {
					return nil, bad("Choose distinct source statuses.")
				}
				seen[source] = true
				link.FromStatusReference = &source
				edges[source] = append(edges[source], target)
			}
		default:
			return nil, bad("Choose INITIAL, GLOBAL or DIRECTED.")
		}
		m := api.WorkflowTransitions{Id: &id, Name: &name, Description: t.Description, Type: &kind, ToStatusReference: &target, Links: t.Links}
		if t.Screen != nil {
			d := json.NewDecoder(bytes.NewReader(t.Screen))
			d.DisallowUnknownFields()
			if d.Decode(&m.TransitionScreen) != nil {
				return nil, bad("Invalid transition screen.")
			}
		} else {
			m.TransitionScreen = previous[id]
		}
		if rule := m.TransitionScreen; rule != nil {
			params := value(rule.Parameters)
			if kind == "INITIAL" || strings.ContainsRune(value(rule.Id), 0) || rule.RuleKey != "system:transition-screen" || len(params) != 1 || !slices.Contains(c.screens, params["screenId"]) {
				return nil, bad("Choose an existing screen for a non-initial move.")
			}
		}
		if t.Conditions != nil {
			if kind == "INITIAL" {
				return nil, bad("The initial transition can't have conditions.")
			}
			rules := value(t.Conditions.Conditions)
			if list := value(rules[0].Parameters)["roleIds"]; list != "" {
				for id := range strings.SplitSeq(list, ",") {
					if !slices.Contains(c.roles, id) {
						return nil, bad("Role " + id + " in a condition doesn't exist.")
					}
				}
			}
			operation := api.ConditionGroupConfigurationOperation(t.Conditions.Operation)
			m.Conditions = &api.ConditionGroupConfiguration{Operation: &operation, Conditions: &rules, ConditionGroups: &[]*api.ConditionGroupConfiguration{}}
		}
		moves = append(moves, m)
	}
	if initial != 1 {
		return nil, bad("Choose exactly one initial transition.")
	}
	reached := map[string]bool{}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if !reached[id] {
			reached[id] = true
			queue = append(queue, edges[id]...)
		}
	}
	for _, id := range ids {
		if !reached[id] {
			return nil, bad("Unreachable status: " + c.statuses[id].Name + ".")
		}
	}
	return moves, nil
}
