package issues

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/rules"
)

// Perform carries out an action of an automation rule on the issue that r names,
// as a part of tx. It is a request of u with every check that one gets, unlike the
// actions after a move. The caller has locked the project, so what this reads stays.
func (s *Service) Perform(r *http.Request, tx pgx.Tx, u auth.User, a rules.Action) error {
	i, err := find(r, tx, u)
	if err != nil {
		return err
	}
	switch a.Key {
	case rules.ChangeAssignee:
		value := json.RawMessage("null")
		if a.Parameters["type"] == rules.ToPerson {
			value, _ = json.Marshal(map[string]string{"accountId": a.Parameters["accountId"]})
		}
		return s.changeIn(r, tx, u, input{assignment: true, Fields: map[string]json.RawMessage{"assignee": value}})
	case rules.MoveTo:
		status := a.Parameters["statusId"]
		if status == strconv.Itoa(i.status.ID) {
			return nil
		}
		all, err := available(r.Context(), tx, u, i, false)
		if err != nil {
			return err
		}
		n := slices.IndexFunc(all, func(m move) bool { return strconv.Itoa(m.target.ID) == status })
		if n < 0 {
			return httpapi.Fail(http.StatusConflict, "No move leads from “"+i.status.Name+"” to this status, or its conditions aren't met.")
		}
		return s.changeIn(r, tx, u, input{transition: all[n].id})
	case rules.UpdateField:
		field, mode, text := a.Parameters["field"], a.Parameters["mode"], a.Parameters["value"]
		if slices.Contains(actionFields, field) {
			return s.changeIn(r, tx, u, input{Fields: map[string]json.RawMessage{field: i.valueAfter(field, mode, text)}})
		}
		c, err := i.readCustom(r.Context(), tx, u, nil, []string{field})
		if err != nil {
			return err
		}
		if len(c.fields) == 0 {
			return httpapi.Invalid(map[string]string{field: "This field doesn't exist for this issue."})
		}
		f := c.fields[0]
		now := c.old[f.ID]
		if mode == rules.Append && f.Multiple() {
			text = withPresent(now, text)
		}
		return s.changeIn(r, tx, u, input{Fields: map[string]json.RawMessage{field: updatedText(f, now, mode, text)}})
	}
	return httpapi.Fail(http.StatusBadRequest, "Unknown action.")
}

// withPresent adds IDs to those of a list of choices or people.
func withPresent(now []value, text string) string {
	var ids []string
	for _, v := range now {
		ids = append(ids, deref(v.Option)+deref(v.Account)) // it has one of them
	}
	for _, id := range splitIDs(text) {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return strings.Join(ids, ",")
}
