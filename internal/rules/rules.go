// Package rules reads and checks the conditions of a workflow's moves, which say
// who can make them, and their actions, which say what else they do.
package rules

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const (
	restrict = "system:restrict-issue-transition"
	maxDepth = 3  // levels of groups
	maxNames = 50 // in all rules of a move
)

// The parameters of the rule. Each is a list with commas.
const (
	Accounts    = "accountIds"
	Roles       = "roleIds"
	Groups      = "groupIds"
	Permissions = "permissionKeys"
)

const (
	assignee = "allow-assignee"
	reporter = "allow-reporter"
)

// Group is a condition as the API documents it, and as workflows store it.
type Group struct {
	Operation  string  `json:"operation"`
	Conditions []Rule  `json:"conditions"`
	Groups     []Group `json:"conditionGroups"`
}

// Rule lets through everyone who matches one of the names in its parameters.
type Rule struct {
	ID         *string           `json:"id"` // always null
	Key        string            `json:"ruleKey"`
	Parameters map[string]string `json:"parameters"`
}

func bad(format string, args ...any) error {
	return httpapi.Fail(http.StatusBadRequest, "Conditions of a move: "+fmt.Sprintf(format, args...))
}

// Parse reads who may make a move, or returns nil if anyone may. It refuses what
// Check doesn't know: dropping it could let more people through than was meant.
func Parse(data json.RawMessage) (*Group, error) {
	if len(data) == 0 {
		return nil, nil
	}
	// A map keeps every key as it was sent. A struct would also take other letter case.
	var in any
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, err
	}
	if blank(in) {
		return nil, nil
	}
	names := 0
	g, err := parseGroup(in, 1, &names)
	if err != nil || len(g.Conditions)+len(g.Groups) == 0 {
		return nil, err
	}
	return &g, nil
}

// blank covers what clients send for a setting that they don't use.
func blank(v any) bool {
	switch x := v.(type) {
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return v == nil || v == ""
}

func parseGroup(v any, depth int, names *int) (Group, error) {
	g := Group{Conditions: []Rule{}, Groups: []Group{}}
	in, ok := v.(map[string]any)
	if !ok {
		return g, bad("send groups with operation, conditions and conditionGroups.")
	}
	if depth > maxDepth {
		return g, bad("use at most %d levels of groups.", maxDepth)
	}
	g.Operation, _ = in["operation"].(string)
	if g.Operation != "ANY" && g.Operation != "ALL" {
		return g, bad("each group needs the operation ANY or ALL.")
	}
	for key, value := range in {
		if key == "operation" {
			continue
		}
		if key != "conditions" && key != "conditionGroups" {
			return g, bad("unsupported field %q.", key)
		}
		list, ok := value.([]any)
		if !ok && value != nil {
			return g, bad("%s must be a list.", key)
		}
		for _, item := range list {
			if key == "conditions" {
				r, err := parseRule(item, names)
				if err != nil {
					return g, err
				}
				g.Conditions = append(g.Conditions, r)
				continue
			}
			child, err := parseGroup(item, depth+1, names)
			if err != nil {
				return g, err
			}
			if len(child.Conditions)+len(child.Groups) == 0 {
				return g, bad("a group inside another one can't be empty.")
			}
			g.Groups = append(g.Groups, child)
		}
	}
	return g, nil
}

func parseRule(v any, names *int) (Rule, error) {
	r := Rule{Key: restrict, Parameters: map[string]string{}}
	in, _ := v.(map[string]any)
	if in["ruleKey"] != restrict {
		return r, bad("only the rule %s is supported.", restrict)
	}
	for key, value := range in {
		switch key {
		case "ruleKey", "parameters":
		case "id":
			if _, ok := value.(string); !ok && value != nil {
				return r, bad("the ID of a rule is text.")
			}
		default:
			return r, bad("unsupported field %q in a rule.", key)
		}
	}
	parameters, ok := in["parameters"].(map[string]any)
	if !ok && in["parameters"] != nil {
		return r, bad("send the parameters of a rule by name.")
	}
	for name, value := range parameters {
		list, ok := value.(string)
		if !ok {
			return r, bad("%q must be text.", name)
		}
		if list == "" {
			continue // names nobody
		}
		ids := strings.Split(list, ",")
		for i := range ids {
			ids[i] = strings.TrimSpace(ids[i])
			if err := checkName(name, ids[i]); err != nil {
				return r, err
			}
		}
		slices.Sort(ids)
		ids = slices.Compact(ids)
		if *names += len(ids); *names > maxNames {
			return r, bad("name at most %d roles, groups, people and permissions in one move.", maxNames)
		}
		r.Parameters[name] = strings.Join(ids, ",")
	}
	if len(r.Parameters) == 0 {
		return r, bad("each rule must name someone.")
	}
	return r, nil
}

// checkName checks what doesn't need the database.
func checkName(parameter, id string) error {
	ok := id != "" && !strings.ContainsRune(id, 0)
	switch parameter {
	case Accounts, Groups:
	case Roles:
		n, err := strconv.ParseInt(id, 10, 64)
		ok = err == nil && n > 0 && strconv.FormatInt(n, 10) == id
	case Permissions:
		ok = access.Permission(id).Assignable()
	default:
		return bad("unsupported parameter %q.", parameter)
	}
	if !ok {
		return bad("%q can't be used in %s.", id, parameter)
	}
	return nil
}

// Names returns the IDs that the rules have in a parameter, without allow-assignee
// and allow-reporter.
func (g *Group) Names(parameter string) []string {
	var ids []string
	if g == nil {
		return ids
	}
	for _, r := range g.Conditions {
		if list := r.Parameters[parameter]; list != "" {
			ids = append(ids, strings.Split(list, ",")...)
		}
	}
	for i := range g.Groups {
		ids = append(ids, g.Groups[i].Names(parameter)...)
	}
	return slices.DeleteFunc(ids, func(id string) bool { return parameter == Accounts && (id == assignee || id == reporter) })
}

// Person is someone who wants to make a move, with what they have in the project
// and on the issue. Read all of it at the same moment.
type Person struct {
	AccountID              string
	Active, Administrator  bool
	Assignee, Reporter     bool
	Roles, Groups, Granted []string
}

// Choice is one way to meet a need. Only roles, groups and permissions have an ID.
type Choice struct{ Type, ID string }

// Need is what someone lacks. Any of its choices would do.
type Need []Choice

var other = []Need{{{Type: "other"}}}

// Check says whether p can make the move, and otherwise what they need. They need
// all of it. Whatever it doesn't know lets nobody through.
func (g *Group) Check(p Person) (needs []Need, ok bool) {
	if !p.Active {
		return other, false
	}
	if g == nil {
		return nil, true
	}
	return g.check(p)
}

func (g *Group) check(p Person) ([]Need, bool) {
	var failed [][]Need
	total := len(g.Conditions) + len(g.Groups)
	add := func(needs []Need, ok bool) {
		if !ok {
			failed = append(failed, needs)
		}
	}
	for _, r := range g.Conditions {
		add(r.check(p))
	}
	for i := range g.Groups {
		add(g.Groups[i].check(p))
	}
	switch {
	case total == 0:
		return other, false
	case g.Operation == "ALL":
		var all []Need
		for _, need := range slices.Concat(failed...) {
			if !slices.ContainsFunc(all, func(n Need) bool { return slices.Equal(n, need) }) {
				all = append(all, need)
			}
		}
		return all, len(failed) == 0
	case g.Operation != "ANY":
		return other, false
	case len(failed) < total:
		return nil, true
	}
	var one Need
	for _, needs := range failed {
		// Several needs in one alternative don't fit in a list of choices.
		if len(needs) != 1 {
			return other, false
		}
		for _, c := range needs[0] {
			if !slices.Contains(one, c) {
				one = append(one, c)
			}
		}
	}
	return []Need{one}, false
}

func (r Rule) check(p Person) ([]Need, bool) {
	if r.Key != restrict || len(r.Parameters) == 0 {
		return other, false
	}
	var need Need
	met, named := false, false
	for _, parameter := range []string{Roles, Groups, Permissions, Accounts} {
		list := r.Parameters[parameter]
		if list == "" {
			continue
		}
		for id := range strings.SplitSeq(list, ",") {
			c := Choice{ID: id}
			switch {
			case parameter == Roles:
				c.Type = "projectRole"
				met = met || slices.Contains(p.Roles, id)
			case parameter == Groups:
				c.Type = "group"
				met = met || slices.Contains(p.Groups, id)
			case parameter == Permissions:
				c.Type = "permission"
				key := access.Permission(id)
				met = met || key.Assignable() && key.Allows(p.Administrator, p.Granted)
			case id == assignee:
				c = Choice{Type: "assignee"}
				met = met || p.Assignee
			case id == reporter:
				c = Choice{Type: "reporter"}
				met = met || p.Reporter
			default:
				named = true
				met = met || id == p.AccountID
				continue
			}
			if !slices.Contains(need, c) {
				need = append(need, c)
			}
		}
	}
	if named {
		// Never say who it is. Last, because the order of IDs is random.
		need = append(need, Choice{Type: "user"})
	}
	for name := range r.Parameters {
		// It might take away what the others give.
		if name != Roles && name != Groups && name != Permissions && name != Accounts {
			return other, false
		}
	}
	if len(need) == 0 {
		return other, false
	}
	return []Need{need}, met
}
