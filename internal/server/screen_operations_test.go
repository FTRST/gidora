package server

import (
	"fmt"
	"testing"
)

func TestPublishedScreens(t *testing.T) {
	t.Parallel()
	_, a, m, n, _ := newIssueSite(t)
	const screens = "/rest/api/3/screens"
	m.want(403, "GET", screens, "")
	n.want(403, "POST", screens, "{}")
	a.want(400, "POST", screens, `{"name":"bad\u0000"}`)
	id := a.want(201, "POST", screens, `{"name":"Small"}`).at("id")
	path := fmt.Sprintf("%s/%v", screens, id)
	tabs := path + "/tabs"
	first := a.want(200, "GET", tabs, "").at(0, "id")
	a.want(400, "DELETE", fmt.Sprintf("%s/%v", tabs, first), "")
	second := a.want(200, "POST", tabs, `{"name":"Details"}`).at("id")
	fields := fmt.Sprintf("%s/%v/fields", tabs, second)
	a.want(200, "POST", fields, `{"fieldId":"labels"}`)
	a.want(400, "POST", fmt.Sprintf("%s/%v/fields", tabs, first), `{"fieldId":"labels"}`)
	a.want(400, "POST", fields, `{"fieldId":"summary"}`)
	const schemes = "/rest/api/3/screenscheme"
	scheme := a.want(201, "POST", schemes, fmt.Sprintf(`{"name":"Forms","screens":{"default":1,"create":%v}}`, id)).at("id")
	a.want(400, "DELETE", path, "")
	const types = "/rest/api/3/issuetypescreenscheme"
	group := a.want(201, "POST", types, fmt.Sprintf(`{"name":"Team","issueTypeMappings":[{"issueTypeId":"default","screenSchemeId":"%v"}]}`, scheme)).at("id")
	p := a.want(200, "GET", "/rest/api/3/project/DEMO", "").at("id")
	body := fmt.Sprintf(`{"projectId":"%v","issueTypeScreenSchemeId":"%v"}`, p, group)
	n.want(403, "PUT", types+"/project", body)
	a.want(204, "PUT", types+"/project", body)
	m.want(400, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"id":"1"},"summary":"Test","description":null}}`)
	m.want(201, "POST", issuePath, newIssueBody("Test"))
	m.want(404, "GET", issuePath+"/UNKNOWN-1", "")
	equal(t, "edit", m.want(200, "GET", issuePath+"/DEMO-1/editmeta", "").at("fields", "description", "key"), "description")
	n.want(404, "GET", issuePath+"/DEMO-1", "")
}

func TestSharedScreenChoices(t *testing.T) {
	t.Parallel()
	_, a, _, n, _ := newIssueSite(t)
	const path = "/rest/gidora/1/screens"
	const groups = "/rest/api/3/issuetypescreenscheme"
	const base = "/rest/api/3/screens"
	p := a.want(200, "GET", projectPath+"/DEMO", "").at("id").(string)
	other := fmt.Sprint(a.want(201, "POST", projectPath, `{"key":"SHOP","name":"Shop"}`).at("id"))
	group := a.want(201, "POST", groups, `{"name":"Shared","issueTypeMappings":[{"issueTypeId":"default","screenSchemeId":"1"}]}`).at("id").(string)
	for _, project := range []string{p, other} {
		a.want(204, "PUT", groups+"/project", fmt.Sprintf(`{"projectId":%q,"issueTypeScreenSchemeId":%q}`, project, group))
	}
	a.want(400, "DELETE", groups+"/"+group, "")
	n.want(403, "GET", groups+"/"+group+"/project", "")
	a.want(404, "PUT", groups+"/project", `{"projectId":"999999"}`)
	a.want(404, "GET", base+"/1/tabs?projectKey=MISSING", "")
	a.want(204, "POST", path, fmt.Sprintf(`{"version":%v,"action":"create","name":"Two","tabs":[{"id":-1,"name":"Basics"},{"id":-2,"name":"More"}],"fields":[{"key":"labels","tabId":"-2","create":true,"edit":true,"page":true,"required":true}]}`, a.want(200, "GET", path, "").at("version")))
	data := a.want(200, "GET", path, "")
	id := data.at("screens", 1, "id").(string)
	body := fmt.Sprintf(`{"action":"assign","version":%v,"id":"1","overrides":{"edit":%q},"projectId":%q,"issueTypeId":""}`, data.at("version"), id, p)
	a.want(204, "POST", path, body)
	a.want(409, "POST", path, body)
	equal(t, "shared projects", a.want(200, "GET", groups+"/"+group+"/project", "").at("total"), float64(1))
	a.want(201, "POST", issuePath, newIssueBody("Unchanged create form"))
	meta := a.want(200, "GET", issuePath+"/DEMO-1/editmeta", "")
	equal(t, "edit tab", meta.at("fields", "labels", "configuration", "tab"), "More")
	equal(t, "edit only", meta.at("fields", "description"), nil)
	tabs := base + "/" + id + "/tabs"
	tab := a.want(200, "GET", tabs, "").at(1, "id")
	a.want(204, "DELETE", fmt.Sprintf("%s/%v", tabs, tab), "")
	equal(t, "kept", a.want(200, "GET", issuePath+"/DEMO-1/editmeta", "").at("fields", "labels", "required"), true)
}
