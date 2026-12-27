package server

import (
	"fmt"
	"testing"
)

func TestScreens(t *testing.T) {
	t.Parallel()
	_, a, m, n, _ := newIssueSite(t)
	const path = "/rest/gidora/1/screens"
	const issue = issuePath + "/DEMO-1"
	m.want(403, "GET", path, "")
	m.want(403, "POST", path, "{}")
	m.want(201, "POST", issuePath, newIssueBody("Old"))
	n.want(404, "GET", issue+"/editmeta", "")
	project := a.want(200, "GET", "/rest/api/3/project/DEMO", "").at("id")
	a.want(400, "POST", path, `{"version":1,"action":"create","name":"Bad","fields":[{"key":"status","create":true,"edit":true,"page":true,"required":false}]}`)
	a.want(400, "POST", path, `{"version":1,"action":"update","id":"1","fields":[{"key":"priority"}]}`)
	a.want(409, "POST", path, `{"version":1,"action":"delete","id":"1"}`)
	const body = `{"version":1,"action":"create","name":"Short","fields":[{"key":"labels","create":true,"edit":true,"page":false,"required":true},{"key":"duedate","create":false,"edit":true,"page":true,"required":false}]}`
	a.want(204, "POST", path, body)
	a.want(409, "POST", path, body)
	id := a.want(200, "GET", path, "").at("screens", 1, "id")
	a.want(204, "POST", path, fmt.Sprintf(`{"version":2,"action":"assign","id":%q,"projectId":%q,"issueTypeId":""}`, id, project))
	a.want(409, "POST", path, fmt.Sprintf(`{"version":3,"action":"delete","id":%q}`, id))
	meta := m.want(200, "GET", issuePath+"/createmeta/DEMO/issuetypes/1", "")
	equal(t, "size", meta.at("total"), float64(5))
	equal(t, "required", meta.at("fields", 4, "required"), true)
	equal(t, "hidden", m.want(200, "GET", issue+"/editmeta", "").at("fields", "description"), nil)
	if m.want(400, "POST", issuePath, newIssueBody("Missing")).at("errors", "labels") == nil {
		t.Fatal("missing field error")
	}
	m.want(201, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"id":"1"},"summary":"New","labels":["ok"]}}`)
	m.want(204, "PUT", issue, `{"fields":{"summary":"Still old"}}`)
	m.want(400, "PUT", issue, `{"fields":{"labels":[]}}`)
	m.want(400, "PUT", issue, `{"update":{"priority":[{"set":{"id":"1"}}]}}`)
	m.want(204, "PUT", issue+"/assignee", `{"accountId":null}`)
	m.want(400, "PUT", issuePath+"/DEMO-2", `{"update":{"labels":[{"remove":"ok"}]}}`)
	equal(t, "hidden value", m.want(200, "GET", issuePath+"/DEMO-2", "").at("fields", "labels", 0), "ok")
	a.want(204, "POST", path, fmt.Sprintf(`{"version":3,"action":"assign","id":"1","projectId":%q,"issueTypeId":"2"}`, project))
	m.want(400, "PUT", issue, `{"fields":{"issuetype":{"id":"2"},"labels":[]}}`)
	m.want(204, "PUT", issue, `{"fields":{"issuetype":{"id":"2"}}}`)
	m.want(204, "PUT", issue, `{"fields":{"labels":[]}}`)
}

func TestScreenTrash(t *testing.T) {
	t.Parallel()
	_, a, m, _, _ := newIssueSite(t)
	id := addField(a, "textfield")
	const path = "/rest/gidora/1/screens"
	a.want(204, "POST", path, fmt.Sprintf(`{"action":"update","version":2,"id":"1","fields":[{"key":%q,"create":true,"edit":true,"page":true,"required":true}]}`, id))
	m.want(400, "POST", issuePath, newIssueBody("Blank"))
	a.want(200, "POST", fieldPath+"/"+id+"/trash", "")
	m.want(201, "POST", issuePath, newIssueBody("Hidden"))
	a.want(204, "POST", path, `{"action":"update","version":4,"id":"1","name":"Renamed"}`)
	a.want(200, "POST", fieldPath+"/"+id+"/restore", "")
	m.want(400, "POST", issuePath, newIssueBody("Back"))
}

func TestScreenRevision(t *testing.T) {
	t.Parallel()
	_, admin, _, _, _ := newIssueSite(t)
	const path = "/rest/gidora/1/screens"
	statuses := make(chan int, 2)
	for _, name := range []string{"First", "Second"} {
		go func() {
			status, err := admin.send("POST", path, fmt.Sprintf(`{"version":1,"action":"update","id":"1","name":%q}`, name))
			if err != nil {
				t.Error(err)
			}
			statuses <- status
		}()
	}
	first, second := <-statuses, <-statuses
	if min(first, second) != 204 || max(first, second) != 409 {
		t.Fatalf("concurrent saves gave %d and %d", first, second)
	}
	got := admin.want(200, "GET", path, "")
	equal(t, "one revision", got.at("version"), float64(2))
	equal(t, "unchanged fields", got.at("screens", 0, "fields", 0, "key"), "description")
}

func TestScreenRequiredValues(t *testing.T) {
	t.Parallel()
	_, admin, member, _, _ := newIssueSite(t)
	number := addField(admin, "float")
	admin.want(204, "POST", "/rest/gidora/1/screens", fmt.Sprintf(`{"action":"update","version":2,"id":"1","fields":[
 {"key":"description","create":true,"edit":true,"page":true,"required":true},
 {"key":%q,"create":true,"edit":true,"page":true,"required":true}]}`, number))
	const base = `{"fields":{"project":{"key":"DEMO"},"issuetype":{"id":"1"},"summary":"New",`
	const doc = `"description":{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":"Words"}]}]}`
	member.want(400, "POST", issuePath, base+doc+`,"labels":[],"`+number+`":0}}`)
	member.want(201, "POST", issuePath, base+doc+`,"`+number+`":0}}`)
	const issue = issuePath + "/DEMO-1"
	member.want(400, "PUT", issue, `{"fields":{"description":{"type":"doc","version":1,"content":[{"type":"paragraph"}]}}}`)
	member.want(400, "PUT", issue, `{"update":{"`+number+`":[{"set":null}]}}`)
	equal(t, "zero", member.want(200, "GET", issue, "").at("fields", number), float64(0))
}
