package server

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

const usualColumns = "/rest/api/3/settings/columns"

// saveFilter creates a filter and returns its address and ID.
func (c *client) saveFilter(name, jql string) (path, id string) {
	c.site.t.Helper()
	id = c.want(200, "POST", filterPath, fmt.Sprintf(`{"name":%q,"jql":%q}`, name, jql)).at("id").(string)
	return filterPath + "/" + id, id
}

// shareWith adds an entry to a filter and returns the address of the entry.
func (c *client) shareWith(path, entry string) string {
	c.site.t.Helper()
	list := c.want(201, "POST", path+"/permission", entry).body.([]any)
	return fmt.Sprintf("%s/permission/%.0f", path, list[len(list)-1].(map[string]any)["id"])
}

func projectNumber(c *client, key string) string {
	c.site.t.Helper()
	return c.want(200, "GET", projectPath+"/"+key, "").at("id").(string)
}

const everyone = `{"type":"authenticated"}`

// Each kind of sharing gives access, and losing what it depends on ends it.
func TestSharedFilters(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	demo := projectNumber(ada, "DEMO")
	group := ada.want(201, "POST", groupPath, `{"name":"Support"}`).at("groupId").(string)
	path, id := mei.saveFilter("Bugs", "type = Bug")
	mei.want(200, "PUT", path, `{"name":"Bugs","description":"For Mondays"}`)

	sees := func(what string, c *client, yes bool) {
		t.Helper()
		status, count := 404, 0
		if yes {
			status, count = 200, 1
		}
		got := c.want(status, "GET", path, "")
		if yes {
			equal(t, what+": query", got.at("jql"), "type = Bug")
			equal(t, what+": description", got.at("description"), "For Mondays")
			equal(t, what+": owner", got.at("owner", "accountId"), s.mei)
		}
		c.want(status, "GET", path+"/permission", "")
		equal(t, what+": search", len(c.want(200, "GET", filterPath+"/search?id="+id, "").at("values").([]any)), count)
	}
	sees("private", noam, false)
	sees("private for an administrator", ada, false)
	s.anonymous().want(401, "GET", path+"/permission", "")

	entry := mei.shareWith(path, `{"type":"project","projectId":"`+demo+`"}`)
	sees("not in the project", noam, false)
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Viewer", "")
	sees("project", noam, true)
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	sees("project in the trash", noam, false)
	equal(t, "without a name", mei.want(200, "GET", entry, "").at("type"), "project-unknown")
	equal(t, "nothing else", len(mei.want(200, "GET", entry, "").body.(map[string]any)), 2)
	ada.want(200, "POST", "/rest/api/3/project/"+demo+"/restore", "")
	sees("restored project", noam, true)
	mei.want(204, "DELETE", entry, "")
	mei.want(404, "DELETE", entry, "")
	mei.want(404, "GET", entry, "")
	sees("entry removed", noam, false)

	entry = mei.shareWith(path, `{"type":"projectRole","projectId":"`+demo+`","projectRoleId":"2"}`)
	got := mei.want(200, "GET", entry, "")
	equal(t, "type of a role", got.at("type"), "project")
	equal(t, "role", got.at("role", "name"), "Member")
	sees("another role", noam, false)
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Member", "")
	sees("role", noam, true)
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Viewer", "")
	sees("role changed", noam, false)
	mei.want(204, "DELETE", entry, "")

	mei.shareWith(path, `{"type":"group","groupname":"Support","rights":1}`)
	sees("not in the group", noam, false)
	ada.want(201, "POST", groupUsers+group, person(noamID))
	sees("group", noam, true)
	ada.want(200, "DELETE", groupUsers+group+"&accountId="+noamID, "")
	sees("left the group", noam, false)
	ada.want(201, "POST", groupUsers+group, person(noamID))
	ada.want(200, "DELETE", groupPath+"?groupId="+group, "")
	sees("group deleted", noam, false)
	equal(t, "no entry left", len(mei.want(200, "GET", path+"/permission", "").body.([]any)), 0)

	mei.shareWith(path, everyone)
	sees("everyone", noam, true)
	sees("everyone, for an administrator", ada, true)
	s.anonymous().want(401, "GET", path, "")
	// Nobody answers for the filters of someone who left.
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"active":false}`)
	sees("owner deactivated", noam, false)
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"active":true}`)
	sees("owner active again", noam, true)
}

func TestReadersCannotChangeFilters(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, noamID := newIssueSite(t)
	path, id := mei.saveFilter("Bugs", "type = Bug")
	entry := mei.shareWith(path, everyone)
	mei.want(200, "PUT", path+"/columns", `{"columns":["duedate"]}`)
	for _, c := range []*client{noam, ada} {
		c.want(403, "PUT", path, `{"name":"Mine"}`)
		c.want(403, "DELETE", path, "")
		c.want(403, "PUT", path+"/columns", `{"columns":["status"]}`)
		c.want(403, "DELETE", path+"/columns", "")
		c.want(400, "POST", path+"/permission", everyone)
		c.want(404, "DELETE", entry, "")
		equal(t, "columns", c.want(200, "GET", path+"/columns", "").at(0, "value"), "duedate")
	}
	noam.want(403, "PUT", path+"/owner", `{"accountId":"`+noamID+`"}`)
	equal(t, "unchanged", noam.want(200, "GET", path, "").at("name"), "Bugs")

	// A hidden filter answers like a missing one.
	hidden, _ := mei.saveFilter("Hidden", "")
	for _, c := range []*client{noam, ada} {
		for _, request := range [][3]string{
			{"GET", "/permission", ""}, {"POST", "/permission", everyone}, {"GET", "/permission/1", ""}, {"DELETE", "/permission/1", ""},
			{"PUT", "/owner", `{"accountId":"` + noamID + `"}`}, {"PUT", "/favourite", ""}, {"DELETE", "/favourite", ""}, {"PUT", "", `{"name":"A"}`},
		} {
			equal(t, request[0]+request[1], fmt.Sprint(c.want(404, request[0], hidden+request[1], request[2]).body),
				fmt.Sprint(c.want(404, request[0], filterPath+"/999999"+request[1], request[2]).body))
		}
	}
	if noam.want(200, "GET", filterPath+"/search?id="+id, "").at("total") != 1.0 {
		t.Error("the shared filter is missing")
	}
}

// Whoever can't see something that a query names doesn't get the query, anywhere.
func TestQueryOfSharedFilter(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	mei.issues(1)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"HUSH","name":"Hush"}`)
	hush := ada.want(200, "GET", boardPath+"?projectKeyOrId=HUSH", "").at("values", 0, "id")
	ada.want(201, "POST", sprintPath, fmt.Sprintf(`{"name":"Hushweek","originBoardId":%v}`, hush))
	ada.want(201, "POST", issuePath, strings.Replace(newIssueBody("Hushed"), "DEMO", "HUSH", 1))
	secureDemo(ada, `{"name":"Hushlevel","members":[{"type":"user","parameter":"`+s.ada+`"}]}`)
	s.addUser("lea@example.com", "Hushperson", false)
	field := strings.TrimPrefix(addField(ada, "float"), "customfield_")
	path, id := ada.saveFilter("Mixed", "type = Task")
	ada.shareWith(path, everyone)
	mei.want(200, "PUT", path+"/favourite", "")

	answers := func(c *client) []any {
		t.Helper()
		return []any{
			c.want(200, "GET", path, "").body,
			c.want(200, "PUT", path+"/favourite", "").body,
			c.want(200, "GET", filterPath+"/favourite", "").at(0),
			c.want(200, "GET", filterPath+"/my?includeFavourites=true", "").at(0),
			c.want(200, "GET", filterPath+"/search?id="+id, "").at("values", 0),
		}
	}
	check := func(query string, readable bool) {
		t.Helper()
		ada.want(200, "PUT", path, fmt.Sprintf(`{"name":"Mixed","jql":%q}`, query))
		equal(t, "for the owner", ada.want(200, "GET", path, "").at("jql"), query)
		for i, answer := range answers(mei) {
			got, there := answer.(map[string]any)["jql"]
			if there != readable || readable && got != query {
				t.Errorf("%s: answer %d has the query %v", query, i, got)
			}
			if !readable && strings.Contains(strings.ToLower(fmt.Sprint(answer)), "hush") {
				t.Errorf("%s: answer %d says too much: %v", query, i, answer)
			}
		}
	}
	for _, query := range []string{
		"project = HUSH OR type = Task", "NOT (type = Task AND project IN (DEMO, HUSH))", "key = HUSH-1", "sprint = Hushweek", "level = Hushlevel",
		`assignee = "Hushperson"`, `reporter != "lea@example.com"`, "issue in linkedIssues(HUSH-1)", "assignee in membersOf(gidora-users)", "project = GONE",
	} {
		check(query, false)
	}
	for _, query := range []string{"", "project = DEMO AND assignee = currentUser()", `assignee = "Ada Bello" ORDER BY created`, "cf[" + field + "] > 3", "labels = new"} {
		check(query, true)
	}
	ada.want(200, "PUT", path, `{"name":"Mixed","jql":"cf[`+field+`] > 3"}`)
	ada.want(200, "POST", fieldPath+"/customfield_"+field+"/trash", "")
	equal(t, "field in the trash", mei.want(200, "GET", path, "").at("jql"), nil)

	// Several queries are looked up together, and each is judged alone.
	good, _ := ada.saveFilter("Good", "project = DEMO")
	bad, _ := ada.saveFilter("Bad", "project = HUSH")
	ada.shareWith(good, everyone)
	ada.shareWith(bad, everyone)
	list := mei.want(200, "GET", filterPath+"/search", "")
	equal(t, "names", list.texts(list.at("values"), "name"), "Bad, Good, Mixed")
	equal(t, "bad", list.at("values", 0, "jql"), nil)
	equal(t, "good", list.at("values", 1, "jql"), "project = DEMO")

	// A board copies only what the caller can read, with one message.
	board := func(filter string) string {
		return `{"name":"Copy","type":"kanban","filterId":` + strings.TrimPrefix(filter, filterPath+"/") + `,"location":{"type":"project","projectKeyOrId":"DEMO"}}`
	}
	ada.want(200, "POST", demoRoles+"/1", `{"user":["`+s.mei+`"]}`)
	equal(t, "hidden query", mei.want(400, "POST", boardPath, board(bad)).at("errors", "filterId"), mei.want(400, "POST", boardPath, board("999999")).at("errors", "filterId"))
	mei.want(201, "POST", boardPath, board(good))
	ada.want(200, "PUT", good, `{"name":"Good","jql":"type = Bug"}`)
	equal(t, "copied", mei.want(200, "GET", ownBoards, "").at("values", 1, "jql"), "project = DEMO")
}

// Neither the entries nor the search for them name a hidden project.
func TestSharesNameNothingHidden(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"HUSH","name":"Hush"}`)
	demo, hush := projectNumber(ada, "DEMO"), projectNumber(ada, "HUSH")
	path, _ := ada.saveFilter("Both", "")
	ada.shareWith(path, `{"type":"project","projectId":"`+demo+`"}`)
	hidden := ada.shareWith(path, `{"type":"projectRole","projectId":"`+hush+`","projectRoleId":"1"}`)
	equal(t, "for the owner", len(ada.want(200, "GET", path+"/permission", "").body.([]any)), 2)
	equal(t, "for a reader", len(mei.want(200, "GET", path+"/permission", "").body.([]any)), 1)
	equal(t, "in the filter", len(mei.want(200, "GET", path, "").at("sharePermissions").([]any)), 1)
	mei.want(404, "GET", hidden, "")
	total := func(c *client, query string) any {
		t.Helper()
		return c.want(200, "GET", filterPath+"/search?"+query, "").at("total")
	}
	equal(t, "by project", total(mei, "projectId="+demo), 1.0)
	equal(t, "by a hidden project", total(mei, "projectId="+hush), 0.0)
	equal(t, "by a hidden project, for the owner", total(ada, "projectId="+hush), 1.0)
	equal(t, "for someone else", total(noam, "projectId="+demo), 0.0)
	mei.want(400, "GET", filterPath+"/search?projectId=x", "")

	// Sharing with a hidden project fails like with a missing one.
	own, _ := mei.saveFilter("Mine", "")
	entry := func(id string) string { return `{"type":"project","projectId":"` + id + `"}` }
	equal(t, "hidden project", fmt.Sprint(mei.want(400, "POST", own+"/permission", entry(hush)).body), fmt.Sprint(mei.want(400, "POST", own+"/permission", entry("999999")).body))

	group := ada.want(201, "POST", groupPath, `{"name":"Support"}`).at("groupId").(string)
	mei.shareWith(own, `{"type":"group","groupId":"`+group+`"}`)
	for query, want := range map[string]float64{"groupId=" + group: 1, "groupname=Support": 1, "groupname=support": 0, "groupId=x": 0, "accountId=" + mei.site.mei: 1, "owner=mei+tanaka": 1} {
		equal(t, query, total(mei, query), want)
	}
	equal(t, "shared last", mei.want(200, "GET", filterPath+"/search?orderBy=-is_shared", "").at("total"), 2.0)
}

func TestBadShares(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	demo := projectNumber(ada, "DEMO")
	path, _ := mei.saveFilter("Bugs", "type = Bug")
	for _, bad := range []string{
		`{}`, `{"type":"global"}`, `{"type":"user","accountId":"` + mei.site.mei + `"}`, `{"type":"project-unknown"}`, `{"type":"project"}`,
		`{"type":"project","projectId":"DEMO"}`, `{"type":"projectRole","projectId":"` + demo + `"}`, `{"type":"projectRole","projectRoleId":"2"}`,
		`{"type":"project","projectId":"` + demo + `","projectRoleId":"99"}`, `{"type":"group"}`, `{"type":"group","groupId":"x"}`, `{"type":"group","groupname":"None"}`,
		`{"type":"authenticated","rights":3}`, `[]`, `{`,
	} {
		mei.want(400, "POST", path+"/permission", bad)
	}
	equal(t, "still private", len(mei.want(200, "GET", path+"/permission", "").body.([]any)), 0)

	// Everyone replaces the rest and must go before others come.
	mei.shareWith(path, `{"type":"project","projectId":"`+demo+`"}`)
	equal(t, "twice", len(mei.want(201, "POST", path+"/permission", `{"type":"project","projectId":"`+demo+`"}`).body.([]any)), 1)
	entry := mei.shareWith(path, everyone)
	list := mei.want(200, "GET", path+"/permission", "")
	equal(t, "only everyone", list.texts(list.body, "type"), "loggedin")
	mei.want(400, "POST", path+"/permission", `{"type":"project","projectId":"`+demo+`"}`)
	mei.want(204, "DELETE", entry, "")

	// With the filter itself. What an answer said can be sent back.
	role := `{"type":"projectRole","project":{"id":"` + demo + `"},"role":{"id":2}}`
	saved := mei.want(200, "PUT", path, `{"name":"Bugs","sharePermissions":[`+role+`,{"type":"group","group":{"name":"gidora-administrators"}}]}`)
	equal(t, "saved", len(saved.at("sharePermissions").([]any)), 2)
	id := saved.at("sharePermissions", 0, "id")
	back := fmt.Sprintf(`{"name":"Bugs","sharePermissions":[{"id":%v,"type":%q,"project":{"id":%q},"role":{"id":%v}}]}`,
		id, saved.at("sharePermissions", 0, "type"), saved.at("sharePermissions", 0, "project", "id"), saved.at("sharePermissions", 0, "role", "id"))
	saved = mei.want(200, "PUT", path, back)
	equal(t, "one left", len(saved.at("sharePermissions").([]any)), 1)
	equal(t, "still a role", saved.at("sharePermissions", 0, "role", "name"), "Member")
	equal(t, "same entry", saved.at("sharePermissions", 0, "id"), id)
	mei.want(400, "PUT", path, `{"name":"Bugs","sharePermissions":[`+role+`,{"type":"loggedin"}]}`)
	equal(t, "kept without a list", len(mei.want(200, "PUT", path, `{"name":"Bugs"}`).at("sharePermissions").([]any)), 1)
	equal(t, "private again", len(mei.want(200, "PUT", path, `{"name":"Bugs","sharePermissions":[]}`).at("sharePermissions").([]any)), 0)
}

func TestDefaultShareScope(t *testing.T) {
	t.Parallel()
	_, _, mei, noam, _ := newIssueSite(t)
	const scope = filterPath + "/defaultShareScope"
	equal(t, "at first", mei.want(200, "GET", scope, "").at("scope"), "PRIVATE")
	for _, bad := range []string{`{}`, `{"scope":"everyone"}`} {
		mei.want(400, "PUT", scope, bad)
	}
	equal(t, "global", mei.want(200, "PUT", scope, `{"scope":"GLOBAL"}`).at("scope"), "AUTHENTICATED")
	equal(t, "stored", mei.want(200, "GET", scope, "").at("scope"), "AUTHENTICATED")
	equal(t, "of each person", noam.want(200, "GET", scope, "").at("scope"), "PRIVATE")
	mei.saveFilter("Open", "")
	mei.want(200, "POST", filterPath, `{"name":"Closed","sharePermissions":[]}`)
	list := noam.want(200, "GET", filterPath+"/search", "")
	equal(t, "shared by default", list.texts(list.at("values"), "name"), "Open")
	mei.want(200, "PUT", scope, `{"scope":"PRIVATE"}`)
	path, _ := mei.saveFilter("Mine", "")
	noam.want(404, "GET", path, "")
}

func TestFavouriteSharedFilters(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	path, _ := mei.saveFilter("Bugs", "")
	entry := mei.shareWith(path, everyone)
	names := func(c *client, list string) any {
		t.Helper()
		got := c.want(200, "GET", filterPath+list, "")
		return got.texts(got.body, "name")
	}
	starred := noam.want(200, "PUT", path+"/favourite", "")
	equal(t, "star", starred.at("favourite"), true)
	equal(t, "own star", starred.at("favouritedCount"), 1.0)
	noam.want(200, "PUT", path+"/favourite", "")
	ada.want(200, "PUT", path+"/favourite", "")
	// The number would tell the owner about people they may not know.
	mine := mei.want(200, "GET", path, "")
	equal(t, "of the owner", mine.at("favourite"), false)
	equal(t, "count for the owner", mine.at("favouritedCount"), 0.0)
	equal(t, "favourites", names(noam, "/favourite"), "Bugs")
	equal(t, "my own", names(noam, "/my"), "")
	equal(t, "with favourites", names(noam, "/my?includeFavourites=true"), "Bugs")
	noam.want(400, "GET", filterPath+"/my?includeFavourites=x", "")

	mei.want(204, "DELETE", entry, "")
	equal(t, "without access", names(noam, "/favourite"), "")
	equal(t, "nor among my own", names(noam, "/my?includeFavourites=true"), "")
	noam.want(404, "DELETE", path+"/favourite", "")
	mei.shareWith(path, everyone)
	equal(t, "back with the access", names(noam, "/favourite"), "Bugs")
	equal(t, "removed", noam.want(200, "DELETE", path+"/favourite", "").at("favourite"), false)
	equal(t, "of someone else", names(ada, "/favourite"), "Bugs")
	mei.want(204, "DELETE", path, "")
	equal(t, "deleted", names(ada, "/favourite"), "")
}

func TestGiveFilter(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	owner := func(id string) string { return `{"accountId":"` + id + `"}` }
	path, id := mei.saveFilter("Bugs", "type = Bug")
	mei.want(404, "PUT", path+"/owner", owner("nobody"))
	// Mei doesn't know Noam yet.
	equal(t, "hidden person", fmt.Sprint(mei.want(404, "PUT", path+"/owner", owner(noamID)).body), fmt.Sprint(mei.want(404, "PUT", path+"/owner", owner("nobody")).body))
	mei.want(400, "PUT", path+"/owner", `{`)
	ada.want(204, "PUT", demoMembers+"/"+noamID, "")
	mei.want(204, "PUT", path+"/owner", owner(s.mei))
	mei.want(204, "PUT", path+"/owner", owner(noamID))
	mei.want(404, "GET", path, "")
	equal(t, "new owner", noam.want(200, "GET", path, "").at("jql"), "type = Bug")

	// Administrators can list and give shared filters, not private ones.
	all := filterPath + "/search?overrideSharePermissions=true&id=" + id
	equal(t, "private", ada.want(200, "GET", all, "").at("total"), 0.0)
	ada.want(404, "PUT", path+"/owner", owner(s.mei))
	noam.want(200, "PUT", path, `{"name":"Bugs","description":"Secret plan"}`)
	noam.shareWith(path, `{"type":"group","groupname":"gidora-users"}`)
	other, _ := noam.saveFilter("Other", "")
	group := ada.want(201, "POST", groupPath, `{"name":"Support"}`).at("groupId").(string)
	noam.shareWith(other, `{"type":"group","groupId":"`+group+`"}`)
	ada.want(404, "GET", other, "")
	ada.want(204, "PUT", peoplePath+"/"+noamID, `{"active":false}`)
	got := ada.want(200, "GET", all, "").at("values", 0).(map[string]any)
	equal(t, "owner", got["owner"].(map[string]any)["accountId"], noamID)
	equal(t, "shared with", len(got["sharePermissions"].([]any)), 1)
	for _, key := range []string{"jql", "description"} {
		if _, there := got[key]; there {
			t.Errorf("an administrator sees %s", key)
		}
	}
	ada.want(400, "GET", all+"&orderBy=description", "")
	equal(t, "ignored for others", mei.want(200, "GET", all, "").at("total"), 0.0)
	mei.want(404, "PUT", path+"/owner", owner(s.mei))
	ada.want(404, "PUT", path+"/owner", owner(noamID)) // deactivated

	mei.saveFilter("bugs", "")
	equal(t, "same name", ada.want(400, "PUT", path+"/owner", owner(s.mei)).at("errors", "name") != nil, true)
	ada.want(204, "PUT", path+"/owner", owner(s.ada))
	equal(t, "still shared", mei.want(200, "GET", path, "").at("owner", "accountId"), s.ada)

	// The new owner gets the text, so an administrator can't hand over what they may not know.
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"HUSH","name":"Hush"}`)
	secret, _ := ada.saveFilter("Secret", "project = HUSH")
	ada.shareWith(secret, everyone)
	lea := s.addUser("lea@example.com", "Lea Adler", true)
	boss := s.signIn("lea@example.com")
	equal(t, "names something hidden", boss.want(400, "PUT", secret+"/owner", owner(s.mei)).at("errors", "accountId") != nil, true)
	boss.want(204, "PUT", secret+"/owner", owner(lea))
	boss.want(403, "PUT", path, `{"name":"Mine"}`)
}

func TestGiveFiltersAtTheLimit(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada := s.signIn("ada@example.com")
	if _, err := s.db.Exec(t.Context(), "INSERT INTO filters(owner,name) SELECT $1,n::text FROM generate_series(1,499) n", s.mei); err != nil {
		t.Fatal(err)
	}
	statuses := make(chan int, 2)
	for _, name := range []string{"A", "B"} {
		path, _ := ada.saveFilter(name, "")
		go func() {
			status, err := ada.send("PUT", path+"/owner", person(s.mei))
			if err != nil {
				t.Error(err)
			}
			statuses <- status
		}()
	}
	a, b := <-statuses, <-statuses
	if min(a, b) != 204 || max(a, b) != 400 {
		t.Fatalf("got %d and %d", a, b)
	}
}

func TestDefaultColumns(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	field := addField(ada, "float")
	read := func() string {
		t.Helper()
		list := mei.want(200, "GET", usualColumns, "")
		return list.texts(list.body, "value")
	}
	const usual = "issuetype, issuekey, summary, status, priority, assignee, updated"
	s.anonymous().want(401, "GET", usualColumns, "")
	equal(t, "at first", read(), usual)
	mei.want(403, "PUT", usualColumns, `{"columns":["status"]}`)
	ada.want(200, "PUT", usualColumns, `{"columns":["issuekey","duedate",`+fmt.Sprintf("%q", field)+`]}`)
	equal(t, "chosen", read(), "issuekey, duedate, "+field)
	ada.want(404, "PUT", usualColumns, `{"columns":["nothing"]}`)
	for _, bad := range []string{`{"columns":["status","status"]}`, `{"columns":"status"}`, `{`} {
		ada.want(400, "PUT", usualColumns, bad)
	}
	ada.want(200, "POST", fieldPath+"/"+field+"/trash", "")
	equal(t, "field in the trash", read(), "issuekey, duedate")

	// The published description shows a form.
	ada.header.Set("Content-Type", "application/x-www-form-urlencoded")
	ada.want(200, "PUT", usualColumns, url.Values{"columns": {"summary", "description"}}.Encode())
	equal(t, "form", read(), "summary, description")
	ada.want(400, "PUT", usualColumns, "columns=%zz")
	ada.want(200, "PUT", usualColumns, "")
	equal(t, "none", read(), usual)
	ada.header.Del("Content-Type")
	ada.want(200, "PUT", usualColumns, "--gidora\r\nContent-Disposition: form-data; name=\"columns\"\r\n\r\nlabels\r\n--gidora--\r\n")
	equal(t, "form with parts", read(), "labels")
	ada.want(200, "PUT", usualColumns, `{"columns":[]}`)
	equal(t, "back to the usual", read(), usual)
}
