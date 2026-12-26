package users

import (
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// group is a built-in group. Clients store the IDs, so never change one.
type group struct {
	id, name string
	// members is the condition for its members in a query for people. Nobody
	// who is inactive is in a group.
	members string
}

var (
	everyone       = group{"b8b30fb4-69f9-4f8a-9425-ff97a5c96037", "gidora-users", " AND u.active"}
	administrators = group{"15cb3cfd-5cbb-4ae0-ad4c-5920fad16c30", "gidora-administrators", " AND u.active AND u.administrator"}
	// In the order of their names.
	allGroups = []group{administrators, everyone}
)

// groupsOf must agree with the members of each group.
func groupsOf(u auth.User) *api.SimpleListWrapperGroupName {
	items := []api.GroupName{}
	if u.Active && u.Administrator {
		items = append(items, api.GroupName{GroupId: &administrators.id, Name: &administrators.name})
	}
	if u.Active {
		items = append(items, api.GroupName{GroupId: &everyone.id, Name: &everyone.name})
	}
	size := int32(len(items))
	return &api.SimpleListWrapperGroupName{Size: &size, Items: &items}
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
	found := []api.GroupDetails{}
	for _, g := range allGroups {
		if !q.Has("groupId") && !q.Has("groupName") || slices.Contains(q["groupId"], g.id) || slices.Contains(q["groupName"], g.name) {
			found = append(found, api.GroupDetails{GroupId: &g.id, Name: &g.name})
		}
	}
	values, total := httpapi.Slice(found, startAt, maxResults), int64(len(found))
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
	id, name := q.Get("groupId"), q.Get("groupname")
	if id == "" && name == "" {
		return httpapi.Fail(http.StatusBadRequest, "Send groupId or groupname.")
	}
	at := slices.IndexFunc(allGroups, func(g group) bool { return (id == "" || g.id == id) && (name == "" || g.name == name) })
	if at < 0 {
		return httpapi.Fail(http.StatusNotFound, "The group was not found.")
	}
	startAt, maxResults, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	where := allGroups[at].members
	var total int64
	if err := s.DB.QueryRow(r.Context(), "SELECT count(*)"+from+where, u.AccountID).Scan(&total); err != nil {
		return err
	}
	found, err := s.list(r.Context(), u, where+" ORDER BY lower(u.display_name), u.account_id LIMIT $2 OFFSET $3", maxResults, startAt)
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
	query := q.Get("query")
	if anyCase {
		query = strings.ToLower(query) // the names have no capitals
	}
	found := []api.FoundGroup{}
	for _, g := range allGroups {
		if strings.Contains(g.name, query) && !slices.Contains(q["exclude"], g.name) && !slices.Contains(q["excludeId"], g.id) {
			found = append(found, api.FoundGroup{GroupId: &g.id, Name: &g.name})
		}
	}
	shown, total := httpapi.Slice(found, 0, maxResults), int32(len(found))
	httpapi.JSON(w, http.StatusOK, api.FoundGroups{Groups: &shown, Total: &total})
	return nil
}
