package issues

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
)

func (i issue) checkScreen(ctx context.Context, tx pgx.Tx, u auth.User, in input, custom map[string]json.RawMessage, before issue) error {
	if _, err := fields.LockScreens(ctx, tx); err != nil {
		return err
	}
	creating := before.id == 0
	kind := before.typeID
	if creating {
		kind = i.typeID
	}
	screen, err := fields.Screen(ctx, tx, u.AccountID, i.projectID, kind)
	if err != nil {
		return err
	}
	allowed := map[string]bool{"security": true, "summary": true, "issuetype": true}
	wrong := map[string]string{}
	for _, f := range screen {
		if creating && !f.Create || !creating && !f.Edit {
			continue
		}
		k := f.Key
		allowed[k] = true
		raw, given := in.Fields[k]
		if ops, ok := in.Update[k]; ok {
			for _, op := range ops {
				if v, set := op["set"]; set {
					raw = v
				}
			}
			given = raw != nil || k == "labels" && len(ops) > 0
		}
		if !f.Required || !creating && !given {
			continue
		}
		empty := !given
		switch k {
		case "assignee":
			empty = i.assignee == nil
		case "labels":
			empty = len(i.labels) == 0
		case "duedate":
			empty = i.due == nil
		case "description":
			empty = blankDocument(i.description)
		case "priority":
			empty = empty || isNull(raw)
		case "reporter":
			empty = empty && u.Administrator
		default:
			raw = custom[k]
			var text string
			var list []json.RawMessage
			empty = empty || isNull(raw) || json.Unmarshal(raw, &text) == nil && strings.TrimSpace(text) == "" ||
				json.Unmarshal(raw, &list) == nil && len(list) == 0 || f.Kind == "textarea" && blankDocument(raw)
		}
		if empty {
			wrong[k] = "Enter a value for this required field."
		}
	}
	for k := range in.Fields {
		if !allowed[k] {
			wrong[k] = "This field is not on the form."
		}
	}
	for k := range in.Update {
		if !allowed[k] {
			wrong[k] = "This field is not on the form."
		}
	}
	return invalid(wrong)
}

func blankDocument(raw json.RawMessage) bool {
	var doc node
	if json.Unmarshal(raw, &doc) != nil {
		return true
	}
	var filled func(node) bool
	filled = func(n node) bool {
		return n.Type == "mention" || n.Text != nil && strings.TrimSpace(*n.Text) != "" || slices.ContainsFunc(n.Content, filled)
	}
	return !filled(doc)
}

func (s *Service) onForm(ctx context.Context, u auth.User, all []api.FieldCreateMetadata, project int64, kind int, id int64, origin string) ([]api.FieldCreateMetadata, error) {
	create := id == 0
	screen, err := fields.Screen(ctx, s.DB, u.AccountID, project, kind)
	if err != nil {
		return nil, err
	}
	byKey := map[string]api.FieldCreateMetadata{}
	for _, f := range all {
		byKey[*f.Key] = f
	}
	out := []api.FieldCreateMetadata{byKey["project"], byKey["issuetype"], byKey["summary"]}
	if create {
		out[0].Operations = &[]string{"set"}
	}
	for _, item := range screen {
		if create && !item.Create || !create && !item.Edit {
			continue
		}
		if f, ok := byKey[item.Key]; ok {
			f.Required = &item.Required
			out = append(out, f)
		}
	}
	return s.securityField(ctx, u, origin, project, id, out)
}

// A Go map would sort the fields alphabetically on the wire.
func orderedFields(all []api.FieldCreateMetadata, edit bool) (json.RawMessage, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for j, f := range all {
		if j > 0 {
			buf.WriteByte(',')
		}
		key, err := json.Marshal(*f.Key)
		if err != nil {
			return nil, err
		}
		buf.Write(key)
		buf.WriteByte(':')
		if edit {
			f.FieldId = nil
		}
		if err := json.NewEncoder(&buf).Encode(f); err != nil {
			return nil, err
		}
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}
