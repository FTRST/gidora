package server

import (
	"net/url"
	"testing"
)

const userPath = restPath + "/user"

// names returns the display names in an answer that is a list of people.
func (c *client) names(path string) string {
	c.site.t.Helper()
	got := c.want(200, "GET", restPath+path, "")
	return got.texts(got.body, "displayName")
}

func (s *site) deactivate(id string) {
	s.t.Helper()
	if _, err := s.db.Exec(s.t.Context(), "UPDATE users SET active = false WHERE account_id = $1", id); err != nil {
		s.t.Fatal(err)
	}
}

func TestGetUser(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	const byID = userPath + "?accountId="
	missing := mei.want(404, "GET", byID+"nobody", "").at("errorMessages", 0)

	got := mei.want(200, "GET", byID+s.ada, "")
	equal(t, "name", got.at("displayName"), "Ada Bello")
	equal(t, "email for a member", got.at("emailAddress"), nil)
	equal(t, "own email", mei.want(200, "GET", byID+s.mei, "").at("emailAddress"), "mei@example.com")
	equal(t, "email for an administrator", ada.want(200, "GET", byID+noamID, "").at("emailAddress"), "noam@example.com")

	equal(t, "email of the lead for a member", mei.want(200, "GET", restPath+"/project/DEMO", "").at("lead", "emailAddress"), nil)

	// Without a common project, people can't tell that the other exists.
	equal(t, "Noam for Mei", mei.want(404, "GET", byID+noamID, "").at("errorMessages", 0), missing)
	equal(t, "Mei for Noam", noam.want(404, "GET", byID+s.mei, "").at("errorMessages", 0), missing)
	noam.want(200, "GET", byID+noamID, "")

	// The groups are for the person and for administrators.
	groups := func(c *client, id string) any {
		return c.want(200, "GET", byID+id+"&expand=applicationRoles,groups", "").at("groups")
	}
	equal(t, "Ada's groups for Mei", groups(mei, s.ada), nil)
	equal(t, "groups without expand", ada.want(200, "GET", byID+s.ada, "").at("groups"), nil)
	own := reply{t, groups(ada, s.ada)}
	equal(t, "Ada's groups", own.texts(own.at("items"), "name"), "gidora-administrators, gidora-users")
	own = reply{t, groups(mei, s.mei)}
	equal(t, "Mei's groups", own.texts(own.at("items"), "name"), "gidora-users")

	mei.want(400, "GET", userPath, "")
	mei.want(400, "GET", userPath+"?username=ada", "")
	s.anonymous().want(401, "GET", byID+s.ada, "")

	// A project in the trash doesn't connect people.
	ada.want(204, "DELETE", restPath+"/project/DEMO", "")
	mei.want(404, "GET", byID+s.ada, "")
}

// An administrator sees every project, but shares only those they belong to.
func TestAdministratorOutsideTheProject(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	ada.want(201, "POST", restPath+"/project", `{"key":"DEMO","name":"Demo","leadAccountId":"`+s.mei+`"}`)
	mei.want(404, "GET", userPath+"?accountId="+s.ada, "")
	equal(t, "people for Mei", mei.names("/users/search"), "Mei Tanaka")

	const assignable = "/user/assignable/search?project=DEMO"
	equal(t, "assignable for Mei", mei.names(assignable), "Mei Tanaka")
	equal(t, "assignable for Ada", ada.names(assignable), "Mei Tanaka")
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	mei.want(400, "PUT", issuePath+"/DEMO-1/assignee", `{"accountId":"`+s.ada+`"}`)
	mei.want(204, "PUT", issuePath+"/DEMO-1/assignee", `{"accountId":"`+s.mei+`"}`)
}

func TestFindUsers(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	s.addUser("percent@example.com", "Percent 100%", false)
	const search = "/user/search?"
	for _, tt := range []struct {
		name  string
		c     *client
		query string
		want  string
	}{
		{"administrators find everyone", ada, "query=", "Ada Bello, Mei Tanaka, Noam Levy, Percent 100%"},
		{"members find members", mei, "query=", "Ada Bello, Mei Tanaka"},
		{"others find themselves", noam, "query=", "Noam Levy"},
		{"text in a name, any case", mei, "query=BELL", "Ada Bello"},
		{"a hidden person", mei, "query=Noam", ""},
		{"a hidden person by ID", mei, "accountId=" + noamID, ""},
		{"a person by ID", mei, "accountId=" + s.ada, "Ada Bello"},
		{"ID and text must both match", mei, "query=Mei&accountId=" + s.ada, ""},
		{"percent is not a wildcard", ada, "query=%25", "Percent 100%"},
		{"underscore is not a wildcard", ada, "query=_", ""},
		{"email for administrators", ada, "query=noam@example", "Noam Levy"},
		{"email for others", mei, "query=ada@example.com", ""},
		{"own email for others", mei, "query=mei@example.com", "Mei Tanaka"},
		{"second page", ada, "query=&startAt=1&maxResults=2", "Mei Tanaka, Noam Levy"},
		{"beyond the end", ada, "query=&startAt=9", ""},
	} {
		equal(t, tt.name, tt.c.names(search+tt.query), tt.want)
	}
	equal(t, "email in the results", mei.want(200, "GET", restPath+search+"query=Ada", "").at(0, "emailAddress"), nil)
	for _, query := range []string{"", "username=ada", "accountId=", "query=a&property=x", "query=a&startAt=-1", "query=a&maxResults=x"} {
		mei.want(400, "GET", restPath+search+query, "")
	}
	s.anonymous().want(401, "GET", restPath+search+"query=a", "")

	s.deactivate(noamID)
	equal(t, "search for someone inactive", ada.names(search+"query=Noam"), "")
	equal(t, "everyone, with inactive people", ada.names("/users/search"), "Ada Bello, Mei Tanaka, Noam Levy, Percent 100%")
	equal(t, "everyone Mei can see", mei.names("/users/search?maxResults=50"), "Ada Bello, Mei Tanaka")
	mei.want(400, "GET", restPath+"/users/search?startAt=x", "")
	s.anonymous().want(401, "GET", restPath+"/users/search", "")
}

func TestFindAssignableUsers(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	id := mei.want(201, "POST", issuePath, newIssueBody("One")).at("id").(string)
	const search = "/user/assignable/search?"
	for _, query := range []string{"project=DEMO", "issueKey=DEMO-1", "issueKey=" + id, "issueId=" + id} {
		equal(t, query, mei.names(search+query), "Ada Bello, Mei Tanaka")
		noam.want(404, "GET", restPath+search+query, "")
		s.anonymous().want(401, "GET", restPath+search+query, "")
	}
	hidden := noam.want(404, "GET", restPath+search+"project=DEMO", "").at("errorMessages", 0)
	equal(t, "answer for a missing project", noam.want(404, "GET", restPath+search+"project=NOTHERE", "").at("errorMessages", 0), hidden)
	equal(t, "by name", mei.names(search+"project=DEMO&query=mei"), "Mei Tanaka")
	equal(t, "by ID", mei.names(search+"project=DEMO&accountId="+s.ada), "Ada Bello")
	equal(t, "by email", mei.names(search+"project=DEMO&query=ada@example.com"), "")
	equal(t, "second page", mei.names(search+"project=DEMO&startAt=1&maxResults=1"), "Mei Tanaka")
	mei.want(400, "GET", restPath+search+"query=a", "")

	// The list and what an issue accepts agree.
	assign := func(status int, id string) {
		t.Helper()
		ada.want(status, "PUT", issuePath+"/DEMO-1/assignee", `{"accountId":"`+id+`"}`)
	}
	assign(400, noamID)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+noamID, "")
	equal(t, "with a new member", ada.names(search+"project=DEMO"), "Ada Bello, Mei Tanaka, Noam Levy")
	assign(204, noamID)
	s.deactivate(s.mei)
	equal(t, "without the inactive member", ada.names(search+"project=DEMO"), "Ada Bello, Noam Levy")
	assign(400, s.mei)

	ada.want(200, "PUT", restPath+"/project/DEMO", `{"key":"SHOP"}`)
	equal(t, "by the former key", noam.names(search+"project=DEMO"), "Ada Bello, Noam Levy")
}

func TestGroups(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, noamID := newIssueSite(t)
	const bulk, member, picker = restPath + "/group/bulk", restPath + "/group/member", restPath + "/groups/picker"

	page := mei.want(200, "GET", bulk, "")
	equal(t, "groups", page.texts(page.at("values"), "name"), "gidora-administrators, gidora-users")
	// Clients store this ID, so it must never change.
	const everyone = "b8b30fb4-69f9-4f8a-9425-ff97a5c96037"
	equal(t, "ID", page.at("values", 1, "groupId"), everyone)
	page = mei.want(200, "GET", bulk+"?groupId="+everyone+"&groupId=x&groupName=y", "")
	equal(t, "groups by ID", page.texts(page.at("values"), "name"), "gidora-users")
	page = mei.want(200, "GET", bulk+"?maxResults=1", "")
	equal(t, "isLast", page.at("isLast"), false)
	equal(t, "total", page.at("total"), 2.0)
	mei.want(400, "GET", bulk+"?startAt=-1", "")

	for query, want := range map[string]string{
		"":                                 "gidora-administrators, gidora-users",
		"query=users":                      "gidora-users",
		"query=USERS":                      "",
		"query=USERS&caseInsensitive=true": "gidora-users",
		"query=%25":                        "",
		"exclude=gidora-users":             "gidora-administrators",
		"excludeId=" + everyone:            "gidora-administrators",
		"maxResults=1":                     "gidora-administrators",
	} {
		got := mei.want(200, "GET", picker+"?"+query, "")
		equal(t, "picker with "+query, got.texts(got.at("groups"), "name"), want)
	}
	mei.want(400, "GET", picker+"?caseInsensitive=maybe", "")
	equal(t, "total found", mei.want(200, "GET", picker+"?maxResults=1", "").at("total"), 2.0)

	// Only administrators learn who is in a group.
	members := func(query string) string {
		got := ada.want(200, "GET", member+"?"+query, "")
		return got.texts(got.at("values"), "displayName")
	}
	refused := mei.want(403, "GET", member+"?groupId="+everyone, "").at("errorMessages", 0)
	equal(t, "answer for a missing group", mei.want(403, "GET", member+"?groupname=x", "").at("errorMessages", 0), refused)
	equal(t, "everyone", members("groupId="+everyone), "Ada Bello, Mei Tanaka, Noam Levy")
	equal(t, "administrators", members("groupname=gidora-administrators"), "Ada Bello")
	equal(t, "second page", members("groupname=gidora-users&startAt=1&maxResults=1"), "Mei Tanaka")
	ada.want(404, "GET", member+"?groupname=nothing", "")
	ada.want(404, "GET", member+"?groupname=gidora-administrators&groupId="+everyone, "")
	ada.want(400, "GET", member, "")
	s.deactivate(noamID)
	equal(t, "members without inactive people", members("groupId="+everyone+"&includeInactiveUsers=true"), "Ada Bello, Mei Tanaka")

	first := ada.want(200, "GET", member+"?groupname=gidora-users&maxResults=1", "")
	next, err := url.Parse(first.at("nextPage").(string))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "next page", members(next.RawQuery), "Mei Tanaka")
	for _, path := range []string{bulk, member, picker} {
		s.anonymous().want(401, "GET", path, "")
	}
}
