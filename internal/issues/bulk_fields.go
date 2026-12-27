package issues

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
)

func valuesOf[T any](p *[]T) []T {
	if p == nil {
		return nil
	}
	return *p
}

func bulkField(id string) bool {
	switch id {
	case "summary", "description", "issuetype", "priority", "duedate", "assignee", "reporter", "labels", "components", "versions", "fixVersions":
		return true
	}
	return strings.HasPrefix(id, "customfield_")
}

// Translate only the published edits. The single issue path checks values,
// screens, field contexts and permissions after it has locked the issue.
func bulkEdits(body api.IssueBulkEditPayload) (input, error) {
	f := body.EditedFieldsInput
	in := input{Fields: map[string]json.RawMessage{}, Update: map[string][]map[string]json.RawMessage{}}
	selected := valuesOf(body.SelectedActions)
	wanted := map[string]bool{}
	for _, id := range selected {
		if !bulkField(id) || wanted[id] {
			return input{}, badBulk
		}
		wanted[id] = true
	}
	valid := len(selected) > 0
	set := func(id string, value any) {
		if !wanted[id] || in.Fields[id] != nil || in.Update[id] != nil {
			valid = false
			return
		}
		raw, err := json.Marshal(value)
		if err != nil {
			valid = false
			return
		}
		in.Fields[id] = raw
	}
	list := func(id, mode string, items []any) {
		switch mode {
		case "REMOVE_ALL":
			set(id, []any{})
		case "REPLACE":
			set(id, items)
		case "ADD", "REMOVE":
			if !wanted[id] || len(items) == 0 || in.Update[id] != nil || in.Fields[id] != nil {
				valid = false
				return
			}
			for _, item := range items {
				raw, err := json.Marshal(item)
				if err != nil {
					valid = false
					return
				}
				in.Update[id] = append(in.Update[id], map[string]json.RawMessage{strings.ToLower(mode): raw})
			}
		default:
			valid = false
		}
	}
	ref := func(id string) map[string]string { return map[string]string{"id": id} }
	if f.Status != nil || f.TimeTrackingField != nil || f.OriginalEstimateField != nil ||
		f.SingleVersionPickerFields != nil || f.ColorFields != nil || f.UrlFields != nil ||
		f.CascadingSelectFields != nil || f.SingleGroupPickerFields != nil || f.MultipleGroupPickerFields != nil {
		return input{}, badBulk
	}
	if f.Priority != nil {
		set("priority", ref(f.Priority.PriorityId))
	}
	if f.IssueType != nil {
		set("issuetype", ref(f.IssueType.IssueTypeId))
	}
	for _, v := range valuesOf(f.LabelsFields) {
		if v.FieldId != "labels" || v.Labels == nil {
			return input{}, badBulk
		}
		items := []any{}
		for _, l := range v.Labels {
			items = append(items, l.Name)
		}
		list("labels", string(v.BulkEditMultiSelectFieldOption), items)
	}
	if v := f.MultiselectComponents; v != nil {
		if v.FieldId != "components" || v.Components == nil {
			return input{}, badBulk
		}
		items := []any{}
		for _, c := range v.Components {
			items = append(items, ref(strconv.FormatInt(c.ComponentId, 10)))
		}
		list("components", string(v.BulkEditMultiSelectFieldOption), items)
	}
	for _, v := range valuesOf(f.MultipleVersionPickerFields) {
		if v.FieldId != "versions" && v.FieldId != "fixVersions" || v.Versions == nil {
			return input{}, badBulk
		}
		items := []any{}
		for _, version := range v.Versions {
			items = append(items, ref(deref(version.VersionId)))
		}
		list(v.FieldId, string(v.BulkEditMultiSelectFieldOption), items)
	}
	// A clearable field must never clear a different kind of built-in field.
	valueFor := func(id string, value any, builtins ...string) {
		if !strings.HasPrefix(id, "customfield_") && !slices.Contains(builtins, id) {
			valid = false
			return
		}
		set(id, value)
	}
	for _, v := range valuesOf(f.SingleLineTextFields) {
		valueFor(v.FieldId, v.Text, "summary")
	}
	for _, v := range valuesOf(f.RichTextFields) {
		valueFor(v.FieldId, v.RichText.AdfValue, "description")
	}
	for _, v := range valuesOf(f.SingleSelectClearableUserPickerFields) {
		valueFor(v.FieldId, v.User, "assignee", "reporter")
	}
	for _, v := range valuesOf(f.MultipleSelectClearableUserPickerFields) {
		valueFor(v.FieldId, v.Users)
	}
	for _, v := range valuesOf(f.ClearableNumberFields) {
		valueFor(v.FieldId, v.Value)
	}
	for _, v := range valuesOf(f.DatePickerFields) {
		if v.Date == nil {
			valueFor(v.FieldId, nil, "duedate")
		} else {
			valueFor(v.FieldId, v.Date.FormattedDate, "duedate")
		}
	}
	for _, v := range valuesOf(f.DateTimePickerFields) {
		valueFor(v.FieldId, v.DateTime.FormattedDateTime)
	}
	for _, v := range valuesOf(f.SingleSelectFields) {
		if v.Option.OptionId == nil {
			valueFor(v.FieldId, nil)
		} else {
			valueFor(v.FieldId, ref(strconv.FormatInt(*v.Option.OptionId, 10)))
		}
	}
	for _, v := range valuesOf(f.MultipleSelectFields) {
		items := []any{}
		for _, o := range v.Options {
			if o.OptionId == nil {
				return input{}, badBulk
			}
			items = append(items, ref(strconv.FormatInt(*o.OptionId, 10)))
		}
		valueFor(v.FieldId, items)
	}
	if !valid || len(selected) != len(in.Fields)+len(in.Update) {
		return input{}, badBulk
	}
	return in, nil
}

func (s *Service) bulkOptions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	names := strings.Split(strings.Join(q["issueIdsOrKeys"], ","), ",")
	if !validNames(names, 1000) {
		return badBulk
	}
	ids, err := s.bulkIDs(r, u, names)
	if err != nil {
		return err
	}
	page, err := List(r.Context(), s.DB, u, "AND i.id=ANY($2) ORDER BY i.id", ids)
	if err != nil {
		return err
	}
	if strings.HasSuffix(r.URL.Path, "/transition") {
		groups := []api.IssueBulkTransitionForWorkflow{}
		for _, i := range page {
			moves, err := available(r.Context(), s.DB, u, i, false)
			if err != nil {
				return err
			}
			transitions := []api.SimplifiedIssueTransition{}
			for _, m := range moves {
				id, err := strconv.ParseInt(m.id, 10, 32)
				if err != nil {
					continue
				}
				transitions = append(transitions, api.SimplifiedIssueTransition{TransitionId: new(int32(id)), TransitionName: &m.name, To: &api.IssueTransitionStatus{StatusId: new(int32(m.target.ID)), StatusName: &m.target.Name}})
			}
			groups = append(groups, api.IssueBulkTransitionForWorkflow{Issues: &[]string{strconv.FormatInt(i.id, 10)}, Transitions: &transitions})
		}
		httpapi.JSON(w, 200, api.BulkTransitionGetAvailableTransitions{AvailableTransitions: &groups})
		return nil
	}
	out := []api.IssueBulkEditField{}
	seen := map[string]bool{}
	var projects []int64
	for _, i := range page {
		if !slices.Contains(projects, i.projectID) {
			projects = append(projects, i.projectID)
		}
	}
	if len(projects) > 0 {
		all, err := s.formFields(r, u, projects...)
		if err != nil {
			return err
		}
		visited := map[[2]int64]bool{}
		for _, i := range page {
			pair := [2]int64{i.projectID, int64(i.kind.ID)}
			if visited[pair] {
				continue
			}
			visited[pair] = true
			meta, err := s.onForm(r.Context(), u, all, i.projectID, i.kind.ID, i.id, s.Auth.Origin(r))
			if err != nil {
				return err
			}
			for _, f := range meta {
				id := deref(f.Key)
				if seen[id] || !bulkField(id) || !strings.Contains(strings.ToLower(deref(f.Name)+" "+id), strings.ToLower(q.Get("searchText"))) {
					continue
				}
				seen[id] = true
				field := api.IssueBulkEditField{Id: f.Key, Name: f.Name, IsRequired: f.Required, Type: f.Key}
				if f.Schema != nil && f.Schema.Custom != nil {
					field.Type = new(fields.Kind(*f.Schema.Custom))
				}
				if id == "labels" || id == "components" || id == "versions" || id == "fixVersions" {
					field.MultiSelectFieldOptions = &[]api.IssueBulkEditFieldMultiSelectFieldOptions{"ADD", "REMOVE", "REPLACE", "REMOVE_ALL"}
				}
				out = append(out, field)
			}
		}
	}
	httpapi.JSON(w, 200, api.BulkEditGetFields{Fields: &out})
	return nil
}
