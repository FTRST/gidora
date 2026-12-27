package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestQuickFilters(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	mei.issues(3)
	s.exec("UPDATE issues SET labels = '{urgent}' WHERE number IN (1, 3)")
	p := ada.planner()
	write := fmt.Sprintf("%s%v/quickfilter", ownBoard, p.id)
	read := p.board + "/quickfilter"
	body := `{"name":"Urgent","jql":"labels = urgent","description":"First"}`
	s.anonymous().want(401, "GET", read, "")
	noam.want(404, "GET", read, "")
	noam.want(404, "POST", write, body)
	mei.want(403, "POST", write, body)
	for _, bad := range []string{`{}`, `{"name":"X","jql":"type ="}`, `{"name":"X","jql":"type = Bug ORDER BY created"}`, `{"name":"X","jql":"type = Bug","description":"\u0000"}`} {
		ada.want(400, "POST", write, bad)
	}
	first := fmt.Sprint(ada.want(201, "POST", write, body).at("id"))
	second := fmt.Sprint(ada.want(201, "POST", write, `{"name":"Early","jql":"key = DEMO-1 OR key = DEMO-2"}`).at("id"))
	equal(t, "description", mei.want(200, "GET", read+"/"+first, "").at("description"), "First")
	ada.want(200, "PUT", write+"/"+second, `{"position":0}`)
	list := mei.want(200, "GET", read, "")
	equal(t, "order", list.texts(list.at("values"), "name"), "Early, Urgent")
	query := "?quickFilterId=" + first + "&quickFilterId=" + second
	equal(t, "intersection", p.keys(p.cards+query), "DEMO-1")
	equal(t, "unfiltered", p.keys(p.cards), "DEMO-1, DEMO-2, DEMO-3")
	other := ada.addBoard("Other", "")
	mei.want(404, "GET", boardPath+"/"+other+"/quickfilter/"+first, "")
	mei.want(400, "GET", cardsOf(other)+query, "")
	mei.want(403, "DELETE", write+"/"+first, "")
	ada.want(204, "DELETE", write+"/"+first, "")
	ada.want(404, "GET", read+"/"+first, "")
	ada.want(400, "GET", p.cards+query, "")
}

func TestBoardSourcesAndProjects(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	source := ada.want(200, "POST", filterPath, `{"name":"Tasks","jql":"type = Task"}`).at("id").(string)
	id := fmt.Sprint(ada.want(201, "POST", boardPath, `{"name":"Copied","type":"kanban","filterId":`+source+`,"location":{"type":"project","projectKeyOrId":"DEMO"}}`).at("id"))
	board := boardPath + "/" + id
	lookup := boardPath + "/filter/" + source
	for _, list := range []string{lookup, boardPath + "?filterId=" + source} {
		equal(t, "copied", ada.want(200, "GET", list, "").at("values", 0, "name"), "Copied")
		equal(t, "private source", mei.want(200, "GET", list, "").at("total"), 0.0)
	}
	for _, suffix := range []string{"/project", "/project/full", "/reports", "/features"} {
		noam.want(404, "GET", board+suffix, "")
	}
	equal(t, "short", mei.want(200, "GET", board+"/project", "").at("values", 0, "key"), "DEMO")
	equal(t, "full", mei.want(200, "GET", board+"/project/full", "").at("values", 0, "isPrivate"), true)
	equal(t, "reports", mei.want(200, "GET", board+"/reports", "").at("reports", 0, "key"), "status-history")
	equal(t, "locked", mei.want(200, "GET", board+"/features", "").at("features", 0, "toggleLocked"), true)
	ada.want(400, "PUT", board+"/features", `{"feature":"BACKLOG","enabling":false}`)
	ada.want(200, "PUT", ownBoard+id, `{"jql":""}`)
	equal(t, "detached", ada.want(200, "GET", lookup, "").at("total"), 0.0)
}

func TestBoardOperations(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	mei.issues(4)
	p := mei.planner()
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"projectLead"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"security":{"id":"`+level+`"}}}`)
	ada.archive("DEMO-4")
	board, backlog := p.cards+"/approximate-count", p.backlog+"/approximate-count"
	count := func(path string) any { return mei.want(200, "GET", path, "").at("count") }
	equal(t, "visible only", count(board), 2.0)
	equal(t, "extra query", count(board+"?jql=key%3DDEMO-2"), 1.0)
	noam.want(404, "GET", board, "")
	noam.want(404, "GET", backlog, "")
	mei.want(400, "GET", board+"?jql=type%3D", "")
	const move = "/rest/agile/1.0/backlog/issue"
	const body = `{"issues":["DEMO-2"]}`
	noam.want(404, "POST", move, body)
	mei.want(400, "POST", move, `{"issues":["DEMO-2","DEMO-2"]}`)
	mei.want(404, "POST", move, `{"issues":["DEMO-2","DEMO-1"]}`)
	equal(t, "rolled back", count(backlog), 0.0)
	mei.want(204, "POST", move, body)
	equal(t, "moved", count(backlog), 1.0)
	equal(t, "remaining", count(board), 1.0)
	sprint := p.create("Next")
	p.add(sprint, "DEMO-2", "DEMO-3")
	id := ada.addBoard("One", "key = DEMO-2")
	path := "/rest/software/1.0/board/" + id + "/sprint/" + sprint + "/issue"
	equal(t, "board in sprint", p.keys(path), "DEMO-2")
	equal(t, "narrower", p.keys(path+"?jql=key%3DDEMO-3"), "")
	noam.want(404, "GET", path, "")
	p.start(sprint)
	equal(t, "active", count(cardsOf(id)+"/approximate-count"), 1.0)
	mei.want(204, "POST", move, body)
	equal(t, "left sprint", p.keys(path), "")
	equal(t, "shared backlog", count(backlog), 1.0)
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Viewer", "")
	mei.want(403, "POST", move, `{"issues":["DEMO-3"]}`)
}

func TestQuickFilterVisibilityAndLimit(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.issues(2)
	p := mei.planner()
	write := fmt.Sprintf("%s%v/quickfilter", ownBoard, p.id)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"HUSH","name":"Hush"}`)
	id := fmt.Sprint(ada.want(201, "POST", write, `{"name":"Both","jql":"project = HUSH OR project = DEMO","description":"PrivateNotes"}`).at("id"))
	read := p.board + "/quickfilter/" + id
	equal(t, "unreadable", mei.want(200, "GET", read, "").at("jql"), nil)
	mei.want(400, "GET", p.cards+"?quickFilterId="+id, "")
	ada.want(200, "PUT", write+"/"+id, `{"name":"Mine","jql":"reporter = currentUser()","description":"NewNotes"}`)
	audit := ada.want(200, "GET", auditPath+"?limit=1", "")
	equal(t, "logged", audit.at("records", 0, "objectItem", "name"), "Mine")
	if text := fmt.Sprint(audit.body); strings.Contains(text, "Notes") || strings.Contains(text, "currentUser") {
		t.Fatal("quick filter text in audit log")
	}
	query := "?quickFilterId=" + id
	equal(t, "reader", p.keys(p.cards+query), "DEMO-1, DEMO-2")
	equal(t, "author", ada.planner().keys(p.cards+query), "")
	ada.want(400, "PUT", write+"/"+id, `{"position":-1}`)
	for i := 1; i < 20; i++ {
		ada.want(201, "POST", write, fmt.Sprintf(`{"name":"Tasks %d","jql":"type = Task"}`, i))
	}
	ada.want(400, "POST", write, `{"name":"More","jql":"type = Task"}`)
	equal(t, "page", mei.want(200, "GET", p.board+"/quickfilter?startAt=19&maxResults=1", "").at("values", 0, "position"), 19.0)
	ada.want(204, "DELETE", write+"/"+id, "")
	equal(t, "closed gap", mei.want(200, "GET", p.board+"/quickfilter", "").at("values", 0, "position"), 0.0)
}
