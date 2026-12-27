package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
)

// scimGroup is a group at the provider. provider_groups says what it means here.
type scimGroup struct {
	id, name, externalID string
	members              map[string]bool
	created, updated     time.Time
}

const scimGroupsFrom = " FROM scim_groups g WHERE g.provider = $1"

var scimGroupColumns = map[string]string{
	"id":          "g.id::text = ?",
	"displayname": "g.name = ?",
	"externalid":  "g.external_id = ?",
	"members":     "EXISTS (SELECT FROM scim_group_members m WHERE m.group_id = g.id AND m.account_id = ?)",
}

func pageOf(start, count int, order string) string {
	return fmt.Sprintf(" ORDER BY %s LIMIT %d OFFSET %d", order, count, start-1)
}

func (c *scimCaller) groups(ctx context.Context, db querier, where string, args ...any) ([]*scimGroup, error) {
	rows, err := db.Query(ctx, "SELECT g.id::text, g.name, coalesce(g.external_id, ''), g.created_at, g.updated_at"+scimGroupsFrom+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (*scimGroup, error) {
		var g scimGroup
		return &g, row.Scan(&g.id, &g.name, &g.externalID, &g.created, &g.updated)
	})
}

func (c *scimCaller) group(ctx context.Context, db querier, id string) (*scimGroup, error) {
	found, err := c.groups(ctx, db, " AND g.id::text = $2", c.provider, id)
	if err == nil && len(found) == 0 {
		return nil, errScimMissing
	}
	if err != nil {
		return nil, err
	}
	return found[0], nil
}

// groupResources describes groups. The members of all of them come from one query,
// or from none if the request doesn't want them.
func (c *scimCaller) groupResources(r *http.Request, db querier, groups ...*scimGroup) ([]map[string]any, error) {
	out, places, ids := make([]map[string]any, len(groups)), map[string]int{}, []string{}
	for i, g := range groups {
		out[i] = map[string]any{
			"schemas": []string{scimSchemas + "Group"}, "id": g.id, "displayName": g.name, "members": []any{},
			"meta": c.meta("Group", g.id, g.created, g.updated),
		}
		if g.externalID != "" {
			out[i]["externalId"] = g.externalID
		}
		places[g.id] = i
		ids = append(ids, g.id)
		if _, wanted := chosenAttributes(r, out[i])["members"]; !wanted {
			ids = ids[:0]
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := db.Query(r.Context(), `SELECT m.group_id::text, u.account_id, u.display_name FROM scim_group_members m JOIN users u USING (account_id)
		WHERE m.group_id = ANY($1::uuid[]) ORDER BY u.account_id`, ids)
	if err != nil {
		return nil, err
	}
	var group, id, name string
	_, err = pgx.ForEachRow(rows, []any{&group, &id, &name}, func() error {
		g := out[places[group]]
		g["members"] = append(g["members"].([]any), map[string]any{"value": id, "display": name, "type": "User", "$ref": c.base + "/Users/" + id})
		return nil
	})
	return out, err
}

func listScimGroups(w http.ResponseWriter, r *http.Request, c *scimCaller) error {
	ctx, q, db := r.Context(), r.URL.Query(), c.accounts.DB
	start, count, err := scimPage(q, maxScimGroups)
	if err != nil {
		return err
	}
	where, args, err := scimFilter(q.Get("filter"), "Group", scimGroupColumns, []any{c.provider})
	if err != nil {
		return err
	}
	var total int
	if err := db.QueryRow(ctx, "SELECT count(*)"+scimGroupsFrom+where, args...).Scan(&total); err != nil {
		return err
	}
	found, err := c.groups(ctx, db, where+pageOf(start, count, "g.created_at, g.id"), args...)
	if err != nil {
		return err
	}
	out, err := c.groupResources(r, db, found...)
	if err != nil {
		return err
	}
	scimList(w, r, start, total, out)
	return nil
}

func (c *scimCaller) answerGroup(w http.ResponseWriter, r *http.Request, status int, id string) error {
	g, err := c.group(r.Context(), c.accounts.DB, id)
	if err != nil {
		return err
	}
	out, err := c.groupResources(r, c.accounts.DB, g)
	if err != nil {
		return err
	}
	if status == http.StatusCreated {
		w.Header().Set("Location", c.base+"/Groups/"+id)
	}
	scimJSON(w, status, out[0])
	return nil
}

func getScimGroup(w http.ResponseWriter, r *http.Request, c *scimCaller) error {
	return c.answerGroup(w, r, http.StatusOK, r.PathValue("id"))
}

var scimMemberFilter = regexp.MustCompile(`(?i)^\s*value\s+eq\s+("(?:[^"\\]|\\.)*")\s*$`)

func (g *scimGroup) set(op string, t scimTarget, value json.RawMessage) (err error) {
	switch t.attr {
	case "displayname", "externalid":
		if t.filter != "" || t.sub != "" {
			return errScimPath
		}
		if t.attr == "externalid" {
			if op == "remove" {
				value = nil
			}
			g.externalID, err = scimText(value)
			return err
		}
		if op == "remove" {
			return errScimReadOnly
		}
		// Not trimmed: a mapping compares names exactly.
		var name *string
		if json.Unmarshal(value, &name) != nil || name == nil || !validProviderGroup(*name) {
			return errScimValue
		}
		g.name = *name
	case "members":
		return g.setMembers(op, t, value)
	}
	return nil
}

func (g *scimGroup) setMembers(op string, t scimTarget, value json.RawMessage) error {
	if t.filter != "" {
		m := scimMemberFilter.FindStringSubmatch(t.filter)
		var id string
		if m == nil || json.Unmarshal([]byte(m[1]), &id) != nil {
			return errScimFilter
		}
		if op != "remove" || t.sub != "" {
			return errScimPath
		}
		delete(g.members, id)
		return nil
	}
	if t.sub != "" {
		return errScimPath
	}
	// Removing without a value means everyone.
	if op == "replace" || op == "remove" && value == nil {
		g.members = map[string]bool{}
	}
	sent, err := oneOrMore[struct{ Value string }](value)
	if err != nil {
		return err
	}
	for _, m := range sent {
		if m.Value == "" {
			return errScimValue
		}
		if op == "remove" {
			delete(g.members, m.Value)
		} else {
			g.members[m.Value] = true
		}
	}
	return nil
}

func createScimGroup(w http.ResponseWriter, r *http.Request, c *scimCaller) error {
	changes, err := scimChanges(w, r, maxScimGroupBody)
	if err != nil {
		return err
	}
	g := &scimGroup{members: map[string]bool{}}
	if err := applySCIM("Group", changes, g.set); err != nil {
		return err
	}
	if g.name == "" {
		return errScimValue
	}
	ctx := r.Context()
	err = c.write(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "INSERT INTO scim_groups (provider, name) VALUES ($1, $2) RETURNING id::text", c.provider, g.name).Scan(&g.id); err != nil {
			return err
		}
		return c.saveGroup(ctx, tx, g, g.name)
	})
	if err != nil {
		return err
	}
	return c.answerGroup(w, r, http.StatusCreated, g.id)
}

func changeScimGroup(w http.ResponseWriter, r *http.Request, c *scimCaller) error {
	changes, err := scimChanges(w, r, maxScimGroupBody)
	if err != nil {
		return err
	}
	ctx, id := r.Context(), r.PathValue("id")
	err = c.write(ctx, func(tx pgx.Tx) error {
		g, err := c.group(ctx, tx, id)
		if err != nil {
			return err
		}
		old := g.name
		if r.Method == http.MethodPut {
			g.name, g.members = "", map[string]bool{}
		} else if g.members, err = groupMembers(ctx, tx, id); err != nil {
			return err
		}
		if err := applySCIM("Group", changes, g.set); err != nil {
			return err
		}
		if g.name == "" {
			return errScimValue
		}
		return c.saveGroup(ctx, tx, g, old)
	})
	if err != nil {
		return err
	}
	// The standard lets the answer to PATCH be empty, which spares sending everyone.
	if r.Method == http.MethodPatch && !r.URL.Query().Has("attributes") {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	return c.answerGroup(w, r, http.StatusOK, id)
}

func groupMembers(ctx context.Context, tx pgx.Tx, id string) (map[string]bool, error) {
	rows, err := tx.Query(ctx, "SELECT account_id FROM scim_group_members WHERE group_id::text = $1", id)
	if err != nil {
		return nil, err
	}
	all := map[string]bool{}
	var member string
	_, err = pgx.ForEachRow(rows, []any{&member}, func() error { all[member] = true; return nil })
	return all, err
}

// saveGroup writes the group and lets it count at once. old is its name before.
func (c *scimCaller) saveGroup(ctx context.Context, tx pgx.Tx, g *scimGroup, old string) error {
	before, err := groupMembers(ctx, tx, g.id)
	if err != nil {
		return err
	}
	added, removed := []string{}, []string{}
	for id := range g.members {
		if !before[id] {
			added = append(added, id)
		}
	}
	for id := range before {
		if !g.members[id] {
			removed = append(removed, id)
		}
	}
	if _, err := tx.Exec(ctx, "UPDATE scim_groups SET name = $2, external_id = nullif($3, ''), updated_at = now() WHERE id::text = $1", g.id, g.name, g.externalID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM scim_group_members WHERE group_id::text = $1 AND account_id = ANY($2)", g.id, removed); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO scim_group_members (group_id, account_id)
		SELECT $1::uuid, account_id FROM scim_users WHERE account_id = ANY($2) AND provider = $3 AND NOT deleted`, g.id, added, c.provider)
	if err != nil {
		return err
	}
	if int(tag.RowsAffected()) != len(added) {
		return invalidSCIM("invalidValue", "A member is not a user of this provider.")
	}
	if len(added)+len(removed) == 0 && g.name == old {
		return nil
	}
	return c.syncGroups(ctx, tx, c.provider, []string{old, g.name})
}

func deleteScimGroup(w http.ResponseWriter, r *http.Request, c *scimCaller) error {
	ctx, id := r.Context(), r.PathValue("id")
	err := c.write(ctx, func(tx pgx.Tx) error {
		g, err := c.group(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM scim_groups WHERE id::text = $1", id); err != nil {
			return err
		}
		return c.syncGroups(ctx, tx, c.provider, []string{g.name})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
