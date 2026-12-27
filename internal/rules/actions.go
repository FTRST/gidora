package rules

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/occupysaas/gidora/internal/httpapi"
)

// The rules that an action can have.
const (
	ChangeAssignee = "system:change-assignee"
	UpdateField    = "system:update-field"
)

// Automation rules have these too. Moves don't.
const (
	MoveTo  = "gidora:move"    // statusId
	Comment = "gidora:comment" // text
	Notify  = "gidora:notify"
	Request = "gidora:request"
)

// The types of ChangeAssignee.
const (
	ToPerson  = "to-selected-user"
	ToNobody  = "to-unassigned"
	ToMover   = "to-current-user"
	ToDefault = "to-default-user"
)

// The modes of UpdateField.
const (
	Replace = "replace"
	Append  = "append"
)

// InvalidAction is why an automation rule is turned off when an action names
// something that its project no longer offers, such as a priority.
const InvalidAction = "invalidAction"

const maxActions = 20 // of a move

// Action is something that a move does to the issue, as workflows store it.
type Action struct {
	ID         *string           `json:"id"`
	Key        string            `json:"ruleKey"`
	Parameters map[string]string `json:"parameters"`
}

// BadAction is what someone who saves a workflow hears about the actions of a move.
func BadAction(move, format string, args ...any) error {
	return httpapi.Fail(http.StatusBadRequest, fmt.Sprintf("Actions of the move %q: ", move)+fmt.Sprintf(format, args...))
}

// Check says what is wrong with an action that a move can have, if anything. It
// removes empty parameters that don't belong to it.
func (a Action) Check() string {
	allowed := map[string]bool{}
	switch p := a.Parameters; a.Key {
	case ChangeAssignee:
		allowed["type"] = true
		switch p["type"] {
		case ToPerson:
			allowed["accountId"] = true
			if p["accountId"] == "" {
				return "name a person in accountId."
			}
		case ToNobody, ToMover, ToDefault:
		default:
			return fmt.Sprintf("the type %q isn't supported.", p["type"])
		}
	case UpdateField:
		allowed = map[string]bool{"field": true, "value": true, "mode": true}
		if p["mode"] != Replace && p["mode"] != Append {
			return fmt.Sprintf("choose the mode %s or %s.", Replace, Append)
		}
	default:
		return fmt.Sprintf("only the rules %s and %s are supported.", ChangeAssignee, UpdateField)
	}
	for name, text := range a.Parameters {
		if allowed[name] {
			continue
		}
		if text != "" {
			return fmt.Sprintf("unsupported parameter %q.", name)
		}
		delete(a.Parameters, name)
	}
	return ""
}

// ParseActions reads the actions of a move. The caller checks the field, the value
// and the person, which need the database.
func ParseActions(move string, data json.RawMessage) ([]Action, error) {
	bad := func(format string, args ...any) ([]Action, error) { return nil, BadAction(move, format, args...) }
	if len(data) == 0 {
		return nil, nil
	}
	// Like in Parse, a map keeps every key as it was sent.
	var in any
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, err
	}
	if blank(in) {
		return nil, nil
	}
	list, ok := in.([]any)
	if !ok {
		return bad("send a list.")
	}
	if len(list) > maxActions {
		return bad("use at most %d.", maxActions)
	}
	var out []Action
	for _, item := range list {
		rule, ok := item.(map[string]any)
		if !ok {
			return bad("each needs a ruleKey and parameters.")
		}
		a := Action{Parameters: map[string]string{}}
		for key, v := range rule {
			switch key {
			case "ruleKey":
				a.Key, _ = v.(string)
			case "id":
				id, ok := v.(string)
				if v == nil || id == "" && ok {
					continue
				}
				if !ok || strings.ContainsRune(id, 0) || utf8.RuneCountInString(id) > 255 {
					return bad("an ID is text of at most 255 characters.")
				}
				a.ID = &id
			case "parameters":
				parameters, ok := v.(map[string]any)
				if !ok && v != nil {
					return bad("send the parameters by name.")
				}
				for name, v := range parameters {
					text, ok := v.(string)
					if !ok || strings.ContainsRune(text, 0) {
						return bad("%q must be text without null characters.", name)
					}
					a.Parameters[name] = text
				}
			default:
				return bad("unsupported field %q.", key)
			}
		}
		if message := a.Check(); message != "" {
			return bad("%s", message)
		}
		out = append(out, a)
	}
	return out, nil
}
