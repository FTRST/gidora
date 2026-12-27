package workflows

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/rules"
)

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
			// graph reads these.
			if inMove && (key == "transitionScreen" || key == "conditions" || key == "actions") {
				continue
			}
			// Decoding would take it for the real one.
			for _, name := range []string{"conditions", "actions"} {
				if key != name && strings.EqualFold(key, name) {
					return bad("Unsupported field " + key + ".")
				}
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
	Screen     json.RawMessage `json:"transitionScreen"`
	Conditions json.RawMessage `json:"conditions"`
	Actions    json.RawMessage `json:"actions"`
}

// loadNames reads what moves can name. The locks keep it from being deleted
// meanwhile. Groups come before roles, like in access.
func (c *catalog) loadNames() error {
	c.named = map[string][]string{}
	for _, table := range []struct{ parameter, name string }{{rules.Groups, "groups"}, {rules.Roles, "roles"}} {
		rows, err := c.tx.Query(c.ctx, "SELECT id::text FROM "+table.name+" t ORDER BY t.id FOR SHARE")
		if err != nil {
			return err
		}
		if c.named[table.parameter], err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
	}
	if _, err := fields.LockScreens(c.ctx, c.tx); err != nil {
		return err
	}
	rows, err := c.tx.Query(c.ctx, "SELECT id::text FROM screens")
	if err != nil {
		return err
	}
	c.screens, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if err := metadata.LockPriorities(c.ctx, c.tx, false); err != nil {
		return err
	}
	c.priorities, err = metadata.ReadPriorities(c.ctx, c.tx, c.user.AccountID)
	return err
}

// miss stops saving a workflow with err. While a draft is checked it notes the
// problem instead and goes on.
func (c *catalog) miss(p api.WorkflowDraftProblem, err error) error {
	if c.problems == nil {
		return err
	}
	*c.problems = append(*c.problems, p)
	return nil
}

func (c *catalog) save(create bool) (*api.WorkflowReadResponse, error) {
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
	if err := c.loadNames(); err != nil {
		return nil, err
	}
	aliases := map[string]string{}
	for _, s := range in.Statuses {
		id := value(s.Id)
		if id == "" {
			var err error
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
	out := []api.JiraWorkflow{}
	seen := map[string]bool{}
	for _, input := range in.Workflows {
		if !create && seen[input.Id] {
			return nil, bad("Supply each workflow only once.")
		}
		seen[input.Id] = true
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
	return &api.WorkflowReadResponse{Workflows: &out, Statuses: ptr(c.details(out))}, nil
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
			if kind == "INITIAL" || strings.ContainsRune(value(rule.Id), 0) || rule.RuleKey != "system:transition-screen" || len(params) != 1 {
				return nil, bad("Choose an existing screen for a non-initial move.")
			}
			if screen := params["screenId"]; !slices.Contains(c.screens, screen) {
				if err := c.miss(api.WorkflowDraftProblem{Type: "screen", TransitionId: &id, Id: &screen}, bad("Choose an existing screen for a non-initial move.")); err != nil {
					return nil, err
				}
			}
		}
		group, err := rules.Parse(t.Conditions)
		if err != nil {
			return nil, err
		}
		if group != nil {
			if kind == "INITIAL" {
				return nil, bad("The initial transition can't have conditions.")
			}
			if err := c.checkNames(id, group); err != nil {
				return nil, err
			}
			m.Conditions = conditions(*group)
		}
		actions, err := rules.ParseActions(name, t.Actions)
		if err != nil {
			return nil, err
		}
		if len(actions) > 0 {
			if err := c.checkActions(id, name, actions); err != nil {
				return nil, err
			}
			list := []*api.WorkflowRuleConfiguration{}
			for _, a := range actions {
				list = append(list, &api.WorkflowRuleConfiguration{Id: a.ID, RuleKey: a.Key, Parameters: &a.Parameters})
			}
			m.Actions = &list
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
			if err := c.miss(api.WorkflowDraftProblem{Type: "unreachable", StatusReference: &id}, bad("Unreachable status: "+c.statuses[id].Name+".")); err != nil {
				return nil, err
			}
		}
	}
	return moves, nil
}

// checkNames refuses a condition with a role, group or person that doesn't exist.
func (c *catalog) checkNames(move string, g *rules.Group) error {
	people, err := c.tx.Query(c.ctx, "SELECT account_id FROM users WHERE account_id = ANY($1)", append([]string{}, g.Names(rules.Accounts)...))
	if err != nil {
		return err
	}
	// People can only be deactivated, so this needs no lock.
	if c.named[rules.Accounts], err = pgx.CollectRows(people, pgx.RowTo[string]); err != nil {
		return err
	}
	for _, parameter := range []string{rules.Roles, rules.Groups, rules.Accounts} {
		for _, id := range g.Names(parameter) {
			if !slices.Contains(c.named[parameter], id) {
				if err := c.miss(api.WorkflowDraftProblem{Type: "rule", TransitionId: &move, Id: &id}, bad(fmt.Sprintf("Conditions of a move: %q in %s doesn't exist.", id, parameter))); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// checkActions refuses an action that could never work. One that has only become
// stale, such as for a field in the trash, stays, so that it can't keep people
// from saving something else.
func (c *catalog) checkActions(id, move string, actions []rules.Action) error {
	keys := []string{}
	for _, a := range actions {
		if a.Key == rules.UpdateField {
			keys = append(keys, a.Parameters["field"])
		}
	}
	// The locks keep the fields and their choices from being deleted meanwhile.
	custom, options, err := fields.Named(c.ctx, c.tx, keys)
	if err != nil {
		return err
	}
	refuse := func(a rules.Action, err error) error {
		p := api.WorkflowDraftProblem{Type: "action", TransitionId: &id}
		if field := a.Parameters["field"]; field != "" {
			p.Id = &field
		}
		return c.miss(p, err)
	}
	people := make([][]string, len(actions))
	for n, a := range actions {
		if a.Key == rules.ChangeAssignee {
			if person := a.Parameters["accountId"]; person != "" {
				people[n] = []string{person}
			}
			continue
		}
		named, message := issues.CheckAction(a, custom, options, c.priorities)
		if message != "" {
			if err := refuse(a, rules.BadAction(move, "%s: %s", a.Parameters["field"], message)); err != nil {
				return err
			}
			continue
		}
		people[n] = named
	}
	rows, err := c.tx.Query(c.ctx, "SELECT account_id FROM users WHERE account_id = ANY($1)", slices.Concat([]string{}, slices.Concat(people...)))
	if err != nil {
		return err
	}
	known, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for n, a := range actions {
		for _, person := range people[n] {
			if !slices.Contains(known, person) {
				if err := refuse(a, rules.BadAction(move, "the person %q doesn't exist.", person)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func conditions(g rules.Group) *api.ConditionGroupConfiguration {
	list, groups := []*api.WorkflowRuleConfiguration{}, []*api.ConditionGroupConfiguration{}
	for _, r := range g.Conditions {
		list = append(list, &api.WorkflowRuleConfiguration{RuleKey: r.Key, Parameters: &r.Parameters})
	}
	for _, child := range g.Groups {
		groups = append(groups, conditions(child))
	}
	return &api.ConditionGroupConfiguration{Operation: ptr(api.ConditionGroupConfigurationOperation(g.Operation)), Conditions: &list, ConditionGroups: &groups}
}
