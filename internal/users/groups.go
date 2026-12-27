package users

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/notifications"
)

const maxGroupName = 255

type group struct {
	ID, Name string
	BuiltIn  bool
}

var missingGroup = httpapi.Fail(http.StatusNotFound, "The group was not found.")

func groupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxGroupName || strings.ContainsRune(name, 0) {
		return "", httpapi.Invalid(map[string]string{"name": "Use a name of 1 to 255 characters."})
	}
	return name, nil
}

// nameTaken explains a failure to save a name that another group has.
func nameTaken(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "groups_name" {
		return httpapi.Invalid(map[string]string{"name": "Another group has this name."})
	}
	return err
}

func manageGroups(u auth.User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return httpapi.Fail(http.StatusForbidden, "Only an administrator can manage groups.")
	}
	return nil
}

// chosenGroup finds the group that the groupId and groupname parameters name.
// lock can lock the row, which every change to a group must do: a change that
// depends on who is in the group then waits for it.
func chosenGroup(ctx context.Context, tx pgx.Tx, q url.Values, lock string) (g group, err error) {
	id, name := q.Get("groupId"), q.Get("groupname")
	if id == "" && name == "" {
		return g, httpapi.Fail(http.StatusBadRequest, "Send groupId or groupname.")
	}
	err = tx.QueryRow(ctx, `SELECT id::text, name, built_in IS NOT NULL FROM groups
		WHERE ($1 = '' OR id::text = $1) AND ($2 = '' OR name = $2)`+lock, id, name).Scan(&g.ID, &g.Name, &g.BuiltIn)
	if errors.Is(err, pgx.ErrNoRows) {
		return g, missingGroup
	}
	return g, err
}

// changeGroup runs a change by an administrator to a group that isn't built in.
func (s *Service) changeGroup(r *http.Request, u auth.User, q url.Values, change func(tx pgx.Tx, g group) error) error {
	if err := manageGroups(u); err != nil {
		return err
	}
	return pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(r.Context(), tx, u.AccountID, "api"); err != nil {
			return err
		}
		g, err := chosenGroup(r.Context(), tx, q, " FOR UPDATE")
		if err != nil {
			return err
		}
		if g.BuiltIn {
			return httpapi.Fail(http.StatusBadRequest, "This group is built in and cannot be changed.")
		}
		return change(tx, g)
	})
}

// changeMembers is changeGroup for who is in the group, which the identity
// provider decides if it manages the group.
func (s *Service) changeMembers(r *http.Request, u auth.User, change func(tx pgx.Tx, g group) error) error {
	return s.changeGroup(r, u, r.URL.Query(), func(tx pgx.Tx, g group) error {
		// Ask only now that the group is locked: it may just have been mapped.
		var managed bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT FROM provider_groups WHERE group_id::text = $1)", g.ID).Scan(&managed); err != nil {
			return err
		}
		if managed {
			return httpapi.Fail(http.StatusBadRequest, "The identity provider manages this group. Change who is in it there.")
		}
		return change(tx, g)
	})
}

func (s *Service) groupsOf(ctx context.Context, u auth.User) ([]api.GroupName, error) {
	rows, err := s.DB.Query(ctx, `SELECT g.id::text, g.name FROM groups g
		WHERE g.id IN (SELECT group_id FROM group_people WHERE account_id = $1) ORDER BY lower(g.name)`, u.AccountID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (g api.GroupName, err error) {
		return g, row.Scan(&g.GroupId, &g.Name)
	})
	if items == nil {
		items = []api.GroupName{}
	}
	return items, err
}

func (s *Service) userGroups(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id := r.URL.Query().Get("accountId")
	if id == "" {
		return httpapi.Fail(http.StatusBadRequest, "accountId is missing.")
	}
	if id != u.AccountID && !access.Administer.Allows(u.Administrator, nil) {
		return httpapi.Fail(http.StatusForbidden, "Only an administrator can list the groups of someone else.")
	}
	found, err := s.list(r.Context(), u, " AND u.account_id = $2", id)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return missingPerson
	}
	items, err := s.groupsOf(r.Context(), found[0])
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, items)
	return nil
}

// expands says whether the expand parameter has this name in its list.
func expands(q url.Values, name string) bool {
	return slices.Contains(strings.Split(strings.Join(q["expand"], ","), ","), name)
}

func (s *Service) groups(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	q := r.URL.Query()
	startAt, maxResults, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	ids, names := append([]string{}, q["groupId"]...), append([]string{}, q["groupName"]...)
	const matching = " FROM groups WHERE $1 OR id::text = ANY($2) OR name = ANY($3)"
	args := []any{!q.Has("groupId") && !q.Has("groupName"), ids, names}
	var total int64
	if err := s.DB.QueryRow(r.Context(), "SELECT count(*)"+matching, args...).Scan(&total); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), "SELECT id::text, name"+matching+" ORDER BY lower(name) LIMIT $4 OFFSET $5", append(args, maxResults, startAt)...)
	if err != nil {
		return err
	}
	values, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (g api.GroupDetails, err error) {
		return g, row.Scan(&g.GroupId, &g.Name)
	})
	if err != nil {
		return err
	}
	if values == nil {
		values = []api.GroupDetails{}
	}
	self, next, last := httpapi.PageLinks(r, s.Auth.Origin(r), startAt, maxResults, len(values), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanGroupDetails{
		Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &values,
	})
	return nil
}

func (s *Service) members(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return httpapi.Fail(http.StatusForbidden, "Only an administrator can list the members of a group.")
	}
	q := r.URL.Query()
	inactive, err := httpapi.Bool(q, "includeInactiveUsers")
	if err != nil {
		return err
	}
	startAt, maxResults, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	var g group
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) (err error) {
		g, err = chosenGroup(r.Context(), tx, q, "")
		return err
	})
	if err != nil {
		return err
	}
	const where = ` AND (u.account_id IN (SELECT account_id FROM group_people WHERE group_id::text = $2)
		OR $3 AND u.account_id IN (SELECT account_id FROM group_members WHERE group_id::text = $2))`
	var total int64
	if err := s.DB.QueryRow(r.Context(), "SELECT count(*)"+from+where, u.AccountID, g.ID, inactive).Scan(&total); err != nil {
		return err
	}
	found, err := s.list(r.Context(), u, where+" ORDER BY lower(u.display_name), u.account_id LIMIT $4 OFFSET $5", g.ID, inactive, maxResults, startAt)
	if err != nil {
		return err
	}
	origin := s.Auth.Origin(r)
	values := make([]api.UserDetails, len(found))
	for i, person := range found {
		p := person.API(origin, u)
		values[i] = api.UserDetails{
			Self: p.Self, AccountId: p.AccountId, AccountType: (*string)(p.AccountType), DisplayName: p.DisplayName,
			EmailAddress: p.EmailAddress, Active: p.Active, TimeZone: p.TimeZone,
		}
	}
	self, next, last := httpapi.PageLinks(r, origin, startAt, maxResults, len(values), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanUserDetails{
		Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &values,
	})
	return nil
}

func (s *Service) findGroups(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	q := r.URL.Query()
	_, maxResults, err := httpapi.Page(q, 20, 20)
	if err != nil {
		return err
	}
	anyCase, err := httpapi.Bool(q, "caseInsensitive")
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT id::text, name, count(*) OVER () FROM groups
		WHERE (strpos(name, $1) > 0 OR $2 AND strpos(lower(name), lower($1)) > 0)
			AND name <> ALL($3) AND id::text <> ALL($4)
		ORDER BY lower(name)`, q.Get("query"), anyCase, append([]string{}, q["exclude"]...), append([]string{}, q["excludeId"]...))
	if err != nil {
		return err
	}
	var total int32
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (g api.FoundGroup, err error) {
		return g, row.Scan(&g.GroupId, &g.Name, &total)
	})
	if err != nil {
		return err
	}
	shown := append([]api.FoundGroup{}, httpapi.Slice(found, 0, maxResults)...)
	httpapi.JSON(w, http.StatusOK, api.FoundGroups{Groups: &shown, Total: &total})
	return nil
}

// seesPlace is SQL for whether the member m of a group can see the project $2,
// and the issue $3 if there is one. $1 is the viewer.
var seesPlace = `m.account_id IN (SELECT project_viewers($2)) AND ($3::bigint = 0 OR EXISTS (SELECT 1 FROM issues i
	WHERE i.id = $3 AND ` + access.VisibleIssue("i", "$1") + " AND " + access.VisibleIssue("i", "m.account_id") + "))"

// findGroupsToMention lists the groups that a text in an issue or a project can
// mention, by a part of their name. It says which are too large to tell anyone,
// but not how many people are in a group, or who.
func (s *Service) findGroupsToMention(w http.ResponseWriter, r *http.Request, u auth.User) error {
	projectID, issueID, err := s.mentionPlace(r, u)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	_, maxResults, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT g.id::text, g.name, `+notifications.TooLarge(seesPlace)+`
		FROM `+notifications.Mentionable+`
		WHERE pg.project_id = $2 AND pg.project_id IN (SELECT visible_projects($1))
			AND strpos(lower(g.name), lower($4)) > 0
		ORDER BY lower(g.name), g.id LIMIT $5`, u.AccountID, projectID, issueID, q.Get("query"), maxResults)
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (g api.MentionableGroup, err error) {
		return g, row.Scan(&g.GroupId, &g.Name, &g.TooLarge)
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, append([]api.MentionableGroup{}, found...))
	return nil
}

func (s *Service) createGroup(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if err := manageGroups(u); err != nil {
		return err
	}
	in, err := httpapi.Read[struct {
		Name string `json:"name"`
	}](w, r)
	if err != nil {
		return err
	}
	name, err := groupName(in.Name)
	if err != nil {
		return err
	}
	g := group{Name: name}
	if err := pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(r.Context(), tx, u.AccountID, "api"); err != nil {
			return err
		}
		return tx.QueryRow(r.Context(), "INSERT INTO groups (name) VALUES ($1) RETURNING id::text", name).Scan(&g.ID)
	}); err != nil {
		return nameTaken(err)
	}
	httpapi.JSON(w, http.StatusCreated, g.api(s.Auth.Origin(r)))
	return nil
}

func (g group) api(origin string) api.Group {
	self := origin + "/rest/api/3/group?groupId=" + g.ID
	return api.Group{GroupId: &g.ID, Name: &g.Name, Self: &self}
}

func (s *Service) renameGroup(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.GroupChange](w, r)
	if err != nil {
		return err
	}
	err = s.changeGroup(r, u, url.Values{"groupId": {r.PathValue("groupId")}}, func(tx pgx.Tx, g group) error {
		name, err := groupName(in.Name)
		if err != nil {
			return err
		}
		_, err = tx.Exec(r.Context(), "UPDATE groups SET name = $2 WHERE id::text = $1", g.ID, name)
		return nameTaken(err)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) deleteGroup(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	return s.changeGroup(r, u, q, func(tx pgx.Tx, g group) error {
		// Comments limited to the group don't move to the other one, because its
		// members would see what wasn't written for them. Still notice a mistake.
		if swap := (url.Values{"groupId": {q.Get("swapGroupId")}, "groupname": {q.Get("swapGroup")}}); swap.Get("groupId")+swap.Get("groupname") != "" {
			other, err := chosenGroup(r.Context(), tx, swap, "")
			if err != nil {
				return err
			}
			if other.ID == g.ID {
				return httpapi.Fail(http.StatusBadRequest, "Choose another group to swap with.")
			}
		}
		// Without its name, a move could become open to more people.
		flows, err := access.WorkflowsNaming(r.Context(), tx, "groupIds", g.ID)
		if err != nil {
			return err
		}
		if len(flows) > 0 {
			return httpapi.Fail(http.StatusConflict, "First remove the group from the moves of these workflows: "+strings.Join(flows, ", ")+".")
		}
		// Its roles in projects and its permissions in schemes go with it. Comments
		// limited to it are left to their authors. Nobody is told that there are any.
		_, err = tx.Exec(r.Context(), "DELETE FROM groups WHERE id::text = $1", g.ID)
		return err
	})
}

func (s *Service) addToGroup(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[struct {
		AccountID string `json:"accountId"`
	}](w, r)
	if err != nil {
		return err
	}
	var out api.Group
	err = s.changeMembers(r, u, func(tx pgx.Tx, g group) error {
		if in.AccountID == "" {
			return httpapi.Fail(http.StatusBadRequest, "accountId is missing.")
		}
		done, err := tx.Exec(r.Context(), `INSERT INTO group_members (group_id, account_id)
			SELECT $1::uuid, account_id FROM users WHERE account_id = $2
			ON CONFLICT (group_id, account_id) DO UPDATE SET account_id = excluded.account_id`, g.ID, in.AccountID)
		if err == nil && done.RowsAffected() == 0 {
			return missingPerson
		}
		out = g.api(s.Auth.Origin(r))
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, out)
	return nil
}

func (s *Service) removeFromGroup(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id := r.URL.Query().Get("accountId")
	return s.changeMembers(r, u, func(tx pgx.Tx, g group) error {
		if id == "" {
			return httpapi.Fail(http.StatusBadRequest, "accountId is missing.")
		}
		done, err := tx.Exec(r.Context(), "DELETE FROM group_members WHERE group_id::text = $1 AND account_id = $2", g.ID, id)
		if err == nil && done.RowsAffected() == 0 {
			return missingPerson
		}
		return err
	})
}

// allGroups lists every group with what the page to manage them shows.
func (s *Service) allGroups(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if err := manageGroups(u); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT g.id::text, g.name, g.built_in IS NOT NULL,
			EXISTS (SELECT FROM provider_groups p WHERE p.group_id = g.id),
			(SELECT count(*) FROM group_people p WHERE p.group_id = g.id),
			(SELECT count(*) FROM project_groups p WHERE p.group_id = g.id AND p.project_id IN (SELECT visible_projects($1))),
			(SELECT count(DISTINCT scheme_id) FROM permission_grants p WHERE p.group_id = g.id) + (SELECT count(DISTINCT l.scheme_id) FROM security_members m JOIN security_levels l ON l.id=m.level_id WHERE m.group_id=g.id) + (SELECT count(DISTINCT scheme_id) FROM notification_lines l WHERE l.group_id = g.id)
		FROM groups g ORDER BY lower(g.name)`, u.AccountID)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (g api.ManagedGroup, err error) {
		return g, row.Scan(&g.GroupId, &g.Name, &g.BuiltIn, &g.Managed, &g.Members, &g.Projects, &g.Schemes)
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}
