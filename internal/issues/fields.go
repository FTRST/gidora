package issues

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// input is the body of a create or edit request.
type input struct {
	assignment bool
	screen     string
	transition string      // only set by the transition operation, like the next two
	comment    *NewComment // to add
	canComment bool
	Fields     map[string]json.RawMessage              `json:"fields"`
	Update     map[string][]map[string]json.RawMessage `json:"update"`
}

// setters change one field of an issue. The message they return is shown
// beside the field.
var setters = map[string]func(i *issue, value json.RawMessage) string{
	"security":     setSecurity,
	"components":   setList("components"),
	"versions":     setList("versions"),
	"fixVersions":  setList("fixVersions"),
	"timetracking": setTracking,
	"summary": func(i *issue, value json.RawMessage) string {
		var text string
		if json.Unmarshal(value, &text) != nil {
			return "Enter a summary."
		}
		i.summary = strings.TrimSpace(text)
		switch {
		case i.summary == "":
			return "Enter a summary."
		case strings.ContainsAny(i.summary, "\r\n"):
			return "The summary must be a single line."
		case utf8.RuneCountInString(i.summary) > 255:
			return "The summary can have at most 255 characters."
		}
		return ""
	},
	"issuetype": func(i *issue, value json.RawMessage) string {
		ref, ok := readReference(value)
		if !ok {
			return badType
		}
		if i.kind, ok = metadata.FindType(i.offered, ref.id, ref.name); !ok {
			return badType
		}
		return ""
	},
	"priority": func(i *issue, value json.RawMessage) string {
		if isNull(value) {
			if len(i.priorities) == 0 {
				return "Choose a priority."
			}
			i.priority = metadata.FirstPriority(i.priorities)
			return ""
		}
		return choosePriority(&i.priority, i.priorities, value, "Choose a priority.")
	},
	"resolution": func(i *issue, value json.RawMessage) string {
		i.chosen = nil
		if isNull(value) {
			return ""
		}
		ref, ok := readReference(value)
		if !ok {
			return badResolution
		}
		i.chosen = &ref
		return ""
	},
	"description": func(i *issue, value json.RawMessage) string {
		if isNull(value) {
			i.description = nil
			return ""
		}
		i.description = value
		return CheckDocument(value)
	},
	"assignee": func(i *issue, value json.RawMessage) string {
		id, ok := person(value)
		if !ok {
			return "Choose a person by accountId."
		}
		// "-1" means the default assignee. A new issue can get one from its
		// components, and otherwise nobody is assigned.
		if i.automatic = id != nil && *id == "-1"; i.automatic {
			id = nil
		}
		i.assignee = id
		return ""
	},
	"reporter": func(i *issue, value json.RawMessage) string {
		id, ok := person(value)
		if !ok || id == nil {
			return "Choose a person by accountId."
		}
		i.reporter = *id
		return ""
	},
	"labels": func(i *issue, value json.RawMessage) string {
		var labels []string
		if json.Unmarshal(value, &labels) != nil {
			return "Use a list of labels."
		}
		i.labels = []string{}
		for _, label := range labels {
			if message := addLabel(i, label); message != "" {
				return message
			}
		}
		return ""
	},
	"duedate": func(i *issue, value json.RawMessage) string {
		var text *string
		if json.Unmarshal(value, &text) != nil {
			return "Use a date such as 2027-01-31."
		}
		i.due = nil
		if text == nil || *text == "" {
			return ""
		}
		day, err := time.Parse(time.DateOnly, *text)
		if err != nil {
			return "Use a date such as 2027-01-31."
		}
		i.due = &day
		return ""
	},
}

const badType = "Choose an issue type that the project offers."

// readOffered reads the types of the project, and keeps them as they are until
// the issue is saved.
func (i *issue) readOffered(ctx context.Context, tx pgx.Tx, u auth.User) error {
	if err := metadata.LockTypes(ctx, tx, false); err != nil {
		return err
	}
	all, err := metadata.ProjectTypes(ctx, tx, u.AccountID, i.projectID)
	i.offered = all[i.projectID]
	return err
}

// readPriorities reads the priorities that the project offers, and keeps them as
// they are until the issue is saved.
func (i *issue) readPriorities(ctx context.Context, tx pgx.Tx, u auth.User) error {
	if err := metadata.LockPriorities(ctx, tx, false); err != nil {
		return err
	}
	all, err := metadata.ProjectPriorities(ctx, tx, u.AccountID, i.projectID)
	i.priorities = all[i.projectID]
	return err
}

// TypeChange is the entry in an issue's history.
func TypeChange(from, to metadata.Type) Change {
	return Change{Field: "issuetype", From: strconv.Itoa(from.ID), FromText: from.Name, To: strconv.Itoa(to.ID), ToText: to.Name}
}

// PriorityChange is the entry in an issue's history.
func PriorityChange(from, to metadata.Priority) Change {
	return Change{Field: "priority", From: strconv.Itoa(from.ID), FromText: from.Name, To: strconv.Itoa(to.ID), ToText: to.Name}
}

func isNull(value json.RawMessage) bool { return bytes.Equal(value, []byte("null")) }

// choosePriority reads {"id": "2"} or {"name": "High"}.
func choosePriority(target *metadata.Priority, list []metadata.Priority, value json.RawMessage, message string) string {
	ref, ok := readReference(value)
	if !ok {
		return message
	}
	found, ok := metadata.FindPriority(list, ref.id, ref.name)
	if !ok {
		return message
	}
	*target = found
	return ""
}

// person reads {"accountId": "..."}, {"id": "..."} or null.
func person(value json.RawMessage) (id *string, ok bool) {
	var ref *struct {
		AccountID *string `json:"accountId"`
		ID        *string `json:"id"`
	}
	if json.Unmarshal(value, &ref) != nil {
		return nil, false
	}
	switch {
	case ref == nil:
		return nil, true
	case ref.AccountID != nil:
		return ref.AccountID, true
	}
	// {"accountId": null} means nobody, like null itself.
	return ref.ID, ref.ID != nil || bytes.Contains(value, []byte("null"))
}

func addLabel(i *issue, label string) string {
	if label == "" || strings.ContainsAny(label, " \t\r\n") || utf8.RuneCountInString(label) > 255 {
		return "A label can't be empty, have spaces, or be longer than 255 characters."
	}
	if !slices.Contains(i.labels, label) {
		i.labels = append(i.labels, label)
	}
	return ""
}

// apply makes the changes that in asks for, and returns what is wrong.
func (i *issue) apply(in input, custom map[string]json.RawMessage) map[string]string {
	errs := map[string]string{}
	set := func(name string, value json.RawMessage) {
		if strings.HasPrefix(name, "customfield_") {
			custom[name] = value
			return
		}
		setter, known := setters[name]
		if !known || name == "resolution" && in.transition == "" {
			errs[name] = "This field doesn't exist or can't be set."
		} else if message := setter(i, value); message != "" {
			errs[name] = message
		}
	}
	for name, value := range in.Fields {
		set(name, value)
	}
	for name, operations := range in.Update {
		if _, twice := in.Fields[name]; twice {
			errs[name] = "Change a field in fields or in update, not in both."
			continue
		}
		if (name == "security" || strings.HasPrefix(name, "customfield_")) && (len(operations) != 1 || len(operations[0]) != 1) {
			errs[name] = "Use one set operation."
			continue
		}
		for _, operation := range operations {
			for verb, value := range operation {
				var label string
				switch {
				case verb == "set":
					set(name, value)
				case listProblems[name] != "" && (verb == "add" || verb == "remove"):
					if message := i.changeList(name, verb, value); message != "" {
						errs[name] = message
					}
				case name != "labels" || verb != "add" && verb != "remove" || json.Unmarshal(value, &label) != nil:
					errs[name] = fmt.Sprintf("%q can't be used on this field.", verb)
				case verb == "add":
					if message := addLabel(i, label); message != "" {
						errs[name] = message
					}
				case verb == "remove":
					i.labels = slices.DeleteFunc(i.labels, func(l string) bool { return l == label })
				}
			}
		}
	}
	return errs
}

func (in input) assigns() bool { return in.Fields["assignee"] != nil || in.Update["assignee"] != nil }

// checkPeople checks the people that changed from before: they need an account
// that works, and the assignee must be a member of the project.
func (i *issue) checkPeople(ctx context.Context, tx pgx.Tx, before issue, viewer string, grants access.Grants, assigning bool) (map[string]string, error) {
	errs := map[string]string{}
	if assigning && !grants.Can(access.AssignIssues) {
		return nil, access.Forbidden
	}
	if i.assignee != nil && (before.assignee == nil || *before.assignee != *i.assignee) {
		can, err := i.canAssign(ctx, tx, viewer, *i.assignee)
		if err != nil {
			return nil, err
		}
		if !can {
			errs["assignee"] = "Choose an active project member who can be assigned issues."
		}
	}
	if i.reporter != before.reporter {
		var known bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM users WHERE account_id = $1)", i.reporter).Scan(&known); err != nil {
			return nil, err
		}
		if !grants.Can(access.ModifyReporter) {
			errs["reporter"] = "Only an administrator can choose the reporter."
		} else if !known {
			errs["reporter"] = "Choose someone who has an account."
		}
	}
	return errs, nil
}

// canAssign says whether the account can be assigned issues of the project. The
// locks keep that true until the end of the transaction.
func (i issue) canAssign(ctx context.Context, tx pgx.Tx, viewer, account string) (can bool, err error) {
	if err := access.LockRoles(ctx, tx, viewer, i.projectID, account); err != nil {
		return false, err
	}
	err = tx.QueryRow(ctx, "SELECT $1 IN (SELECT assignable_users($2, $3))", account, i.projectID, viewer).Scan(&can)
	return can, err
}

// fieldInfo describes the fields that viewer can set, for create and edit forms.
func fieldInfo(origin string, viewer auth.User) []api.FieldCreateMetadata {
	var out []api.FieldCreateMetadata
	add := func(key, name, kind, items string, required bool, operations []string, allowed []any) {
		schema := api.JsonTypeBean{Type: &kind, System: &key}
		if items != "" {
			schema.Items = &items
		}
		field := api.FieldCreateMetadata{FieldId: &key, Key: &key, Name: &name, Required: &required, HasDefaultValue: new(bool), Operations: &operations, Schema: &schema}
		if allowed != nil {
			field.AllowedValues = &allowed
		}
		out = append(out, field)
	}
	set := []string{"set"}
	add("project", "Project", "project", "", true, []string{}, nil)
	add("summary", "Summary", "string", "", true, set, nil)
	add("issuetype", "Issue type", "issuetype", "", true, set, nil) // see formFields
	add("parent", "Parent", "issuelink", "", false, set, nil)       // see formFields
	add("description", "Description", "string", "", false, set, nil)
	add("priority", "Priority", "priority", "", false, set, nil) // see formFields
	add("assignee", "Assignee", "user", "", false, set, nil)
	add("labels", "Labels", "array", "string", false, []string{"add", "set", "remove"}, nil)
	add("components", "Components", "array", "component", false, []string{"add", "set", "remove"}, nil)    // see formFields
	add("versions", "Affected versions", "array", "version", false, []string{"add", "set", "remove"}, nil) // see formFields
	add("fixVersions", "Fix versions", "array", "version", false, []string{"add", "set", "remove"}, nil)   // see formFields
	add("timetracking", "Time tracking", "timetracking", "", false, set, nil)
	add("duedate", "Due date", "date", "", false, set, nil)
	if access.ModifyReporter.Allows(viewer.Administrator, nil) {
		add("reporter", "Reporter", "user", "", false, set, nil)
		*out[len(out)-1].HasDefaultValue = true
	}
	return out
}

func invalid(errs map[string]string) error {
	if len(errs) == 0 {
		return nil
	}
	return httpapi.Invalid(errs)
}
