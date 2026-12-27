package issues

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/auth"
)

// listed is something of a project that an issue can have several of: a component or
// a version.
type listed interface {
	// Key is the ID, and the name that is unique in the project ignoring case.
	Key() (int64, string)
}

// listProblems says what is wrong with the value of each such field.
var listProblems = map[string]string{
	"components":  "Choose components of this project.",
	"versions":    badVersion,
	"fixVersions": badVersion,
}

// listStep is a change to such a list that waits until the project is locked.
type listStep struct {
	field, verb string // set, add or remove
	named       []reference
}

// readListed reads {"id": "10000"} or {"name": "Shop"}.
func readListed(raw json.RawMessage) (reference, bool) {
	ref, ok := readReference(raw)
	return ref, ok && (ref.id != "" || ref.name != "")
}

// setList replaces the whole list of a field.
func setList(field string) func(*issue, json.RawMessage) string {
	return func(i *issue, value json.RawMessage) string {
		var list []json.RawMessage // null gives none
		if json.Unmarshal(value, &list) != nil {
			return listProblems[field]
		}
		step := listStep{field: field, verb: "set"}
		for _, raw := range list {
			ref, ok := readListed(raw)
			if !ok {
				return listProblems[field]
			}
			step.named = append(step.named, ref)
		}
		i.listSteps = append(i.listSteps, step)
		return ""
	}
}

// changeList is the add and remove of an update.
func (i *issue) changeList(field, verb string, value json.RawMessage) string {
	ref, ok := readListed(value)
	if !ok {
		return listProblems[field]
	}
	i.listSteps = append(i.listSteps, listStep{field, verb, []reference{ref}})
	return ""
}

// changesList says whether the request names one of the fields.
func (i *issue) changesList(fields ...string) bool {
	return slices.ContainsFunc(i.listSteps, func(s listStep) bool { return slices.Contains(fields, s.field) })
}

// settleList returns what the issue has in a field after the changes, in the order of
// offered, or false if they name something that isn't there. closed says what can't be
// given to an issue that doesn't have it.
func settleList[T listed](i *issue, field string, had, offered []T, closed func(T) bool) ([]T, bool) {
	before, chosen := map[int64]bool{}, map[int64]bool{}
	for _, t := range had {
		id, _ := t.Key()
		before[id], chosen[id] = true, true
	}
	for _, step := range i.listSteps {
		if step.field != field {
			continue
		}
		if step.verb == "set" {
			clear(chosen)
		}
		for _, ref := range step.named {
			n := slices.IndexFunc(offered, func(t T) bool {
				id, name := t.Key()
				if ref.id != "" {
					return ref.id == strconv.FormatInt(id, 10)
				}
				return strings.EqualFold(name, strings.TrimSpace(ref.name))
			})
			if n < 0 {
				return nil, false
			}
			id, _ := offered[n].Key()
			if step.verb != "remove" && !before[id] && closed(offered[n]) {
				return nil, false
			}
			chosen[id] = step.verb != "remove"
		}
	}
	var out []T
	for _, t := range offered {
		if id, _ := t.Key(); chosen[id] {
			out = append(out, t)
		}
	}
	return out, true
}

func removed(field string, t listed) Change {
	id, name := t.Key()
	return Change{Field: field, From: strconv.FormatInt(id, 10), FromText: name}
}

func added(field string, t listed) Change {
	id, name := t.Key()
	return Change{Field: field, To: strconv.FormatInt(id, 10), ToText: name}
}

// compareLists returns the IDs that a save takes away and adds, and the entries for the history.
func compareLists[T listed](field string, before, after []T) (gone, fresh []int64, changes []Change) {
	missing := func(from, in []T, change func(string, listed) Change) (ids []int64) {
		for _, t := range from {
			id, _ := t.Key()
			if !slices.ContainsFunc(in, func(o T) bool { other, _ := o.Key(); return other == id }) {
				ids, changes = append(ids, id), append(changes, change(field, t))
			}
		}
		return ids
	}
	gone = missing(before, after, removed)
	fresh = missing(after, before, added)
	return gone, fresh, changes
}

// recordReplaced writes into the history that the issues in had lost old. Those in
// moved got next instead, and the others had it already or got nothing.
func recordReplaced(ctx context.Context, tx pgx.Tx, u auth.User, field string, had, moved []int64, old, next listed) error {
	got := make(map[int64]bool, len(moved))
	for _, id := range moved {
		got[id] = true
	}
	lost := slices.DeleteFunc(had, func(id int64) bool { return got[id] })
	if len(lost) > 0 {
		if err := Touch(ctx, tx, u, lost, removed(field, old)); err != nil {
			return err
		}
	}
	if len(moved) == 0 {
		return nil
	}
	return Touch(ctx, tx, u, moved, removed(field, old), added(field, next))
}

func issueIDs(rows pgx.Rows, err error) ([]int64, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func idsOf(found []issue) []int64 {
	ids := make([]int64, len(found))
	for n, i := range found {
		ids[n] = i.id
	}
	return ids
}
