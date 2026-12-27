package server

import (
	"fmt"
	"testing"
)

func TestWorkflowSchemes(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	const path = restPath + "/workflowscheme"
	mei.want(403, "POST", path, `{"name":"Pair"}`)
	noam.want(404, "GET", projectFlow, "")
	ada.want(400, "POST", path, `{"name":"bad\u0000"}`)
	ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Shipping",`+graph+`}]}`)
	id := fmt.Sprint(ada.want(201, "POST", path, `{"name":"Pair","issueTypeMappings":{"1":"Shipping"}}`).at("id"))
	mei.want(201, "POST", issuePath, newIssueBody("First"))
	const moves = issuePath + "/DEMO-1/transitions"
	mei.want(204, "POST", moves, moveTo("2"))
	project := fmt.Sprint(ada.want(200, "GET", restPath+"/project/DEMO", "").at("id"))
	body := `{"projectId":"` + project + `","targetSchemeId":"` + id + `"`
	noam.want(404, "POST", path+"/project/switch", body+"}")
	mei.want(403, "POST", path+"/project/switch", body+"}")
	ada.want(400, "POST", path+"/project/switch", body+"}")
	equal(t, "unchanged", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "status", "id"), "2")
	ada.want(204, "POST", path+"/project/switch", body+`,"mappingsByIssueTypeOverride":[{"issueTypeId":"1","statusMappings":[{"oldStatusId":"2","newStatusId":"1"}]}]}`)
	equal(t, "own workflow", mei.want(200, "GET", moves, "").at("transitions", 0, "id"), "42")
	ada.want(409, "DELETE", path+"/"+id, "")
	ada.want(409, "PUT", path+"/"+id, `{"name":"Changed"}`)

	ada.want(400, "PUT", path+"/"+id, `{"updateDraftIfNeeded":true}`)
	equal(t, "mapped status", mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "").at("values", 1, "items", 0, "toString"), "To Do")
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"issuetype":{"id":"2"}}}`)
	mei.want(204, "POST", moves, moveTo("2"))
	mei.want(400, "PUT", issuePath+"/DEMO-1", `{"fields":{"issuetype":{"id":"1","statusId":"2"}}}`)
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"issuetype":{"id":"1"}}}`)
	equal(t, "fallback", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "status", "id"), "1")
	update := `{"id":"` + id + `","name":"Shared","description":"","version":{"id":"` + id + `","versionNumber":1},"workflowsForIssueTypes":[]}`
	ada.want(200, "POST", path+"/update", update)
	ada.want(409, "POST", path+"/update", update)
	mei.want(204, "POST", moves, moveTo("2"))
}

func TestSharedSchemeIncludesRestrictedIssues(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	const path = restPath + "/workflowscheme"
	ada.want(201, "POST", projectPath, `{"name":"Second","key":"NEXT"}`)
	flow := ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Shipping",`+graph+`}]}`).at("workflows", 0, "id").(string)
	id := fmt.Sprint(ada.want(201, "POST", path, `{"name":"Together"}`).at("id"))
	for _, key := range []string{"DEMO", "NEXT"} {
		p := ada.want(200, "GET", projectPath+"/"+key, "").at("id").(string)
		ada.want(204, "PUT", path+"/project", `{"workflowSchemeId":"`+id+`","projectId":"`+p+`"}`)
		ada.want(201, "POST", issuePath, `{"fields":{"project":{"key":"`+key+`"},"issuetype":{"id":"1"},"summary":"Check"}}`)
		ada.want(204, "POST", issuePath+"/"+key+"-1/transitions", moveTo("2"))
	}
	_, level := secureDemo(ada, `{"name":"Private","members":[]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"security":{"id":"`+level+`"}}}`)
	mei.want(404, "GET", issuePath+"/DEMO-1", "")
	change := `{"id":"` + id + `","workflowsForIssueTypes":[{"workflowId":"` + flow + `","issueTypeIds":["1"]}]`
	needs := ada.want(200, "POST", path+"/update/mappings", change+"}")
	equal(t, "missing", needs.at("statusMappingsByIssueTypes", 0, "statusIds", 0), "2")
	change += `,"name":"Together","description":"","version":{"id":"` + id + `","versionNumber":1}`
	ada.want(400, "POST", path+"/update", change+"}")
	ada.want(200, "POST", path+"/update", change+`,"statusMappingsByWorkflows":[{"oldWorkflowId":"00000000-0000-4000-8000-000000000001","newWorkflowId":"`+flow+`","statusMappings":[{"oldStatusId":"2","newStatusId":"1"}]}]}`)
	for _, key := range []string{"DEMO", "NEXT"} {
		equal(t, "mapped", ada.want(200, "GET", issuePath+"/"+key+"-1", "").at("fields", "status", "id"), "1")
	}
	mei.want(404, "GET", issuePath+"/DEMO-1", "")
	board := mei.want(200, "GET", "/rest/gidora/1/project/DEMO/board-columns", "")
	equal(t, "union", len(board.at("columns").([]any)), 3)
}
