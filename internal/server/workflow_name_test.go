package server

import "testing"

func TestProjectWorkflowName(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	noam.want(404, "GET", projectFlow, "")
	mei.want(403, "POST", flows, "{}")
	mei.want(403, "PUT", projectFlow, "{}")
	ada.want(400, "PUT", projectFlow, `{"workflowId":12}`)
	ada.want(404, "PUT", projectFlow, `{"workflowId":"missing"}`)
	equal(t, "default", mei.want(200, "GET", projectFlow, "").at("workflowName"), "Default")
	id := ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Shipping",`+graph+`}]}`).at("workflows", 0, "id").(string)
	ada.want(204, "PUT", projectFlow, `{"workflowId":"`+id+`"}`)
	const all = "/rest/gidora/1/workflow-projects"
	mei.want(403, "GET", all, "")
	list := ada.want(200, "GET", all, "")
	equal(t, "projects", len(list.body.([]any)), 1)
	equal(t, "key", list.at(0, "key"), "DEMO")
	equal(t, "workflow", list.at(0, "workflowId"), id)
	equal(t, "assigned", mei.want(200, "GET", projectFlow, "").at("workflowName"), "Shipping")
}
