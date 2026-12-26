package server

import (
	"fmt"
	"strings"
	"testing"
)

const projectFlow = "/rest/gidora/1/project/DEMO/workflow"
const flows = "/rest/api/3/workflows"
const graph = `"statuses":[{"statusReference":"3"},{"statusReference":"1"}],"transitions":[{"id":"0","name":"Start","type":"INITIAL","toStatusReference":"1"},{"id":"42","name":"Ship","type":"DIRECTED","links":[{"fromStatusReference":"1"}],"toStatusReference":"3"}]`

func TestWorkflows(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	noam.want(404, "GET", projectFlow, "")
	noam.want(404, "PUT", projectFlow, "{}")
	mei.want(403, "PUT", projectFlow, "{}")
	body := `{"workflows":[{"name":"Shipping",` + graph + `}]}`
	mei.want(403, "POST", flows+"/create", body)
	bad := ada.want(400, "POST", flows+"/create", strings.Replace(body, `"fromStatusReference":"1"`, `"fromStatusReference":"3"`, 1))
	if !strings.Contains(fmt.Sprint(bad.at("errorMessages", 0)), "Done") {
		t.Error("missing unreachable status")
	}
	ada.want(400, "POST", flows+"/create", strings.Replace(body, `"id":"42"`, `"validators":[{}],"id":"42"`, 1))
	ada.want(400, "POST", flows+"/create", strings.Replace(body, "Shipping", strings.Repeat("a", 256), 1))
	ada.want(400, "POST", flows+"/create", strings.Replace(body, "Ship\"", "Ship\\u0000\"", 1))
	mei.want(200, "GET", strings.Replace(projectFlow, "DEMO", "demo", 1), "")
	id := ada.want(200, "POST", flows+"/create", body).at("workflows", 0, "id").(string)
	mei.want(201, "POST", issuePath, newIssueBody("First"))
	const moves = issuePath + "/DEMO-1/transitions"
	mei.want(204, "POST", moves, moveTo("2"))
	put := `{"workflowId":"` + id + `"`
	ada.want(400, "PUT", projectFlow, put+`}`)
	ada.want(204, "PUT", projectFlow, put+`,"statusMappings":[{"oldStatusReference":"2","newStatusReference":"1"}]}`)
	equal(t, "workflow", mei.want(200, "GET", projectFlow, "").at("workflowId"), id)
	equal(t, "move", mei.want(200, "GET", moves, "").at("transitions", 0, "id"), "42")
	mei.want(400, "POST", moves, moveTo("3"))
	types := mei.want(200, "GET", restPath+"/project/DEMO/statuses", "")
	equal(t, "ordered statuses", types.texts(types.at(0, "statuses"), "name"), "Done, To Do")
	log := mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "")
	equal(t, "replacement", log.at("values", 1, "items", 0, "toString"), "To Do")
	ada.want(409, "DELETE", restPath+"/workflow/"+id, "")
	mei.want(201, "POST", issuePath, newIssueBody("Second"))
	mei.want(204, "POST", issuePath+"/DEMO-2/transitions", moveTo("42"))
	mei.want(400, "POST", issuePath+"/DEMO-2/transitions", moveTo("42"))
	update := `{"workflows":[{"id":"` + id + `","version":{"versionNumber":1},"defaultStatusMappings":[{"oldStatusReference":"3","newStatusReference":"1"}],"statuses":[{"statusReference":"1"}],"transitions":[{"id":"0","name":"Start","type":"INITIAL","toStatusReference":"1"}]}]}`
	ada.want(400, "POST", flows+"/update", strings.Replace(update, `"defaultStatusMappings":[{"oldStatusReference":"3","newStatusReference":"1"}],`, "", 1))
	done := make(chan int, 1)
	go func() { code, _ := mei.send("POST", moves, moveTo("42")); done <- code }()
	ada.want(200, "POST", flows+"/update", update)
	if code := <-done; code != 204 && code != 400 {
		t.Errorf("move %d", code)
	}
	ada.want(409, "POST", flows+"/update", update)
	equal(t, "remapped", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "status", "id"), "1")
}

func TestStatusAdministration(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	const path = "/rest/api/3/statuses"
	body := `{"scope":{"type":"GLOBAL"},"statuses":[{"name":" Ready ","statusCategory":"TODO"}]}`
	mei.want(403, "POST", path, body)
	ada.want(400, "POST", path, strings.Replace(body, "Ready", "123", 1))
	id := ada.want(200, "POST", path, body).at(0, "id")
	ada.want(204, "DELETE", fmt.Sprintf("%s?id=%v", path, id), "")
	ada.want(409, "DELETE", path+"?id=1", "")
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	mei.want(204, "POST", backlogPath(t, mei), `{"issues":["DEMO-1"]}`)
	ada.want(204, "PUT", path, `{"statuses":[{"id":"1","name":"Ready","statusCategory":"DONE"}]}`)
	equal(t, "returned", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("properties", "inBacklog"), false)
	equal(t, "history", mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "").at("values", 1, "items", 0, "field"), "location")
}

func TestWorkflowCatalog(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	const statuses = restPath + "/statuses"
	project := ada.want(200, "GET", restPath+"/project/DEMO", "").at("id").(string)
	noam.want(404, "GET", statuses+"/search?projectId="+project, "")
	mei.want(403, "GET", flows+"/search", "")
	body := `{"scope":{"type":"GLOBAL"},"statuses":[{"statusReference":"review","name":"Review","statusCategory":"IN_PROGRESS"}],
 "workflows":[{"name":"Single","statuses":[{"statusReference":"review","properties":{}}],
 "transitions":[{"id":"7","name":"Begin","type":"INITIAL","toStatusReference":"review","validators":[],"conditions":{}}]}]}`
	created := ada.want(200, "POST", flows+"/create", body)
	id := created.at("workflows", 0, "id").(string)
	status := created.at("statuses", 0, "id").(string)
	equal(t, "reference", created.at("workflows", 0, "statuses", 0, "statusReference"), status)
	equal(t, "lookup", mei.want(200, "GET", statuses+"?id="+status, "").at(0, "name"), "Review")
	equal(t, "inactive", ada.want(200, "GET", flows+"/search?isActive=false&queryString=sing", "").at("values", 0, "id"), id)
	original := ada.want(200, "GET", projectFlow, "").at("workflowId").(string)
	ada.want(200, "PUT", restPath+"/project/DEMO", `{"key":"SHOP"}`)
	ada.want(204, "PUT", projectFlow, `{"workflowId":"`+id+`"}`)
	read := ada.want(200, "POST", flows, `{"projectAndIssueTypes":[{"projectId":"`+project+`","issueTypeId":"1"}]}`)
	equal(t, "selected", read.at("workflows", 0, "id"), id)
	mei.want(201, "POST", issuePath, strings.Replace(newIssueBody("Start"), "DEMO", "SHOP", 1))
	equal(t, "initial", mei.want(200, "GET", issuePath+"/SHOP-1", "").at("fields", "status", "id"), status)
	ada.want(204, "PUT", projectFlow, `{"workflowId":"`+original+`","statusMappings":[{"oldStatusReference":"`+status+`","newStatusReference":"1"}]}`)
	ada.want(204, "DELETE", restPath+"/workflow/"+id, "")
	ada.want(204, "DELETE", statuses+"?id="+status, "")
}

func TestSharedWorkflowRemap(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("First"))
	mei.want(204, "POST", backlogPath(t, mei), `{"issues":["DEMO-1"]}`)
	ada.want(201, "POST", restPath+"/project", `{"key":"SHOP","name":"Shop"}`)
	ada.want(201, "POST", issuePath, strings.Replace(newIssueBody("Second"), "DEMO", "SHOP", 1))
	id := ada.want(200, "GET", projectFlow, "").at("workflowId").(string)
	update := `{"workflows":[{"id":"` + id + `","version":{"versionNumber":1},
 "statuses":[{"statusReference":"2"}],
 "transitions":[{"id":"9","name":"Begin","type":"INITIAL","toStatusReference":"2"}],
 "defaultStatusMappings":[{"oldStatusReference":"1","newStatusReference":"2"}]}]}`
	ada.want(200, "POST", flows+"/update", update)
	for _, key := range []string{"DEMO-1", "SHOP-1"} {
		got := ada.want(200, "GET", issuePath+"/"+key, "")
		equal(t, key, got.at("fields", "status", "id"), "2")
		equal(t, key, got.at("properties", "inBacklog"), false)
	}
	log := mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "")
	equal(t, "administrator", log.at("values", 1, "author", "accountId"), s.ada)
	equal(t, "status", log.at("values", 1, "items", 0, "field"), "status")
	equal(t, "place", log.at("values", 1, "items", 1, "toString"), "Board")
	mei.want(404, "GET", issuePath+"/SHOP-1", "")
}
