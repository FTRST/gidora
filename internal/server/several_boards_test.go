package server

import (
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"
)

const (
	ownBoards = "/rest/gidora/1/project/DEMO/boards"
	ownBoard  = "/rest/gidora/1/board/"
)

// addBoard creates a board with this filter and returns its ID.
func (c *client) addBoard(name, jql string) string {
	c.site.t.Helper()
	return fmt.Sprint(c.want(201, "POST", ownBoards, fmt.Sprintf(`{"name":%q,"jql":%q}`, name, jql)).at("id"))
}

func cardsOf(board string) string { return "/rest/software/1.0/board/" + board + "/issue" }

func TestBoardManagement(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	first := fmt.Sprint(ada.planner().id)
	bugs := ada.addBoard("  Bugs ", " type = Bug ")
	list := ada.want(200, "GET", ownBoards, "")
	equal(t, "names", list.texts(list.at("values"), "name"), "Demo, Bugs")
	equal(t, "no filter", list.at("values", 0, "jql"), "")
	equal(t, "filter", list.at("values", 1, "jql"), "type = Bug")

	requests := []struct{ method, path, body string }{
		{"GET", ownBoards, ""},
		{"POST", ownBoards, `{"name":"Mine"}`},
		{"PUT", ownBoard + bugs, `{"name":"Mine"}`},
		{"DELETE", boardPath + "/" + bugs, ""},
		{"PUT", limitsPath + "?boardId=" + bugs, `{"columns":[]}`},
	}
	for _, r := range requests {
		s.anonymous().want(401, r.method, r.path, r.body)
		mei.want(403, r.method, r.path, r.body)
		hidden := noam.want(404, r.method, r.path, r.body)
		absent := noam.want(404, r.method, strings.NewReplacer("DEMO", "NONE", "/"+bugs, "/999999").Replace(r.path), r.body)
		equal(t, r.method+" "+r.path, hidden.at("errorMessages", 0), absent.at("errorMessages", 0))
	}
	// The text of the filter can name what a member doesn't know.
	for _, path := range []string{boardPath, boardPath + "/" + bugs, boardPath + "/" + bugs + "/configuration", limitsPath + "?boardId=" + bugs} {
		if got := fmt.Sprint(mei.want(200, "GET", path, "").body); strings.Contains(got, "type = Bug") {
			t.Errorf("%s shows the query to a member: %s", path, got)
		}
	}
	for _, name := range []string{"", " ", "a\nb", "a\x00", strings.Repeat("é", 255)} {
		body := fmt.Sprintf(`{"name":%s}`, quoteJSON(name))
		equal(t, name, ada.want(400, "POST", ownBoards, body).at("errors", "name") != nil, true)
		ada.want(400, "PUT", ownBoard+bugs, body)
	}
	ada.want(200, "PUT", ownBoard+bugs, `{"name":"`+strings.Repeat("é", 254)+`"}`)
	ada.want(200, "PUT", ownBoard+bugs, `{"name":"Demo"}`) // names can repeat
	equal(t, "the filter stays", ada.want(200, "PUT", ownBoard+bugs, `{"name":"Bugs"}`).at("jql"), "type = Bug")
	equal(t, "the name stays", ada.want(200, "PUT", ownBoard+bugs, `{"jql":""}`).at("name"), "Bugs")
	equal(t, "an unknown board", ada.want(404, "PUT", ownBoard+"x", `{}`).at("errorMessages", 0), "The board was not found.")

	// Only the first one follows the name of the project, until it has its own.
	name := func(id string) any { return mei.want(200, "GET", boardPath+"/"+id, "").at("name") }
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"name":"Showroom"}`)
	equal(t, "first", name(first), "Showroom")
	equal(t, "second", name(bugs), "Bugs")
	equal(t, "location", mei.want(200, "GET", boardPath+"/"+bugs, "").at("location", "projectName"), "Showroom")
	ada.want(200, "PUT", ownBoard+first, `{"name":"Everything"}`)
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"name":"Demo"}`)
	equal(t, "its own", name(first), "Everything")
	equal(t, "found by name", mei.want(200, "GET", boardPath+"?name=every", "").at("total"), float64(1))
	equal(t, "of the project", mei.want(200, "GET", boardPath+"?projectKeyOrId=DEMO", "").at("total"), float64(2))

	s.exec("INSERT INTO boards (project_id, name) SELECT project_id, 'More' FROM boards CROSS JOIN generate_series(1, 48) WHERE id = " + first)
	equal(t, "too many", ada.want(400, "POST", ownBoards, `{"name":"One more"}`).at("errors", "board") != nil, true)
}

func quoteJSON(text string) string {
	return `"` + strings.NewReplacer("\n", `\n`, "\x00", `\u0000`).Replace(text) + `"`
}

func TestCreateBoardFromFilter(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, noamID := newIssueSite(t)
	save := func(c *client, name, jql string) string {
		return c.want(200, "POST", filterPath, fmt.Sprintf(`{"name":%q,"jql":%q}`, name, jql)).at("id").(string)
	}
	body := func(filter, kind, project string) string {
		return fmt.Sprintf(`{"name":"Bugs","type":%q,"filterId":%s,"location":{"type":"project","projectKeyOrId":%q}}`, kind, filter, project)
	}
	bugs := save(ada, "Bugs", "type = Bug")
	for _, kind := range []string{"kanban", "scrum"} {
		got := ada.want(201, "POST", boardPath, body(bugs, kind, "DEMO"))
		equal(t, "type", got.at("type"), "kanban") // there are no sprints
		equal(t, "location", got.at("location", "projectKey"), "DEMO")
		equal(t, "first column", ada.want(200, "GET", fmt.Sprintf("%s/%v/configuration", boardPath, got.at("id")), "").at("columnConfig", "columns", 0, "name"), "To Do")
	}
	// A copy: the board keeps the query that it got.
	ada.want(200, "PUT", filterPath+"/"+bugs, `{"name":"Bugs","jql":"type = Story"}`)
	equal(t, "copied", ada.want(200, "GET", ownBoards, "").at("values", 1, "jql"), "type = Bug")

	mei.want(403, "POST", boardPath, body(save(mei, "Bugs", "type = Bug"), "kanban", "DEMO"))
	private := save(noam, "Private", "type = Bug")
	equal(t, "someone else's filter", ada.want(400, "POST", boardPath, body(private, "kanban", "DEMO")).at("errors", "filterId"),
		ada.want(400, "POST", boardPath, body("999999", "kanban", "DEMO")).at("errors", "filterId"))
	equal(t, "a hidden project", noam.want(400, "POST", boardPath, body(private, "kanban", "DEMO")).at("errors", "location"),
		noam.want(400, "POST", boardPath, body(private, "kanban", "NONE")).at("errors", "location"))
	for field, bad := range map[string]string{
		"type":     body(bugs, "agility", "DEMO"),
		"filterId": body(save(ada, "Sorted", "type = Bug ORDER BY created"), "kanban", "DEMO"),
		"location": strings.Replace(body(bugs, "kanban", "DEMO"), `"type":"project"`, `"type":"user"`, 1),
		"name":     strings.Replace(body(bugs, "kanban", "DEMO"), "Bugs", " ", 1),
	} {
		equal(t, field, ada.want(400, "POST", boardPath, bad).at("errors", field) != nil, true)
	}
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Administrator", "")
	noam.want(201, "POST", boardPath, body(private, "kanban", "DEMO"))
}

func TestDeleteBoard(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.issues(2)
	p := ada.planner()
	old := p.create("Old")
	first, second := fmt.Sprint(p.id), ada.addBoard("Second", "")
	third := ada.addBoard("Third", "")
	origin := func(sprint string) string {
		return fmt.Sprint(mei.want(200, "GET", sprintPath+"/"+sprint, "").at("originBoardId"))
	}
	made := fmt.Sprint(ada.want(201, "POST", sprintPath, `{"name":"New","originBoardId":`+third+`}`).at("id"))
	equal(t, "made on the third", origin(made), third)
	equal(t, "made on the first", origin(old), first)
	// All boards of the project have the same sprints.
	for _, id := range []string{first, second, third} {
		got := mei.want(200, "GET", boardPath+"/"+id+"/sprint", "")
		equal(t, "sprints", got.texts(got.at("values"), "name"), "Old, New")
		equal(t, "type", mei.want(200, "GET", boardPath+"/"+id, "").at("type"), "scrum")
	}
	ada.want(200, "POST", sprintPath+"/"+made, `{"originBoardId":`+third+`}`)
	ada.want(400, "POST", sprintPath+"/"+made, `{"originBoardId":`+first+`}`)
	p.add(old, "DEMO-1")
	before := mei.want(200, "GET", issuePath+"/DEMO-1?fields=updated,sprint,status", "").at("fields", "updated")

	ada.want(204, "DELETE", boardPath+"/"+third, "")
	ada.want(404, "DELETE", boardPath+"/"+third, "")
	for _, path := range []string{boardPath + "/" + third, cardsOf(third), limitsPath + "?boardId=" + third} {
		mei.want(404, "GET", path, "")
	}
	equal(t, "its sprint", origin(made), first)
	ada.want(204, "DELETE", boardPath+"/"+first, "")
	equal(t, "the first one is another", origin(old), second)
	equal(t, "no issue changed", mei.want(200, "GET", issuePath+"/DEMO-1?fields=updated", "").at("fields", "updated"), before)
	equal(t, "without an ID", ada.want(200, "GET", ownBoards, "").at("values", 0, "name"), "Second")
	mei.want(200, "GET", limitsPath, "")
	ada.want(403, "DELETE", boardPath+"/"+second, "")
	mei.want(200, "GET", boardPath+"/"+second, "")
}

func TestLastBoardsAtOnce(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	ids := []string{fmt.Sprint(ada.planner().id), ada.addBoard("Second", "")}
	var wait sync.WaitGroup
	codes := make([]int, len(ids))
	for n, id := range ids {
		wait.Go(func() { codes[n], _ = ada.send("DELETE", boardPath+"/"+id, "") })
	}
	wait.Wait()
	equal(t, "one goes and one stays", codes[0]+codes[1], 204+403)
	equal(t, "boards", ada.want(200, "GET", boardPath, "").at("total"), float64(1))
}

func TestBoardsHaveOwnColumns(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	second := "?boardId=" + ada.addBoard("Second", "")
	ada.want(204, "PUT", limitsPath+second, `{"columns":[{"name":"All","statuses":["1","2","3"],"max":3}],"seen":{"automatic":true,"columns":[
		{"name":"To Do","statuses":["1"]},{"name":"In Progress","statuses":["2"]},{"name":"Done","statuses":["3"]}]}}`)
	equal(t, "second", len(mei.want(200, "GET", limitsPath+second, "").at("columns").([]any)), 1)
	equal(t, "first", len(mei.want(200, "GET", limitsPath, "").at("columns").([]any)), 3)
	equal(t, "published", mei.want(200, "GET", boardPath+"/"+strings.TrimPrefix(second, "?boardId=")+"/configuration", "").at("columnConfig", "columns", 0, "max"), float64(3))
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	shop := fmt.Sprint(ada.want(200, "GET", boardPath+"?projectKeyOrId=SHOP", "").at("values", 0, "id"))
	for _, id := range []string{shop, "0", "x", "", "99999999999999999999"} {
		ada.want(404, "GET", limitsPath+"?boardId="+id, "")
		ada.want(404, "PUT", limitsPath+"?boardId="+id, `{"columns":[]}`)
		ada.want(404, "GET", "/rest/gidora/1/project/DEMO/board-issues?status=1&boardId="+id, "")
	}
}

func TestFilteredBoard(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, noamID := newIssueSite(t)
	mei.issues(6)
	field := useEstimates(ada)
	s.exec("UPDATE issues SET labels = '{urgent}' WHERE number IN (1, 3, 4, 6)")
	s.exec("UPDATE issues SET status_id = 2 WHERE number IN (4, 5, 6)")
	first := ada.planner()
	for n := range 6 {
		first.setEstimate(fmt.Sprint("DEMO-", n+1), "2")
	}
	id := ada.addBoard("Urgent", "labels = urgent")
	board := planner{mei, boardPath + "/" + id, cardsOf(id), "/rest/software/1.0/board/" + id + "/backlog", id}
	columns := limitsPath + "?boardId=" + id
	column := "/rest/gidora/1/project/DEMO/board-issues?boardId=" + id + "&status="

	equal(t, "cards", board.keys(board.cards), "DEMO-1, DEMO-3, DEMO-4, DEMO-6")
	page := mei.want(200, "GET", board.cards+"?maxResults=3&fields=summary", "")
	equal(t, "first page", page.texts(page.at("issues"), "key"), "DEMO-1, DEMO-3, DEMO-4")
	equal(t, "second page", board.keys(board.cards+"?nextPageToken="+page.at("nextPageToken").(string)), "DEMO-6")
	mei.want(400, "GET", board.cards+"?nextPageToken=x", "")
	equal(t, "a column", board.keys(column+"2"), "DEMO-4, DEMO-6")
	issue := func(key string) string {
		return column + "1&status=2&issueId=" + mei.want(200, "GET", issuePath+"/"+key, "").at("id").(string)
	}
	equal(t, "one that fits", board.keys(issue("DEMO-4")), "DEMO-4")
	equal(t, "one that doesn't", board.keys(issue("DEMO-5")), "")
	equal(t, "without a filter", board.keys(strings.Replace(issue("DEMO-5"), "boardId="+id+"&", "", 1)), "DEMO-5")
	mei.want(400, "GET", column+"1&issueId=x", "")
	got := mei.want(200, "GET", columns, "")
	equal(t, "filter", got.at("filter"), "works")
	equal(t, "to do", got.at("counts", "1"), float64(2))
	equal(t, "in progress", got.at("counts", "2"), float64(2))
	wantSum(t, mei, columns, "0", "4", 0)
	equal(t, "first board", mei.want(200, "GET", limitsPath, "").at("counts", "1"), float64(3))
	equal(t, "first board has none", mei.want(200, "GET", limitsPath, "").at("filter"), nil)
	equal(t, "field", got.at("estimates", "field", "id"), field)

	// The rank is that beside the neighbour that the board shows.
	mei.want(204, "PUT", "/rest/agile/1.0/issue/rank", `{"issues":["DEMO-6"],"rankBeforeIssue":"DEMO-3"}`)
	equal(t, "all cards", first.keys(first.cards), "DEMO-1, DEMO-2, DEMO-6, DEMO-3, DEMO-4, DEMO-5")
	equal(t, "filtered cards", board.keys(board.cards), "DEMO-1, DEMO-6, DEMO-3, DEMO-4")

	// The backlog and the sprints are those of the project.
	mei.want(204, "POST", "/rest/agile/1.0/backlog/"+id+"/issue", `{"issues":["DEMO-1","DEMO-2"]}`)
	equal(t, "backlog", board.keys(board.backlog), "DEMO-1, DEMO-2")
	equal(t, "less on the board", board.keys(board.cards), "DEMO-6, DEMO-3, DEMO-4")
	sprint := first.create("Week 1")
	equal(t, "no active sprint", board.keys(board.cards), "")
	first.add(sprint, "DEMO-4", "DEMO-5")
	first.start(sprint)
	equal(t, "in the sprint", board.keys(board.cards), "DEMO-4")
	equal(t, "of the sprint", board.keys(inSprint(sprint)), "DEMO-4, DEMO-5")
	equal(t, "counted", len(mei.want(200, "GET", columns, "").at("counts").(map[string]any)), 1)

	// Hidden issues stay hidden.
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+noamID+`"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-4", `{"fields":{"security":{"id":"`+level+`"}}}`)
	equal(t, "a hidden card", board.keys(board.cards), "")
	equal(t, "not counted", len(mei.want(200, "GET", columns, "").at("counts").(map[string]any)), 0)
}

func TestFilterOfEachViewer(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	mei.issues(3)
	s.exec("UPDATE issues SET assignee_account_id = '" + s.mei + "' WHERE number = 1")
	s.exec("UPDATE issues SET assignee_account_id = '" + s.ada + "' WHERE number = 2")
	id := ada.addBoard("Mine", "assignee = currentUser()")
	equal(t, "Ada", ada.planner().keys(cardsOf(id)), "DEMO-2")
	equal(t, "Mei", mei.planner().keys(cardsOf(id)), "DEMO-1")

	// Only the cards that this board shows count for grants on single issues.
	allow(ada, "2", "BROWSE_PROJECTS", "ASSIGNABLE_USER")
	give(ada, "TRANSITION_ISSUES", "reporter", "")
	movable := func(path string) int {
		ids, _ := mei.want(200, "GET", path, "").at("transitionIssueIds").([]any)
		return len(ids)
	}
	equal(t, "on the first board", movable(limitsPath), 3)
	equal(t, "on the filtered one", movable(limitsPath+"?boardId="+id), 1)
}

// A filter can name what someone can't see, or what is gone. Nothing may say what.
func TestBrokenFilter(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	mei.issues(2)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"HUSH","name":"Hush"}`)
	hush := ada.want(200, "GET", boardPath+"?projectKeyOrId=HUSH", "").at("values", 0, "id")
	ada.want(201, "POST", sprintPath, fmt.Sprintf(`{"name":"Hushweek","originBoardId":%v}`, hush))
	secureDemo(ada, `{"name":"Hushlevel","members":[{"type":"user","parameter":"`+s.ada+`"}]}`)
	addField(ada, "float")
	lea := s.addUser("lea@example.com", "Hushperson", false)
	var id string
	check := func(query string) {
		t.Helper()
		if id == "" {
			id = ada.addBoard("Filtered", query)
		} else {
			ada.want(200, "PUT", ownBoard+id, fmt.Sprintf(`{"jql":%q}`, query))
		}
		ada.want(200, "GET", cardsOf(id), "")
		equal(t, query, ada.want(200, "GET", limitsPath+"?boardId="+id, "").at("filter"), "works")
		got := mei.want(200, "GET", limitsPath+"?boardId="+id, "")
		equal(t, query, got.at("filter"), "unknown")
		equal(t, "counts", len(got.at("counts").(map[string]any)), 0)
		equal(t, "columns", len(got.at("columns").([]any)), 3)
		cards := mei.want(400, "GET", cardsOf(id), "")
		column := mei.want(400, "GET", "/rest/gidora/1/project/DEMO/board-issues?status=1&boardId="+id, "")
		for _, reply := range []reply{got, cards, column} {
			if text := strings.ToLower(fmt.Sprint(reply.body)); strings.Contains(text, "hush") || strings.Contains(text, "line ") {
				t.Errorf("%s: the answer says too much: %s", query, text)
			}
		}
		equal(t, "one message", cards.at("errors", "filter"), "The filter of this board names something that was deleted or that you can't see. An administrator of the project can change it.")
	}
	for _, query := range []string{"project = HUSH OR type = Task", "sprint = Hushweek", "level = Hushlevel OR type = Task", `assignee = "Hushperson"`, `reporter != "lea@example.com"`} {
		check(query)
	}
	noam.want(404, "GET", cardsOf(id), "")

	// The author has no more rights than others once they lose them.
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Administrator", "")
	ada.want(204, "PUT", demoMembers+"/"+lea, "")
	noam.want(200, "PUT", ownBoard+id, `{"jql":"assignee = Hushperson"}`)
	mei.want(200, "GET", cardsOf(id), "")
	ada.want(204, "DELETE", demoMembers+"/"+lea, "")
	noam.want(400, "GET", cardsOf(id), "")

	// Deleted for everyone. The board can still be repaired.
	ada.want(200, "PUT", ownBoard+id, `{"jql":"cf[10001] > 3"}`)
	mei.want(200, "GET", cardsOf(id), "")
	ada.want(200, "POST", fieldPath+"/customfield_10001/trash", "")
	ada.want(400, "GET", cardsOf(id), "")
	ada.want(204, "PUT", limitsPath+"?boardId="+id, `{"columns":[{"name":"Work","statuses":["1"]}]}`)
	equal(t, "backlog", mei.want(200, "GET", "/rest/software/1.0/board/"+id+"/backlog", "").at("isLast"), true)
	ada.want(200, "PUT", ownBoard+id, `{"jql":""}`)
	equal(t, "all cards", mei.planner().keys(cardsOf(id)), "DEMO-1, DEMO-2")
}

func TestBadFilters(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", groupPath, `{"name":"Team"}`)
	id := ada.addBoard("Filtered", "")
	for _, query := range []string{"type =", "type = Nothing", "project = NONE", "ORDER BY created", "type = Bug ORDER BY created DESC",
		"assignee IN membersOf(Team)", strings.Repeat("a", 10001)} {
		equal(t, query, ada.want(400, "PUT", ownBoard+id, fmt.Sprintf(`{"jql":%q}`, query)).at("errors", "jql") != nil, true)
		ada.want(400, "POST", ownBoards, fmt.Sprintf(`{"name":"Bad","jql":%q}`, query))
	}
	// A search for the same has no such limits.
	ada.want(200, "GET", searchPath+"?jql="+url.QueryEscape("assignee IN membersOf(Team) ORDER BY created"), "")
	equal(t, "nothing was saved", ada.want(200, "GET", ownBoards, "").at("values", 1, "jql"), "")
	mei.want(200, "GET", cardsOf(id), "")
}

func TestBoardsOfMovedProjects(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	mei.issues(1)
	id := ada.addBoard("Second", "project = DEMO")
	ada.want(201, "POST", sprintPath, `{"name":"Week 1","originBoardId":`+id+`}`)
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"key":"SHOW"}`)
	mei.want(200, "GET", cardsOf(id), "") // former keys work in queries too
	equal(t, "former key", mei.want(200, "GET", limitsPath+"?boardId="+id, "").at("filter"), "works")
	project := fmt.Sprint(ada.want(200, "GET", "/rest/api/3/project/SHOW", "").at("id"))
	ada.want(204, "DELETE", "/rest/api/3/project/SHOW", "")
	ada.want(404, "GET", cardsOf(id), "")
	ada.want(404, "PUT", ownBoard+id, `{"name":"Gone"}`)
	ada.want(200, "POST", "/rest/api/3/project/"+project+"/restore", "")
	equal(t, "restored", ada.want(200, "GET", "/rest/gidora/1/project/SHOW/boards", "").at("values", 1, "name"), "Second")
	ada.want(204, "DELETE", "/rest/api/3/project/SHOW?enableUndo=false", "")
	var left int
	if err := s.db.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM boards) + (SELECT count(*) FROM sprints)").Scan(&left); err != nil {
		t.Fatal(err)
	}
	equal(t, "nothing is left", left, 0)
}
