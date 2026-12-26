package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

const (
	closedPath      = "/rest/gidora/1/project/DEMO/closed-sprints"
	backlogSettings = "/rest/gidora/1/project/DEMO/backlog-settings"
)

func (p planner) swap(status int, id, with string) reply {
	p.site.t.Helper()
	return p.want(status, "POST", sprintPath+"/"+id+"/swap", `{"sprintToSwapWith":`+with+`}`)
}

// order lists the names of all sprints of the board.
func (p planner) order() string {
	p.site.t.Helper()
	got := p.want(200, "GET", p.board+"/sprint", "")
	return got.texts(got.at("values"), "name")
}

func (p planner) finish(id string) {
	p.site.t.Helper()
	p.want(200, "POST", sprintPath+"/"+id, `{"state":"closed"}`)
}

func (c *client) moveIssue(key, transition string) {
	c.site.t.Helper()
	c.want(204, "POST", issuePath+"/"+key+"/transitions", moveTo(transition))
}

func TestManageSprintsAccess(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	p := mei.planner()
	id, next := p.create("One"), p.create("Two")
	swap := `{"sprintToSwapWith":` + next + `}`
	requests := []struct {
		method, path, body string
		viewer             int
	}{
		{"GET", closedPath, "", 200},
		{"GET", backlogSettings, "", 200},
		{"PUT", backlogSettings, `{"withoutFinished":true}`, 403},
		{"POST", sprintPath + "/" + id + "/swap", swap, 403},
	}
	for _, r := range requests {
		s.anonymous().want(401, r.method, r.path, r.body)
		hidden := noam.want(404, r.method, r.path, r.body)
		path := strings.Replace(strings.Replace(r.path, "DEMO", "NONE", 1), "/sprint/"+id, "/sprint/999999", 1)
		missing := mei.want(404, r.method, path, r.body)
		equal(t, r.method+" "+r.path, hidden.at("errorMessages", 0), missing.at("errorMessages", 0))
	}
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+s.mei+"?role=Viewer", "")
	for _, r := range requests {
		mei.want(r.viewer, r.method, r.path, r.body)
	}
	equal(t, "order", p.order(), "One, Two")
	equal(t, "setting", mei.want(200, "GET", backlogSettings, "").at("withoutFinished"), false)
}

func TestSwapSprints(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.issues(3)
	p := mei.planner()
	a, b, c := p.create("A"), p.create("B"), p.create("C")
	p.add(a, "DEMO-1")
	p.add(b, "DEMO-2")
	p.add(c, "DEMO-3")
	search := func() string {
		t.Helper()
		got := mei.want(200, "POST", searchPath, strings.Replace(searchBody("project = DEMO ORDER BY sprint"), "{", `{"fields":["key"],`, 1))
		return got.texts(got.at("issues"), "key")
	}
	equal(t, "search", search(), "DEMO-1, DEMO-2, DEMO-3")
	p.swap(204, a, c)
	equal(t, "swapped", p.order(), "C, B, A")
	equal(t, "search", search(), "DEMO-3, DEMO-2, DEMO-1")
	p.create("D")
	equal(t, "new ones come last", p.order(), "C, B, A, D")
	p.swap(204, b, a)
	equal(t, "swapped again", p.order(), "C, A, B, D")
	p.swap(204, b, b)
	equal(t, "with itself", p.order(), "C, A, B, D")
	page := mei.want(200, "GET", p.board+"/sprint?maxResults=2&startAt=1", "")
	equal(t, "page", page.texts(page.at("values"), "name"), "A, B")

	for _, bad := range []string{"null", `"x"`, "1.5"} {
		p.swap(400, a, bad)
	}
	mei.want(400, "POST", sprintPath+"/"+a+"/swap", "{}")
	missing := p.swap(404, a, "999999").at("errorMessages", 0)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	shop := ada.want(200, "GET", boardPath+"?projectKeyOrId=SHOP", "").at("values", 0, "id")
	other := fmt.Sprint(ada.want(201, "POST", sprintPath, fmt.Sprintf(`{"name":"Other","originBoardId":%v}`, shop)).at("id"))
	equal(t, "hidden", p.swap(404, a, other).at("errorMessages", 0), missing)
	ada.want(400, "POST", sprintPath+"/"+a+"/swap", `{"sprintToSwapWith":`+other+`}`)

	p.start(b)
	p.swap(400, a, b)
	p.swap(400, b, a)
	equal(t, "active first", p.order(), "B, C, A, D")
	p.finish(b)
	p.swap(400, a, b)
	equal(t, "closed first", p.order(), "B, C, A, D")
}

func TestConcurrentSwaps(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	p := mei.planner()
	ids := []string{p.create("A"), p.create("B"), p.create("C")}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for n := range 12 {
		wg.Go(func() {
			<-start
			code, err := mei.send("POST", sprintPath+"/"+ids[n%3]+"/swap", `{"sprintToSwapWith":`+ids[(n+1)%3]+`}`)
			if err != nil || code != 204 {
				t.Errorf("swap = %d, %v", code, err)
			}
		})
	}
	close(start)
	wg.Wait()
	// The places are still the three IDs, each used once.
	s.exec("CREATE UNIQUE INDEX ON sprints (coalesce(position, id))")
	s.exec("ALTER TABLE sprints ADD CHECK (position IN (" + strings.Join(ids, ",") + "))")
}

func TestClosedSprints(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	mei.issues(4)
	p := mei.planner()
	empty := mei.want(200, "GET", closedPath, "")
	equal(t, "none", empty.at("total"), 0.0)
	equal(t, "last", empty.at("isLast"), true)
	first, second, open := p.create("First"), p.create("Second"), p.create("Open")
	p.add(first, "DEMO-1", "DEMO-2", "DEMO-3")
	p.start(first)
	mei.moveIssue("DEMO-1", "3")
	mei.moveIssue("DEMO-2", "3")
	p.finish(first)
	p.start(second)
	p.finish(second)
	p.start(open)

	got := mei.want(200, "GET", closedPath, "")
	equal(t, "newest first", got.at("values", 0, "sprint", "name"), "Second")
	equal(t, "empty sprint", got.at("values", 0, "counts", "finished"), 0.0)
	equal(t, "name", got.at("values", 1, "sprint", "name"), "First")
	equal(t, "finished", got.at("values", 1, "counts", "finished"), 2.0)
	equal(t, "unfinished", got.at("values", 1, "counts", "unfinished"), 1.0)
	equal(t, "total", got.at("total"), 2.0)
	page := mei.want(200, "GET", closedPath+"?maxResults=1", "")
	equal(t, "more", page.at("isLast"), false)
	page = mei.want(200, "GET", closedPath+"?maxResults=1&startAt=1", "")
	equal(t, "second page", page.at("values", 0, "sprint", "name"), "First")
	equal(t, "last page", page.at("isLast"), true)
	mei.want(400, "GET", closedPath+"?startAt=-1", "")

	// The record stays, whatever happens to the issues later.
	mei.moveIssue("DEMO-1", "1")
	own := "/rest/gidora/1/sprint/" + first + "/counts"
	equal(t, "record", mei.want(200, "GET", own, "").at("finished"), 2.0)

	// Nobody learns about issues that they can't see.
	_, level := secureDemo(ada, `{"name":"Private"}`)
	ada.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"security":{"id":"`+level+`"}}}`)
	equal(t, "counts", mei.want(200, "GET", own, "").at("finished"), 1.0)
	equal(t, "list", mei.want(200, "GET", closedPath, "").at("values", 1, "counts", "finished"), 1.0)
	equal(t, "issues", p.keys(inSprint(first)), "DEMO-1, DEMO-3")
	equal(t, "administrator", ada.want(200, "GET", closedPath, "").at("values", 1, "counts", "finished"), 2.0)

	// Members can rename a closed sprint, but only administrators delete it.
	mei.want(200, "POST", sprintPath+"/"+first, `{"name":"Week 1"}`)
	mei.want(403, "DELETE", sprintPath+"/"+first, "")
	equal(t, "still there", mei.want(200, "GET", closedPath, "").at("total"), 2.0)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+s.mei+"?role=Administrator", "")
	mei.want(204, "DELETE", sprintPath+"/"+first, "")
	equal(t, "gone", mei.want(200, "GET", closedPath, "").at("total"), 1.0)
	equal(t, "in the backlog again", ada.planner().keys(p.backlog), "DEMO-1, DEMO-2, DEMO-3, DEMO-4")
}

func TestBacklogWithoutFinishedIssues(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	mei.issues(5)
	for _, key := range []string{"DEMO-1", "DEMO-2", "DEMO-3"} {
		mei.moveIssue(key, "3")
	}
	p := mei.planner()
	set := func(on bool) {
		t.Helper()
		mei.want(204, "PUT", backlogSettings, fmt.Sprintf(`{"withoutFinished":%t}`, on))
		equal(t, "saved", mei.want(200, "GET", backlogSettings, "").at("withoutFinished"), on)
	}
	for _, bad := range []string{"{}", `{"withoutFinished":null}`, `{"withoutFinished":"yes"}`, "null"} {
		mei.want(400, "PUT", backlogSettings, bad)
	}
	// It changes nothing without sprints.
	set(true)
	equal(t, "board", p.keys(p.cards), "DEMO-1, DEMO-2, DEMO-3, DEMO-4, DEMO-5")
	place := func(key string) string {
		t.Helper()
		got := mei.want(200, "GET", issuePath+"/"+key, "")
		return fmt.Sprint(got.at("properties", "inBacklog"), got.at("properties", "listed"))
	}
	equal(t, "on the board", place("DEMO-1"), "false true")
	history := mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "").at("total")

	id := p.create("Week 1")
	p.add(id, "DEMO-3")
	equal(t, "backlog", p.keys(p.backlog), "DEMO-4, DEMO-5")
	page := mei.want(200, "GET", p.backlog+"?maxResults=1", "")
	equal(t, "next page", p.keys(p.backlog+"?nextPageToken="+page.at("nextPageToken").(string)), "DEMO-5")
	equal(t, "planned", p.keys(inSprint(id)), "DEMO-3")
	equal(t, "nowhere", place("DEMO-1"), "false false")
	equal(t, "in a sprint", place("DEMO-3"), "false true")
	equal(t, "in the backlog", place("DEMO-4"), "true true")

	set(false)
	equal(t, "all", p.keys(p.backlog), "DEMO-1, DEMO-2, DEMO-4, DEMO-5")
	equal(t, "listed again", place("DEMO-1"), "true true")
	equal(t, "history", mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "").at("total"), history)

	set(true)
	mei.moveIssue("DEMO-1", "1")
	equal(t, "reopened", p.keys(p.backlog), "DEMO-1, DEMO-4, DEMO-5")
	// The category decides, not the status.
	s.exec("UPDATE statuses SET category = 'indeterminate' WHERE name = 'Done'")
	equal(t, "unfinished", p.keys(p.backlog), "DEMO-1, DEMO-2, DEMO-4, DEMO-5")
}
