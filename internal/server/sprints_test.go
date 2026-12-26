package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

const (
	sprintPath = "/rest/agile/1.0/sprint"
	fortnight  = `"startDate":"2027-01-04T09:00:00.000Z","endDate":"2027-01-18T09:00:00.000Z"`
)

// planner is a client with the paths of the first board that it can see.
type planner struct {
	*client
	board, cards, backlog string
	id                    any
}

func (c *client) planner() planner {
	id := c.want(200, "GET", boardPath, "").at("values", 0, "id")
	software := fmt.Sprintf("/rest/software/1.0/board/%v", id)
	return planner{c, fmt.Sprintf("%s/%v", boardPath, id), software + "/issue", software + "/backlog", id}
}

func (p planner) create(name string) (id string) {
	p.site.t.Helper()
	return fmt.Sprint(p.want(201, "POST", sprintPath, fmt.Sprintf(`{"name":%q,"originBoardId":%v}`, name, p.id)).at("id"))
}

func (p planner) start(id string) {
	p.site.t.Helper()
	p.want(200, "POST", sprintPath+"/"+id, `{"state":"active",`+fortnight+`}`)
}

func (p planner) add(id string, keys ...string) {
	p.site.t.Helper()
	p.want(204, "POST", sprintPath+"/"+id+"/issue", `{"issues":["`+strings.Join(keys, `","`)+`"]}`)
}

func (p planner) keys(path string) string {
	p.site.t.Helper()
	got := p.want(200, "GET", path, "")
	return got.texts(got.at("issues"), "key")
}

func inSprint(id string) string { return "/rest/software/1.0/sprint/" + id + "/issue" }

func (c *client) issues(n int) {
	for i := range n {
		c.want(201, "POST", issuePath, newIssueBody(fmt.Sprint("Card ", i+1)))
	}
}

func TestSprintAccess(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	mei.issues(1)
	p := mei.planner()
	id := p.create("Week 1")
	one, own := sprintPath+"/"+id, "/rest/gidora/1/sprint/"+id
	create := fmt.Sprintf(`{"name":"Mine","originBoardId":%v}`, p.id)
	requests := []struct {
		method, path, body string
		viewer             int
	}{
		{"GET", p.board + "/sprint", "", 200},
		{"POST", sprintPath, create, 403},
		{"GET", one, "", 200},
		{"POST", one, `{"name":"Mine"}`, 403},
		{"PUT", one, `{"name":"Mine"}`, 403},
		{"DELETE", one, "", 403},
		{"GET", inSprint(id), "", 200},
		{"POST", one + "/issue", `{"issues":["DEMO-1"]}`, 403},
		{"GET", own + "/counts", "", 200},
		{"POST", own + "/complete", `{"finished":0,"unfinished":0}`, 403},
	}
	for _, r := range requests {
		s.anonymous().want(401, r.method, r.path, r.body)
		hidden := noam.want(404, r.method, r.path, r.body)
		path, body := strings.Replace(r.path, "/sprint/"+id, "/sprint/999999", 1), r.body
		path = strings.Replace(path, p.board+"/", boardPath+"/999999/", 1)
		body = strings.Replace(body, fmt.Sprintf(`"originBoardId":%v`, p.id), `"originBoardId":999999`, 1)
		missing := mei.want(404, r.method, path, body)
		equal(t, r.method+" "+r.path, hidden.at("errorMessages", 0), missing.at("errorMessages", 0))
	}
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+s.mei+"?role=Viewer", "")
	for _, r := range requests {
		mei.want(r.viewer, r.method, r.path, r.body)
	}
	equal(t, "unchanged", mei.want(200, "GET", one, "").at("name"), "Week 1")
}

func TestSprintFields(t *testing.T) {
	t.Parallel()
	_, _, mei, _, _ := newIssueSite(t)
	p := mei.planner()
	got := mei.want(201, "POST", sprintPath, fmt.Sprintf(`{"name":" Week 1 ","goal":"Ship it","originBoardId":%v,
		"startDate":"2027-01-04T10:00:00.000+0100","endDate":"2027-01-18T09:00:00Z","unknown":1}`, p.id))
	one := fmt.Sprint(sprintPath, "/", got.at("id"))
	equal(t, "name", got.at("name"), "Week 1")
	equal(t, "state", got.at("state"), "future")
	equal(t, "start", got.at("startDate"), "2027-01-04T09:00:00.000Z")
	equal(t, "board", got.at("originBoardId"), p.id)
	equal(t, "self", strings.HasSuffix(got.at("self").(string), one), true)
	equal(t, "not complete", got.at("completeDate"), nil)

	for _, bad := range []string{
		`{"originBoardId":%v}`, `{"name":" ","originBoardId":%v}`, `{"name":"a\nb","originBoardId":%v}`,
		`{"name":"a\u0000","originBoardId":%v}`, `{"name":"a","goal":"\u0000","originBoardId":%v}`, `{"name":3,"originBoardId":%v}`,
		`{"name":"` + strings.Repeat("é", 256) + `","originBoardId":%v}`,
		`{"name":"a","goal":"` + strings.Repeat("é", 1001) + `","originBoardId":%v}`,
		`{"name":"a","startDate":"tomorrow","originBoardId":%v}`,
		`{"name":"a","startDate":"2027-01-04T09:00:00Z","endDate":"2027-01-04T09:00:00Z","originBoardId":%v}`,
	} {
		mei.want(400, "POST", sprintPath, fmt.Sprintf(bad, p.id))
	}
	for _, bad := range []string{`{"name":"a"}`, `{"name":"a","originBoardId":"x"}`, "null", "[]"} {
		mei.want(400, "POST", sprintPath, bad)
	}

	got = mei.want(200, "POST", one, `{"goal":"Ship more","id":7,"completeDate":"2020-01-01T00:00:00Z"}`)
	equal(t, "kept", got.at("name"), "Week 1")
	equal(t, "kept", got.at("endDate"), "2027-01-18T09:00:00.000Z")
	equal(t, "goal", got.at("goal"), "Ship more")
	for _, bad := range []string{`{"name":""}`, `{"state":"open"}`, `{"state":"closed"}`, `{"originBoardId":999999}`, `{"endDate":"2027-01-01T09:00:00Z"}`} {
		mei.want(400, "POST", one, bad)
	}
	mei.want(400, "PUT", one, `{"goal":"No name"}`)
	got = mei.want(200, "PUT", one, `{"name":"Week 2"}`)
	equal(t, "cleared", got.at("goal"), "")
	equal(t, "cleared", got.at("startDate"), nil)
	equal(t, "state", got.at("state"), "future")
	mei.want(400, "POST", one, `{"state":"active"}`)
	mei.want(404, "GET", sprintPath+"/x", "")
}

func TestSprintList(t *testing.T) {
	t.Parallel()
	_, _, mei, _, _ := newIssueSite(t)
	p := mei.planner()
	list := p.board + "/sprint"
	equal(t, "none", mei.want(200, "GET", list, "").at("total"), 0.0)
	equal(t, "type", mei.want(200, "GET", p.board, "").at("type"), "kanban")
	first, second := p.create("One"), p.create("Two")
	p.create("Three")
	equal(t, "type", mei.want(200, "GET", p.board, "").at("type"), "scrum")
	equal(t, "type filter", mei.want(200, "GET", boardPath+"?type=scrum", "").at("total"), 1.0)
	equal(t, "type filter", mei.want(200, "GET", boardPath+"?type=kanban", "").at("total"), 0.0)
	p.start(second)
	message := mei.want(400, "POST", sprintPath+"/"+first, `{"state":"active",`+fortnight+`}`).at("errorMessages", 0)
	equal(t, "one at a time", message, "This board already has an active sprint. Complete it first.")
	mei.want(200, "POST", sprintPath+"/"+second, `{"state":"closed"}`)
	p.start(first)
	for query, want := range map[string]string{
		"": "Two, One, Three", "?state=active,future": "One, Three", "?state=closed&state=future": "Two, Three",
		"?maxResults=1&startAt=1": "One",
	} {
		got := mei.want(200, "GET", list+query, "")
		equal(t, query, got.texts(got.at("values"), "name"), want)
	}
	page := mei.want(200, "GET", list+"?maxResults=2", "")
	equal(t, "last", page.at("isLast"), false)
	equal(t, "total", page.at("total"), 3.0)
	mei.want(400, "GET", list+"?state=open", "")
	mei.want(400, "GET", list+"?startAt=-1", "")
}

// The first sprint moves nothing, and deleting the last one restores the board.
func TestSprintsAreOptional(t *testing.T) {
	t.Parallel()
	_, _, mei, _, _ := newIssueSite(t)
	mei.issues(4)
	mei.want(204, "POST", issuePath+"/DEMO-2/transitions", moveTo("2"))
	mei.want(204, "POST", issuePath+"/DEMO-3/transitions", moveTo("3"))
	p := mei.planner()
	mei.want(204, "POST", fmt.Sprintf("/rest/agile/1.0/backlog/%v/issue", p.id), `{"issues":["DEMO-4"]}`)
	equal(t, "board", p.keys(p.cards), "DEMO-1, DEMO-2, DEMO-3")
	history := mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "").at("total")

	id := p.create("Week 1")
	equal(t, "board", p.keys(p.cards), "")
	equal(t, "backlog", p.keys(p.backlog), "DEMO-1, DEMO-2, DEMO-3, DEMO-4")
	equal(t, "properties", mei.want(200, "GET", issuePath+"/DEMO-2", "").at("properties", "inBacklog"), true)
	equal(t, "history", mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "").at("total"), history)
	mei.want(400, "POST", p.board+"/issue", `{"issues":["DEMO-1"]}`)

	mei.want(204, "DELETE", sprintPath+"/"+id, "")
	equal(t, "board", p.keys(p.cards), "DEMO-1, DEMO-2, DEMO-3")
	equal(t, "backlog", p.keys(p.backlog), "DEMO-4")
}

func TestSprintIssues(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.issues(4)
	p := mei.planner()
	id, next := p.create("Week 1"), p.create("Week 2")
	p.add(id, "DEMO-3", "DEMO-1")
	p.add(next, "DEMO-2")
	equal(t, "sprint", p.keys(inSprint(id)), "DEMO-1, DEMO-3")
	mei.want(204, "POST", sprintPath+"/"+id+"/issue", `{"issues":["DEMO-2"],"rankBeforeIssue":"DEMO-1"}`)
	equal(t, "ranked", p.keys(inSprint(id)), "DEMO-2, DEMO-1, DEMO-3")
	equal(t, "backlog", p.keys(p.backlog), "DEMO-4")
	log := mei.want(200, "GET", issuePath+"/DEMO-2/changelog", "")
	last := len(log.at("values").([]any)) - 1
	equal(t, "field", log.at("values", last, "items", 0, "fieldId"), "sprint")
	equal(t, "from", log.at("values", last, "items", 0, "fromString"), "Week 2")
	equal(t, "to", log.at("values", last, "items", 0, "to"), id)

	equal(t, "still planned", p.keys(p.cards), "")
	p.start(id)
	equal(t, "board", p.keys(p.cards), "DEMO-2, DEMO-1, DEMO-3")
	mei.want(204, "POST", p.board+"/issue", `{"issues":["DEMO-4"]}`)
	equal(t, "to the board", p.keys(p.cards), "DEMO-2, DEMO-1, DEMO-3, DEMO-4")
	mei.want(204, "POST", issuePath+"/DEMO-4/transitions", moveTo("2"))
	mei.want(204, "POST", fmt.Sprintf("/rest/agile/1.0/backlog/%v/issue", p.id), `{"issues":["DEMO-4"]}`)
	equal(t, "any status", p.keys(p.backlog), "DEMO-4")

	issue := mei.want(200, "GET", issuePath+"/DEMO-1", "")
	equal(t, "sprint", issue.at("fields", "sprint", "name"), "Week 1")
	equal(t, "closed", len(issue.at("fields", "closedSprints").([]any)), 0)
	equal(t, "nothing", mei.want(200, "GET", issuePath+"/DEMO-4", "").at("fields", "sprint"), nil)
	page := mei.want(200, "GET", inSprint(id)+"?maxResults=2&fields=summary", "")
	equal(t, "last", page.at("isLast"), false)
	equal(t, "rest", p.keys(inSprint(id)+"?nextPageToken="+page.at("nextPageToken").(string)), "DEMO-3")

	mixed := mei.want(207, "POST", sprintPath+"/"+id+"/issue", `{"issues":["DEMO-4","DEMO-99"]}`)
	equal(t, "moved", mixed.at("entries", 0, "status"), 204.0)
	equal(t, "missing", mixed.at("entries", 1, "status"), 404.0)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	ada.want(201, "POST", issuePath, strings.Replace(newIssueBody("Other"), "DEMO", "SHOP", 1))
	ada.want(400, "POST", sprintPath+"/"+id+"/issue", `{"issues":["SHOP-1"]}`)
	mei.want(400, "POST", sprintPath+"/"+id+"/issue", `{"issues":[]}`)

	ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	ada.want(404, "GET", sprintPath+"/"+id, "")
}

func TestSprintCompletion(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.issues(5)
	p := mei.planner()
	id, next := p.create("Week 1"), p.create("Week 2")
	p.add(id, "DEMO-1", "DEMO-2", "DEMO-3")
	own := "/rest/gidora/1/sprint/" + id
	complete := func(status, finished, unfinished int, to string) reply {
		t.Helper()
		return mei.want(status, "POST", own+"/complete", fmt.Sprintf(`{"finished":%d,"unfinished":%d,"moveTo":%s}`, finished, unfinished, to))
	}
	complete(409, 0, 3, "null")
	p.start(id)
	mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveTo("3"))
	mei.want(204, "POST", issuePath+"/DEMO-2/transitions", moveTo("2"))
	counts := mei.want(200, "GET", own+"/counts", "")
	equal(t, "finished", counts.at("finished"), 1.0)
	equal(t, "unfinished", counts.at("unfinished"), 2.0)
	complete(409, 0, 3, "null")
	complete(400, 1, 2, id)
	complete(400, 1, 2, "999999")
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	shop := ada.want(200, "GET", boardPath+"?projectKeyOrId=SHOP", "").at("values", 0, "id")
	other := ada.want(201, "POST", sprintPath, fmt.Sprintf(`{"name":"Other","originBoardId":%v}`, shop)).at("id")
	complete(400, 1, 2, fmt.Sprint(other))
	equal(t, "nothing happened", p.keys(p.cards), "DEMO-1, DEMO-2, DEMO-3")

	complete(204, 1, 2, next)
	complete(409, 1, 2, next)
	equal(t, "next", p.keys(inSprint(next)), "DEMO-2, DEMO-3")
	equal(t, "backlog", p.keys(p.backlog), "DEMO-4, DEMO-5")
	equal(t, "board", p.keys(p.cards), "")
	equal(t, "all that were in it", p.keys(inSprint(id)), "DEMO-1, DEMO-2, DEMO-3")
	done := mei.want(200, "GET", issuePath+"/DEMO-1", "")
	equal(t, "no sprint", done.at("fields", "sprint"), nil)
	equal(t, "closed sprint", done.at("fields", "closedSprints", 0, "name"), "Week 1")
	equal(t, "not in the backlog", done.at("properties", "inBacklog"), false)
	equal(t, "both", mei.want(200, "GET", issuePath+"/DEMO-2", "").at("fields", "closedSprints", 0, "name"), "Week 1")

	// A closed sprint keeps everything except its name and goal.
	closed := mei.want(200, "POST", sprintPath+"/"+id, `{"name":"First week","endDate":"2030-01-01T00:00:00Z"}`)
	equal(t, "name", closed.at("name"), "First week")
	equal(t, "end", closed.at("endDate"), "2027-01-18T09:00:00.000Z")
	equal(t, "completed", closed.at("completeDate") != nil, true)
	mei.want(400, "POST", sprintPath+"/"+id, `{"state":"active"}`)
	mei.want(400, "POST", sprintPath+"/"+id, `{"state":"future"}`)
	mei.want(400, "POST", sprintPath+"/"+id+"/issue", `{"issues":["DEMO-4"]}`)

	mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveTo("1"))
	equal(t, "reopened", p.keys(p.backlog), "DEMO-1, DEMO-4, DEMO-5")
	mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveTo("3"))
	equal(t, "finished again", p.keys(p.backlog), "DEMO-4, DEMO-5")
	ada.want(204, "DELETE", sprintPath+"/"+id, "")
	equal(t, "its sprint is gone", p.keys(p.backlog), "DEMO-1, DEMO-4, DEMO-5")

	// API clients close a sprint by its state.
	p.start(next)
	mei.want(200, "PUT", sprintPath+"/"+next, `{"name":"Week 2","state":"closed",`+fortnight+`}`)
	equal(t, "to the backlog", p.keys(p.backlog), "DEMO-1, DEMO-2, DEMO-3, DEMO-4, DEMO-5")
}

// An administrator can turn a finished status into an unfinished one.
func TestSprintsWhenACategoryChanges(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	mei.issues(1)
	p := mei.planner()
	id := p.create("Week 1")
	p.add(id, "DEMO-1")
	p.start(id)
	mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveTo("3"))
	mei.want(200, "POST", sprintPath+"/"+id, `{"state":"closed"}`)
	equal(t, "finished", p.keys(p.backlog), "")
	s.exec("UPDATE statuses SET category = 'indeterminate' WHERE name = 'Done'")
	equal(t, "unfinished", p.keys(p.backlog), "DEMO-1")
}

func TestConcurrentSprintCompletion(t *testing.T) {
	t.Parallel()
	_, _, mei, _, _ := newIssueSite(t)
	mei.issues(3)
	p := mei.planner()
	id := p.create("Week 1")
	p.add(id, "DEMO-1")
	p.start(id)
	requests := []struct{ path, body string }{
		{sprintPath + "/" + id, `{"state":"closed"}`},
		{"/rest/gidora/1/sprint/" + id + "/complete", `{"finished":0,"unfinished":1}`},
		{sprintPath + "/" + id + "/issue", `{"issues":["DEMO-2"]}`},
		{sprintPath + "/" + id + "/issue", `{"issues":["DEMO-3"]}`},
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for n, r := range requests {
		wg.Go(func() {
			<-start
			code, err := mei.send("POST", r.path, r.body)
			if err != nil || code >= 500 || n == 0 && code != 200 {
				t.Errorf("%s = %d, %v", r.path, code, err)
			}
		})
	}
	close(start)
	wg.Wait()
	equal(t, "closed", mei.want(200, "GET", sprintPath+"/"+id, "").at("state"), "closed")
	equal(t, "board", p.keys(p.cards), "")
	equal(t, "every issue", p.keys(p.backlog), "DEMO-1, DEMO-2, DEMO-3")
}

func TestSprintSearch(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.issues(4)
	p := mei.planner()
	old, now, later := p.create("Old"), p.create("Now"), p.create("Later")
	p.add(old, "DEMO-1", "DEMO-2")
	p.start(old)
	mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveTo("3"))
	mei.want(200, "POST", sprintPath+"/"+old, `{"state":"closed"}`)
	p.start(now)
	p.add(now, "DEMO-2")
	p.add(later, "DEMO-3")
	for query, want := range map[string]string{
		"sprint = now":                               "DEMO-2",
		"sprint = " + old:                            "DEMO-1, DEMO-2",
		"sprint in (Later, " + now + ")":             "DEMO-2, DEMO-3",
		"sprint in openSprints()":                    "DEMO-2",
		"sprint in (openSprints(), futureSprints())": "DEMO-2, DEMO-3",
		"sprint in closedSprints()":                  "DEMO-1, DEMO-2",
		"sprint not in closedSprints()":              "DEMO-3",
		"sprint != Now":                              "DEMO-1, DEMO-3",
		"sprint is empty":                            "DEMO-4",
		"sprint is not empty":                        "DEMO-1, DEMO-2, DEMO-3",
	} {
		got := mei.want(200, "POST", searchPath, strings.Replace(searchBody(query+" ORDER BY key"), "{", `{"fields":["key"],`, 1))
		equal(t, query, got.texts(got.at("issues"), "key"), want)
	}
	mei.want(200, "POST", searchPath, searchBody("project = DEMO ORDER BY sprint DESC"))

	// Sprints of a hidden project are like missing ones.
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	shop := ada.want(200, "GET", boardPath+"?projectKeyOrId=SHOP", "").at("values", 0, "id")
	hidden := ada.want(201, "POST", sprintPath, fmt.Sprintf(`{"name":"Hidden","originBoardId":%v}`, shop)).at("id")
	ada.want(201, "POST", sprintPath, fmt.Sprintf(`{"name":"Now","originBoardId":%v}`, shop))
	for _, query := range []string{"sprint = Hidden", "sprint = 'openSprints()'", fmt.Sprint("sprint = ", hidden), "sprint = Missing"} {
		mei.want(400, "POST", searchPath, searchBody(query))
	}
	ada.want(200, "POST", searchPath, searchBody("sprint = Hidden"))
	equal(t, "both", ada.want(200, "POST", countPath, searchBody("sprint = Now")).at("count"), 1.0)
}
