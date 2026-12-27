package issues

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/rules"
)

// actionFields are the fields without a custom kind that an action can set. The
// others have their own permission, decide who sees the issue, or come from the move.
var actionFields = []string{"summary", "description", "labels", "priority", "duedate"}

// CanSet says whether an action can set this field, which has no custom kind.
func CanSet(field string) bool { return slices.Contains(actionFields, field) }

// takesMore lists the fields and kinds of custom fields that can also be added to.
var takesMore = []string{"summary", "description", "labels", "textfield", "textarea", "multiselect", "multiuserpicker"}

// actionValue turns the text of an action into what the API takes for a field, or
// for a custom field of a kind.
func actionValue(kind, text string) json.RawMessage {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return json.RawMessage("null")
	}
	var v any
	switch kind {
	case "description", "textarea":
		return PlainDocument(text)
	case "float":
		if !json.Valid([]byte(trimmed)) || trimmed == "null" {
			return json.RawMessage(`""`) // which no number field takes
		}
		return json.RawMessage(trimmed)
	case "labels":
		v = strings.Fields(text)
	case "priority", "select":
		v = map[string]string{"id": trimmed}
	case "userpicker":
		v = map[string]string{"accountId": trimmed}
	case "multiselect", "multiuserpicker":
		name := "id"
		if kind == "multiuserpicker" {
			name = "accountId"
		}
		list := []any{}
		for _, id := range splitIDs(text) {
			list = append(list, map[string]string{name: id})
		}
		v = list
	case "summary", "textfield":
		v = text
	default:
		v = trimmed
	}
	out, _ := json.Marshal(v)
	return out
}

func splitIDs(text string) []string {
	ids := strings.Split(text, ",")
	for n := range ids {
		ids[n] = strings.TrimSpace(ids[n])
	}
	return ids
}

// CheckAction says what is wrong with an action that updates a field, if anything.
// It writes lists of IDs without spaces, and returns the people that the action
// names, for the caller to check. custom and options come from fields.Named, and
// priorities are those that the project offers, for an action that sets a priority.
func CheckAction(a rules.Action, custom []fields.Field, options map[int64][]fields.Option, priorities []metadata.Priority) (people []string, message string) {
	kind, text := a.Parameters["field"], a.Parameters["value"]
	n := slices.IndexFunc(custom, func(f fields.Field) bool { return f.Key() == kind })
	if n < 0 && !slices.Contains(actionFields, kind) {
		return nil, "This field doesn't exist or can't be set."
	}
	if n >= 0 {
		kind = custom[n].Kind
	}
	empty := strings.TrimSpace(text) == ""
	switch {
	case a.Parameters["mode"] == rules.Append && !slices.Contains(takesMore, kind):
		return nil, "This field takes one value, so nothing can be added."
	case empty && a.Parameters["mode"] == rules.Append:
		return nil, "Enter what to add."
	case empty && kind == "priority":
		return nil, "Every issue has a priority."
	}
	raw := actionValue(kind, text)
	if n < 0 {
		return nil, setters[kind](&issue{priorities: priorities}, raw)
	}
	switch kind {
	case "select", "userpicker", "multiselect", "multiuserpicker":
		a.Parameters["value"] = strings.Join(splitIDs(text), ",")
	}
	// A disabled choice can stay. The action does nothing until it is enabled again.
	offered := slices.Clone(options[custom[n].ID])
	for k := range offered {
		offered[k].Disabled = false
	}
	list, message := parseValues(custom[n], raw, offered, nil)
	for _, v := range list {
		if v.Account != nil {
			people = append(people, *v.Account)
		}
	}
	return people, message
}

// customKeys returns the custom fields that actions set.
func customKeys(actions []rules.Action) []string {
	var keys []string
	for _, a := range actions {
		if a.Key == rules.UpdateField && strings.HasPrefix(a.Parameters["field"], "customfield_") {
			keys = append(keys, a.Parameters["field"])
		}
	}
	return keys
}

// act does what a move does besides changing the status, without asking what u may
// change. An action that no longer fits does nothing, because the people who make
// the move can't repair the workflow.
func (i *issue) act(ctx context.Context, tx pgx.Tx, u auth.User, actions []rules.Action, custom *customChange) error {
	for _, a := range actions {
		var err error
		switch field := a.Parameters["field"]; {
		case a.Key == rules.ChangeAssignee:
			err = i.reassign(ctx, tx, u, a)
		case a.Key != rules.UpdateField:
		case slices.Contains(actionFields, field):
			i.update(field, a.Parameters["mode"], a.Parameters["value"])
		default:
			if n := slices.IndexFunc(custom.fields, func(f fields.Field) bool { return f.Key() == field }); n >= 0 {
				err = i.updateCustom(ctx, tx, u, custom, custom.fields[n], a.Parameters["mode"], a.Parameters["value"])
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// reassign never chooses someone who couldn't see the issue afterwards.
func (i *issue) reassign(ctx context.Context, tx pgx.Tx, u auth.User, a rules.Action) error {
	var account *string
	switch a.Parameters["type"] {
	case rules.ToMover:
		account = &u.AccountID
	case rules.ToPerson:
		account = new(a.Parameters["accountId"])
	case rules.ToNobody, rules.ToDefault:
	default:
		return nil
	}
	if deref(account) == deref(i.assignee) {
		return nil
	}
	next := *i
	next.assignee = account
	if account != nil {
		if ok, err := i.canAssign(ctx, tx, u.AccountID, *account); err != nil || !ok {
			return err
		}
		if ok, err := next.canSee(ctx, tx, *account); err != nil || !ok {
			return err
		}
	}
	// Whoever creates an issue must be able to find it.
	if i.id == 0 {
		if ok, err := next.canSee(ctx, tx, u.AccountID); err != nil || !ok {
			return err
		}
	}
	*i = next
	return nil
}

// valueAfter returns the value that an action gives one of actionFields.
func (i issue) valueAfter(field, mode, text string) json.RawMessage {
	raw := actionValue(field, text)
	if mode == rules.Append {
		switch field {
		case "labels":
			raw, _ = json.Marshal(append(slices.Clone(i.labels), strings.Fields(text)...))
		case "summary":
			raw, _ = json.Marshal(i.summary + " " + strings.TrimSpace(text))
		case "description":
			raw = appendDocument(i.description, raw)
		}
	}
	return raw
}

// update sets one of actionFields.
func (i *issue) update(field, mode, text string) {
	next := *i
	if setters[field](&next, i.valueAfter(field, mode, text)) == "" {
		*i = next
	}
}

// updatedText returns the value that an action gives a custom field that has now.
// For fields with several values it has only the new ones.
func updatedText(f fields.Field, now []value, mode, text string) json.RawMessage {
	raw := actionValue(f.Kind, text)
	if mode == rules.Append && len(now) > 0 {
		switch f.Kind {
		case "textfield":
			raw, _ = json.Marshal(*now[0].Text + " " + strings.TrimSpace(text))
		case "textarea":
			raw = appendDocument(now[0].Document, raw)
		}
	}
	return raw
}

func (i issue) updateCustom(ctx context.Context, tx pgx.Tx, u auth.User, c *customChange, f fields.Field, mode, text string) error {
	now, changed := c.next[f.ID]
	if !changed {
		now = c.old[f.ID]
	}
	raw := updatedText(f, now, mode, text)
	parts := []json.RawMessage{raw}
	if f.Multiple() {
		// What still fits counts, even if the rest doesn't.
		var each []json.RawMessage
		if err := json.Unmarshal(raw, &each); err != nil {
			return err
		}
		parts = nil
		for _, part := range each {
			parts = append(parts, json.RawMessage("["+string(part)+"]"))
		}
	}
	var list []value
	for _, part := range parts {
		if fits, message := parseValues(f, part, c.options[f.ID], c.old[f.ID]); message == "" {
			list = append(list, fits...)
		}
	}
	list, err := i.namePeople(ctx, tx, u, list, c.old[f.ID])
	if err != nil || len(list) == 0 && !isNull(raw) {
		return err
	}
	if mode == rules.Append && f.Multiple() {
		for _, v := range now {
			list = slices.DeleteFunc(list, func(added value) bool { return sameValue(added, v) })
		}
		list = append(slices.Clone(now), list...)
	}
	c.next[f.ID] = list
	return nil
}
