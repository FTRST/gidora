package server

import (
	"fmt"
	"strings"
	"testing"
)

const moveScreens = "/rest/gidora/1/screens"

func screenedGraph(id string) string {
	return strings.Replace(graph, `"id":"42"`, `"transitionScreen":{"ruleKey":"system:transition-screen","parameters":{"screenId":"`+id+`"}},"id":"42"`, 1)
}

func TestTransitionScreens(t *testing.T) {
	t.Parallel()
	site, a, m, n, _ := newIssueSite(t)
	number := addField(a, "float")
	a.want(204, "POST", moveScreens, fmt.Sprintf(`{"version":2,"action":"create","name":"Release","fields":[
 {"key":"labels","create":false,"edit":true,"page":false,"required":true},
 {"key":%q,"create":false,"edit":true,"page":false,"required":true},
 {"key":"assignee","create":false,"edit":true,"page":false,"required":true},
 {"key":"reporter","create":false,"edit":true,"page":false,"required":false},
 {"key":"priority","create":true,"edit":false,"page":true,"required":false}]}`, number))
	id := a.want(200, "GET", moveScreens, "").at("screens", 1, "id").(string)
	body := `{"workflows":[{"name":"Shipping",` + screenedGraph(id) + `}]}`
	for _, bad := range []string{
		strings.Replace(body, "system:transition-screen", "other", 1),
		strings.Replace(body, "screenId", "other", 1),
		strings.Replace(body, "screenId", `extra":"1","screenId`, 1),
		strings.Replace(body, screenedGraph(id), screenedGraph("999999"), 1),
		strings.Replace(body, screenedGraph(id), strings.Replace(graph, `"id":"0"`, `"transitionScreen":{"ruleKey":"system:transition-screen","parameters":{"screenId":"1"}},"id":"0"`, 1), 1),
	} {
		a.want(400, "POST", flows+"/create", bad)
	}
	flow := a.want(200, "POST", flows+"/create", body).at("workflows", 0, "id").(string)
	update := `{"workflows":[{"id":"` + flow + `","version":{"versionNumber":1},` + graph + `}]}`
	equal(t, "kept", a.want(200, "POST", flows+"/update", update).at("workflows", 0, "transitions", 1, "transitionScreen", "parameters", "screenId"), id)
	a.want(204, "PUT", projectFlow, `{"workflowId":"`+flow+`"}`)
	remove := `{"version":3,"action":"delete","id":"` + id + `"}`
	if !strings.Contains(fmt.Sprint(a.want(409, "POST", moveScreens, remove).at("errorMessages", 0)), "Shipping") {
		t.Fatal("missing workflow name")
	}
	const issue = issuePath + "/DEMO-1"
	const path = issue + "/transitions"
	const expand = path + "?expand=transitions.fields"
	m.want(201, "POST", issuePath, newIssueBody("One"))
	n.want(404, "GET", expand, "")
	n.want(404, "POST", path, moveTo("42"))
	role := fmt.Sprint(a.want(200, "POST", restPath+"/role", `{"name":"Release"}`).at("id"))
	allow(a, role, "BROWSE_PROJECTS", "TRANSITION_ISSUES", "ASSIGNABLE_USER")
	a.want(204, "PUT", demoMembers+"/"+site.mei+"?role=Release", "")
	meta := m.want(200, "GET", expand, "")
	equal(t, "screen", meta.at("transitions", 0, "hasScreen"), true)
	equal(t, "only allowed", len(meta.at("transitions", 0, "fields").(map[string]any)), 2)
	equal(t, "required", meta.at("transitions", 0, "fields", number, "required"), true)
	const start = `{"transition":{"id":"42"}`
	for _, key := range []string{"assignee", "priority", "reporter", "summary"} {
		if m.want(400, "POST", path, start+`,"fields":{"`+key+`":null}}`).at("errors", key) == nil {
			t.Fatal(key)
		}
	}
	if m.want(400, "POST", path, moveTo("42")).at("errors", "assignee") == nil {
		t.Fatal("missing assignment error")
	}
	a.want(204, "PUT", issue+"/assignee", `{"accountId":"`+site.mei+`"}`)
	give(a, "ASSIGN_ISSUES", "assignee", "")
	equal(t, "the assignee may assign", len(m.want(200, "GET", expand, "").at("transitions", 0, "fields").(map[string]any)), 3)
	m.want(400, "POST", path, start+`,"update":{"labels":[{"set":[],"add":"ready"}]}}`)
	m.want(400, "POST", path, start+`,"fields":{"labels":[]},"update":{"labels":[{"add":"ready"}]}}`)
	const labels = `,"update":{"labels":[{"add":"ready"}]}`
	m.want(400, "POST", path, start+labels+`,"fields":{"`+number+`":"bad"}}`)
	unchanged := m.want(200, "GET", issue, "")
	equal(t, "unchanged labels", len(unchanged.at("fields", "labels").([]any)), 0)
	equal(t, "unchanged status", unchanged.at("fields", "status", "id"), "1")
	m.want(204, "POST", path, start+labels+`,"fields":{"`+number+`":0}}`)
	saved := m.want(200, "GET", issue, "")
	equal(t, "status", saved.at("fields", "status", "id"), "3")
	equal(t, "number", saved.at("fields", number), 0.0)
	equal(t, "label", saved.at("fields", "labels", 0), "ready")
	log := m.want(200, "GET", issue+"/changelog", "")
	equal(t, "one more entry", log.at("total"), 2.0)
	equal(t, "together", len(log.at("values", 1, "items").([]any)) >= 3, true)
	a.want(201, "POST", issuePath, newIssueBody("Existing"))
	a.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"labels":["ok"],"assignee":{"accountId":"`+site.mei+`"},"`+number+`":0}}`)
	m.want(400, "POST", issuePath+"/DEMO-2/transitions", start+`,"fields":{"`+number+`":null}}`)
	m.want(204, "POST", issuePath+"/DEMO-2/transitions", moveTo("42"))
	update = strings.Replace(update, `"versionNumber":1`, `"versionNumber":2`, 1)
	a.want(200, "POST", flows+"/update", strings.Replace(update, `"id":"42"`, `"transitionScreen":null,"id":"42"`, 1))
	a.want(204, "POST", moveScreens, remove)
}

func TestDeleteTransitionScreenWhileSaving(t *testing.T) {
	t.Parallel()
	_, a, _, _, _ := newIssueSite(t)
	a.want(204, "POST", moveScreens, `{"version":1,"action":"create","name":"Release","fields":[]}`)
	id := a.want(200, "GET", moveScreens, "").at("screens", 1, "id").(string)
	done := make(chan int, 1)
	go func() {
		code, _ := a.send("POST", flows+"/create", `{"workflows":[{"name":"Shipping",`+screenedGraph(id)+`}]}`)
		done <- code
	}()
	removed, _ := a.send("POST", moveScreens, `{"version":2,"action":"delete","id":"`+id+`"}`)
	if saved := <-done; !(saved == 200 && removed == 409 || saved == 400 && removed == 204) {
		t.Fatalf("save %d delete %d", saved, removed)
	}
}
