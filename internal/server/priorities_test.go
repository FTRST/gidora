package server

import (
	"fmt"
	"strings"
	"testing"
)

const (
	a10PriorityPath = restPath + "/priority"
	a10SchemePath   = restPath + "/priorityscheme"
)

func a10AddPriority(ada *client, body string) string {
	ada.site.t.Helper()
	return ada.want(201, "POST", a10PriorityPath, body).at("id").(string)
}

func a10AddScheme(ada *client, body string) string {
	ada.site.t.Helper()
	return ada.want(201, "POST", a10SchemePath, body).at("id").(string)
}

func a10PriorityField(t *testing.T, meta reply) map[string]any {
	t.Helper()
	for _, entry := range meta.at("fields").([]any) {
		field := entry.(map[string]any)
		if field["key"] == "priority" {
			return field
		}
	}
	t.Fatal("no priority field")
	return nil
}

func a10Names(t *testing.T, list any, key string) string {
	t.Helper()
	return reply{t: t, body: list}.texts(list, key)
}

func TestA10PrioritiesBasics(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	const one = a10PriorityPath + "/3"

	for _, r := range [][3]string{
		{"POST", a10PriorityPath, `{"name":"Risk","statusColor":"#fff"}`},
		{"PUT", one, `{"name":"Medium"}`},
		{"DELETE", a10PriorityPath + "/1?replaceWith=2", ""},
		{"PUT", a10PriorityPath + "/move", `{"ids":["1"],"position":"First"}`},
		{"PUT", a10PriorityPath + "/default", `{"id":"3"}`},
		{"GET", a10SchemePath, ""},
		{"POST", a10SchemePath, `{"name":"Few","priorityIds":[1]}`},
		{"PUT", a10SchemePath + "/1", `{"name":"Few"}`},
		{"DELETE", a10SchemePath + "/2", ""},
		{"GET", a10SchemePath + "/1/priorities", ""},
		{"GET", a10SchemePath + "/1/projects", ""},
		{"GET", a10SchemePath + "/priorities/available?schemeId=1", ""},
		{"GET", "/rest/gidora/1/priorities", ""},
	} {
		ada.site.anonymous().want(401, r[0], r[1], r[2])
		mei.want(403, r[0], r[1], r[2])
	}
	ada.site.anonymous().want(401, "GET", a10PriorityPath+"/search", "")
	ada.site.anonymous().want(401, "GET", one, "")
	mei.want(200, "GET", a10PriorityPath+"/search", "")
	mei.want(200, "GET", one, "")

	got := mei.want(200, "GET", one, "")
	equal(t, "name", got.at("name"), "Medium")
	equal(t, "colour", got.at("statusColor"), "#b54708")
	equal(t, "icon", got.at("avatarId"), 3.0)
	equal(t, "default", got.at("isDefault"), true)
	equal(t, "id", got.at("id"), "3")
	mei.want(404, "GET", a10PriorityPath+"/9", "")
	mei.want(404, "GET", a10PriorityPath+"/x", "")

	for body, field := range map[string]string{
		`{}`: "name", `{"name":" ","statusColor":"#fff"}`: "name", `{"name":"a\nb","statusColor":"#fff"}`: "name",
		`{"name":"10001","statusColor":"#fff"}`: "name", `{"name":"` + strings.Repeat("ä", 61) + `","statusColor":"#fff"}`: "name",
		`{"name":"x","description":"` + strings.Repeat("a", 256) + `","statusColor":"#fff"}`: "description",
		`{"name":"x"}`: "statusColor", `{"name":"x","statusColor":"red"}`: "statusColor",
		`{"name":"x","statusColor":"#12"}`: "statusColor", `{"name":"x","statusColor":"fff"}`: "statusColor",
		`{"name":"x","statusColor":"#fff","avatarId":0}`: "avatarId", `{"name":"x","statusColor":"#fff","avatarId":7}`: "avatarId",
		`{"name":"x","statusColor":"#fff","iconUrl":"/images/icons/priorities/blocker.png"}`: "iconUrl",
	} {
		if ada.want(400, "POST", a10PriorityPath, body).at("errors", field) == nil {
			t.Errorf("%s: no error for %s", body, field)
		}
	}
	ada.want(400, "POST", a10PriorityPath, `{"name":"x","statusColor":"#fff","extra":1}`)
	ada.want(409, "POST", a10PriorityPath, `{"name":"medium","statusColor":"#fff"}`)
	id := a10AddPriority(ada, `{"name":" Incident ","description":"Urgent","statusColor":"#123","avatarId":2}`)
	created := ada.want(200, "GET", a10PriorityPath+"/"+id, "")
	equal(t, "trimmed name", created.at("name"), "Incident")
	equal(t, "description", created.at("description"), "Urgent")
	equal(t, "colour", created.at("statusColor"), "#123")
	equal(t, "icon", created.at("avatarId"), 2.0)
	equal(t, "not default", created.at("isDefault"), false)

	ada.want(409, "PUT", a10PriorityPath+"/"+id, `{"name":"medium"}`)
	ada.want(400, "PUT", a10PriorityPath+"/"+id, `{"avatarId":7}`)
	ada.want(400, "PUT", a10PriorityPath+"/"+id, `{"iconUrl":"/images/icons/priorities/blocker.png"}`)
	ada.want(404, "PUT", a10PriorityPath+"/999", `{"name":"Other"}`)
	ada.want(204, "PUT", a10PriorityPath+"/"+id, `{"name":"Incident two","description":"","statusColor":"#AABBCC","avatarId":6}`)
	changed := ada.want(200, "GET", a10PriorityPath+"/"+id, "")
	equal(t, "new name", changed.at("name"), "Incident two")
	equal(t, "new colour", changed.at("statusColor"), "#AABBCC")
	equal(t, "new icon", changed.at("avatarId"), 6.0)

	// A priority that no scheme offers can be deleted without a replacement.
	solo := a10AddPriority(ada, `{"name":"Solo","statusColor":"#fff"}`)
	task := ada.want(303, "DELETE", a10PriorityPath+"/"+solo, "")
	equal(t, "task status", task.at("status"), "COMPLETE")
	equal(t, "task progress", task.at("progress"), 100.0)
	ada.want(404, "DELETE", a10PriorityPath+"/"+solo, "")
	noam.want(404, "GET", a10PriorityPath+"/"+solo, "")
}

func TestA10PriorityVisibilityAndSearch(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	incident := a10AddPriority(ada, `{"name":"Incident","statusColor":"#c00","avatarId":4}`)
	demo := projectID(ada, "DEMO")

	// Nobody who can't see a project that offers it learns its name.
	mei.want(404, "GET", a10PriorityPath+"/"+incident, "")
	noam.want(404, "GET", a10PriorityPath+"/"+incident, "")
	equal(t, "seen by admin", ada.want(200, "GET", a10PriorityPath+"/"+incident, "").at("name"), "Incident")
	page := mei.want(200, "GET", a10PriorityPath+"/search", "")
	equal(t, "known names", page.texts(page.at("values"), "name"), "Highest, High, Medium, Low, Lowest")
	outsider := noam.want(200, "GET", a10PriorityPath+"/search", "")
	equal(t, "still the five", outsider.texts(outsider.at("values"), "name"), "Highest, High, Medium, Low, Lowest")
	equal(t, "search by name", mei.want(200, "GET", a10PriorityPath+"/search?priorityName=incident", "").at("total"), 0.0)
	only := mei.want(200, "GET", a10PriorityPath+"/search?onlyDefault=true", "")
	equal(t, "only default", only.texts(only.at("values"), "name"), "Medium")
	equal(t, "by project", mei.want(200, "GET", a10PriorityPath+"/search?projectId="+demo, "").at("total"), 5.0)
	equal(t, "hidden project", noam.want(200, "GET", a10PriorityPath+"/search?projectId="+demo, "").at("total"), 0.0)
	same(t, "suggested to mei", mei.suggested("priority", "incid"))
	same(t, "suggested to admin", ada.suggested("priority", "incid"), "Incident")
	same(t, "existing suggestions", mei.suggested("priority", "LOW"), "Low", "Lowest")
	unknown := mei.want(400, "POST", searchPath, searchBody(`priority = "Made up thing!!"`)).at("errorMessages", 0)
	equal(t, "private name", mei.want(400, "POST", searchPath, searchBody(`priority = Incident`)).at("errorMessages", 0), unknown)

	// An issue can't take a priority that its project doesn't offer.
	mei.want(400, "POST", issuePath, fmt.Sprintf(`{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"No priority","priority":{"id":%q}}}`, incident))
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	equal(t, "default", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "priority", "name"), "Medium")
	equal(t, "search by name", mei.want(200, "POST", countPath, searchBody("priority = Medium")).at("count"), 1.0)
	equal(t, "search by id", mei.want(200, "POST", countPath, searchBody("priority = 3")).at("count"), 1.0)
	mei.want(400, "PUT", issuePath+"/DEMO-1", `{"fields":{"priority":{"id":"`+incident+`"}}}`)

	// Offering it in the default scheme lets everyone with a project there know it.
	ada.want(204, "PUT", a10SchemePath+"/1", `{"priorities":{"add":{"ids":[`+incident+`]}}}`)
	mei.want(200, "GET", a10PriorityPath+"/"+incident, "")
	same(t, "suggested now", mei.suggested("priority", "incid"), "Incident")
	noam.want(404, "GET", a10PriorityPath+"/"+incident, "")
	same(t, "suggested to an outsider", noam.suggested("priority", "incid"))
	equal(t, "search now", mei.want(200, "POST", countPath, searchBody("priority = Incident")).at("count"), 0.0)
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"priority":{"id":"`+incident+`"}}}`)
	equal(t, "search after change", mei.want(200, "POST", countPath, searchBody("priority = Incident")).at("count"), 1.0)
	log := mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "")
	equal(t, "history field", log.at("values", 0, "items", 0, "field"), "priority")
	equal(t, "history from", log.at("values", 0, "items", 0, "fromString"), "Medium")
	equal(t, "history to", log.at("values", 0, "items", 0, "toString"), "Incident")
	equal(t, "history to ID", log.at("values", 0, "items", 0, "to"), incident)
}

func TestA10PrioritySchemesAndRules(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	demo := projectID(ada, "DEMO")
	incident := a10AddPriority(ada, `{"name":"Incident","statusColor":"#c00"}`)

	for body, field := range map[string]string{
		`{}`: "name", `{"name":"Few"}`: "priorityIds", `{"name":"Few","priorityIds":[]}`: "priorityIds",
		`{"name":"Few","priorityIds":[1,1]}`: "priorityIds", `{"name":"Few","priorityIds":[999]}`: "priorityIds",
		`{"name":"Few","priorityIds":[1],"defaultPriorityId":2}`:        "defaultPriorityId",
		`{"name":"Few","priorityIds":[1],"mappings":{}}`:                "mappings",
		`{"name":"Few","priorityIds":[1],"projectIds":[999]}`:           "projectIds",
		`{"name":"Few","priorityIds":[1],"projectIds":[1,1]}`:           "projectIds",
		`{"name":"` + strings.Repeat("x", 256) + `","priorityIds":[1]}`: "name",
	} {
		if ada.want(400, "POST", a10SchemePath, body).at("errors", field) == nil {
			t.Errorf("%s: no error for %s", body, field)
		}
	}
	custom := a10AddScheme(ada, fmt.Sprintf(`{"name":"Custom","description":"For incidents","priorityIds":[1,%s],"defaultPriorityId":%s}`, incident, incident))
	ada.want(409, "POST", a10SchemePath, fmt.Sprintf(`{"name":"CUSTOM","priorityIds":[1]}`))

	page := ada.want(200, "GET", a10SchemePath, "")
	equal(t, "schemes by name", page.texts(page.at("values"), "name"), "Custom, Default priority scheme")
	equal(t, "default priority", page.at("values", 0, "defaultPriorityId"), incident)
	equal(t, "not default", page.at("values", 0, "isDefault"), false)
	equal(t, "priorities in order", page.texts(page.at("values", 0, "priorities", "values"), "name"), "Highest, Incident")
	equal(t, "default flag", page.at("values", 0, "priorities", "values", 1, "isDefault"), true)
	equal(t, "filters name", ada.want(200, "GET", a10SchemePath+"?schemeName=cust", "").at("total"), 1.0)
	equal(t, "filters id", ada.want(200, "GET", a10SchemePath+"?schemeId="+custom, "").at("total"), 1.0)
	equal(t, "filters priority", ada.want(200, "GET", a10SchemePath+"?priorityId="+incident, "").at("total"), 1.0)
	equal(t, "only default", ada.want(200, "GET", a10SchemePath+"?onlyDefault=true", "").at("total"), 1.0)
	equal(t, "ignores expand", ada.want(200, "GET", a10SchemePath+"?expand=projects", "").at("total"), 2.0)
	ada.want(400, "GET", a10SchemePath+"?priorityId=x", "")
	ada.want(400, "GET", a10SchemePath+"?schemeId=x", "")

	list := ada.want(200, "GET", a10SchemePath+"/"+custom+"/priorities", "")
	equal(t, "scheme priorities", list.texts(list.at("values"), "name"), "Highest, Incident")
	equal(t, "sequence", list.at("values", 1, "sequence"), "2")
	equal(t, "default in list", list.at("values", 1, "isDefault"), true)
	available := ada.want(200, "GET", a10SchemePath+"/priorities/available?schemeId="+custom+"&query=low", "")
	equal(t, "available", available.texts(available.at("values"), "name"), "Low, Lowest")
	equal(t, "excluded", ada.want(200, "GET", a10SchemePath+"/priorities/available?schemeId="+custom+"&exclude=4", "").at("total"), 3.0)
	equal(t, "no projects yet", ada.want(200, "GET", a10SchemePath+"/"+custom+"/projects", "").at("total"), 0.0)
	ada.want(400, "GET", a10SchemePath+"/priorities/available", "")
	ada.want(404, "GET", a10SchemePath+"/999/priorities", "")
	ada.want(404, "GET", a10SchemePath+"/999/projects", "")
	ada.want(400, "GET", a10SchemePath+"/x/priorities", "")

	// Updates keep what they leave out, and refuse mappings.
	for body, field := range map[string]string{
		`{"mappings":{"in":{"1":2}}}`: "mappings", `{"priorities":{"add":{"ids":[1]}}}`: "priorities",
		`{"priorities":{"remove":{"ids":[2]}}}`: "priorities", `{"defaultPriorityId":2}`: "defaultPriorityId",
		`{"name":"` + strings.Repeat("x", 256) + `"}`: "name",
	} {
		if ada.want(400, "PUT", a10SchemePath+"/"+custom, body).at("errors", field) == nil {
			t.Errorf("%s: no error for %s", body, field)
		}
	}
	ada.want(404, "PUT", a10SchemePath+"/999", `{"name":"Other"}`)
	ada.want(400, "PUT", a10SchemePath+"/x", `{"name":"Other"}`)
	ada.want(204, "PUT", a10SchemePath+"/"+custom, `{"name":"Incidents","description":"Changed"}`)
	equal(t, "renamed", ada.want(200, "GET", a10SchemePath+"?schemeId="+custom, "").at("values", 0, "name"), "Incidents")

	// Assigning a project needs all its issues' priorities in the scheme.
	issue := newTask(mei, "DEMO", "Task", `,"priority":{"id":"2"}`)
	ada.want(400, "PUT", a10SchemePath+"/1", `{"priorities":{"remove":{"ids":[2]}}}`)
	equal(t, "in the way", ada.want(400, "PUT", a10SchemePath+"/"+custom, fmt.Sprintf(`{"projects":{"add":{"ids":[%s]}}}`, demo)).at("errors", "issues"), "1")
	narrow := a10AddScheme(ada, `{"name":"Narrow","priorityIds":[1]}`)
	equal(t, "in the way", ada.want(400, "PUT", a10SchemePath+"/"+narrow, fmt.Sprintf(`{"projects":{"add":{"ids":[%s]}}}`, demo)).at("errors", "issues"), "1")
	mei.want(204, "PUT", issuePath+"/"+issue, `{"fields":{"priority":{"id":"1"}}}`)
	ada.want(204, "PUT", a10SchemePath+"/"+narrow, fmt.Sprintf(`{"projects":{"add":{"ids":[%s]}}}`, demo))
	meta := a10PriorityField(t, mei.want(200, "GET", issuePath+"/createmeta/DEMO/issuetypes/1?maxResults=100", ""))
	equal(t, "offered priorities", a10Names(t, meta["allowedValues"], "name"), "Highest")
	equal(t, "default priority", meta["defaultValue"].(map[string]any)["name"], "Highest")
	equal(t, "has default", meta["hasDefaultValue"], true)
	key := mei.want(201, "POST", issuePath, newIssueBody("Default")).at("key").(string)
	equal(t, "new issue default", mei.want(200, "GET", issuePath+"/"+key, "").at("fields", "priority", "name"), "Highest")
	equal(t, "last priority", ada.want(400, "PUT", a10SchemePath+"/"+narrow, `{"priorities":{"remove":{"ids":[1]}}}`).at("errors", "issues"), "2")
	ada.want(204, "PUT", a10SchemePath+"/"+narrow, fmt.Sprintf(`{"projects":{"remove":{"ids":[%s]}}}`, demo))
	equal(t, "back to default scheme", len(ada.want(200, "GET", a10SchemePath+"/"+custom+"/projects", "").at("values").([]any)), 0)

	// Projects in the trash refuse changes, and deleting their scheme too.
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	equal(t, "in the trash", ada.want(409, "PUT", a10SchemePath+"/1", `{"priorities":{"remove":{"ids":[1]}}}`).at("errors", "trash"), "DEMO")
	equal(t, "scheme in the trash", ada.want(409, "PUT", a10SchemePath+"/"+custom, fmt.Sprintf(`{"projects":{"add":{"ids":[%s]}}}`, s.trashed("DEMO"))).at("errors", "trash"), "DEMO")
	ada.want(200, "POST", restorePath(s.trashed("DEMO")), `{}`)
	ada.want(204, "PUT", a10SchemePath+"/"+custom, fmt.Sprintf(`{"projects":{"add":{"ids":[%s]}}}`, demo))
	ada.want(400, "DELETE", a10SchemePath+"/1", "")
	ada.want(400, "DELETE", a10SchemePath+"/"+custom, "")
	ada.want(204, "PUT", a10SchemePath+"/"+custom, fmt.Sprintf(`{"projects":{"remove":{"ids":[%s]}}}`, demo))
	ada.want(204, "DELETE", a10SchemePath+"/"+custom, "")
	ada.want(404, "DELETE", a10SchemePath+"/"+custom, "")
	ada.want(404, "GET", a10SchemePath+"/"+custom+"/priorities", "")
}

func TestA10DeletePriorityReplacement(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	demo := projectID(ada, "DEMO")
	incident := a10AddPriority(ada, `{"name":"Incident","statusColor":"#c00"}`)
	custom := a10AddScheme(ada, fmt.Sprintf(`{"name":"Custom","priorityIds":[1,2,3,4,5,%s],"defaultPriorityId":%s}`, incident, incident))
	ada.want(204, "PUT", a10SchemePath+"/"+custom, fmt.Sprintf(`{"projects":{"add":{"ids":[%s]}}}`, demo))
	issue := newTask(mei, "DEMO", "Task", `,"priority":{"id":"`+incident+`"}`)

	missing := ada.want(400, "DELETE", a10PriorityPath+"/"+incident, "")
	equal(t, "message", missing.at("errorMessages", 0), "The newPriority has to be provided.")
	ada.want(400, "DELETE", a10PriorityPath+"/"+incident+"?replaceWith="+incident, "")
	ada.want(400, "DELETE", a10PriorityPath+"/"+incident+"?replaceWith=999", "")
	other := a10AddPriority(ada, `{"name":"Other","statusColor":"#090"}`)
	lacking := ada.want(400, "DELETE", a10PriorityPath+"/"+incident+"?replaceWith="+other, "")
	if !strings.Contains(fmt.Sprint(lacking.at("errors", "projects")), "DEMO") || !strings.Contains(fmt.Sprint(lacking.at("errors", "projects")), "1") {
		t.Errorf("no project and count in %v", lacking.body)
	}
	equal(t, "in the way", lacking.at("errors", "issues"), "1")

	task := ada.want(303, "DELETE", a10PriorityPath+"/"+incident+"?replaceWith=2", "")
	equal(t, "task status", task.at("status"), "COMPLETE")
	equal(t, "task progress", task.at("progress"), 100.0)
	ada.want(404, "GET", a10PriorityPath+"/"+incident, "")
	equal(t, "issue priority", mei.want(200, "GET", issuePath+"/"+issue, "").at("fields", "priority", "name"), "High")
	log := mei.want(200, "GET", issuePath+"/"+issue+"/changelog", "")
	equal(t, "history field", log.at("values", 0, "items", 0, "field"), "priority")
	equal(t, "history from", log.at("values", 0, "items", 0, "fromString"), "Incident")
	equal(t, "history to", log.at("values", 0, "items", 0, "toString"), "High")
	equal(t, "history from ID", log.at("values", 0, "items", 0, "from"), incident)
	equal(t, "history to ID", log.at("values", 0, "items", 0, "to"), "2")
	equal(t, "scheme default follows", ada.want(200, "GET", a10SchemePath+"?schemeId="+custom, "").at("values", 0, "defaultPriorityId"), "2")
	remaining := ada.want(200, "GET", a10SchemePath+"/"+custom+"/priorities", "")
	equal(t, "scheme priorities", remaining.texts(remaining.at("values"), "name"), "Highest, High, Medium, Low, Lowest")

	// A scheme default without a replacement becomes none.
	temp := a10AddPriority(ada, `{"name":"Temp","statusColor":"#333"}`)
	defaults := a10AddScheme(ada, fmt.Sprintf(`{"name":"Defaults","priorityIds":[1,%s],"defaultPriorityId":%s}`, temp, temp))
	ada.want(303, "DELETE", a10PriorityPath+"/"+temp, "")
	equal(t, "no default", ada.want(200, "GET", a10SchemePath+"?schemeId="+defaults, "").at("values", 0, "defaultPriorityId"), nil)

	// The last priority of a scheme can't go.
	solo := a10AddPriority(ada, `{"name":"Solo","statusColor":"#777"}`)
	a10AddScheme(ada, fmt.Sprintf(`{"name":"One","priorityIds":[%s]}`, solo))
	equal(t, "last priority", ada.want(400, "DELETE", a10PriorityPath+"/"+solo, "").at("errors", "schemes"), "One")

	// Issues in deleted projects refuse the deletion.
	mei.want(201, "POST", issuePath, newIssueBody("Keep high"))
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	equal(t, "in the trash", ada.want(409, "DELETE", a10PriorityPath+"/2?replaceWith=1", "").at("errors", "trash"), "DEMO")
	ada.want(200, "POST", restorePath(s.trashed("DEMO")), `{}`)
}

func TestA10MovePrioritiesOrder(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	incident := a10AddPriority(ada, `{"name":"Incident","statusColor":"#c00"}`)
	ada.want(204, "PUT", a10SchemePath+"/1", fmt.Sprintf(`{"priorities":{"add":{"ids":[%s]}}}`, incident))
	newTask(mei, "DEMO", "Task", `,"priority":{"id":"1"}`)
	newTask(mei, "DEMO", "Task", `,"priority":{"id":"`+incident+`"}`)
	newTask(mei, "DEMO", "Task", `,"priority":{"id":"5"}`)
	keys := func() string {
		page := mei.want(200, "POST", searchPath, `{"jql":"project = DEMO ORDER BY priority ASC","fields":["key"]}`)
		return page.texts(page.at("issues"), "key")
	}
	equal(t, "initial order", keys(), "DEMO-2, DEMO-3, DEMO-1")
	ada.want(204, "PUT", a10PriorityPath+"/move", fmt.Sprintf(`{"ids":[%q],"position":"First"}`, incident))
	equal(t, "moved first", keys(), "DEMO-3, DEMO-1, DEMO-2")
	list := ada.want(200, "GET", a10SchemePath+"/1/priorities", "")
	equal(t, "scheme order", list.texts(list.at("values"), "name"), "Incident, Highest, High, Medium, Low, Lowest")
	equal(t, "first sequence", list.at("values", 0, "sequence"), "1")
	equal(t, "default still Medium", list.at("values", 3, "isDefault"), true)
	page := ada.want(200, "GET", a10SchemePath, "")
	equal(t, "every scheme follows", page.texts(page.at("values", 0, "priorities", "values"), "name"), "Incident, Highest, High, Medium, Low, Lowest")
	ada.want(204, "PUT", a10PriorityPath+"/move", fmt.Sprintf(`{"ids":[%q],"after":"2"}`, incident))
	equal(t, "moved after High", keys(), "DEMO-3, DEMO-2, DEMO-1")
	list = ada.want(200, "GET", a10SchemePath+"/1/priorities", "")
	equal(t, "scheme order after High", list.texts(list.at("values"), "name"), "Highest, High, Incident, Medium, Low, Lowest")
	ada.want(204, "PUT", a10PriorityPath+"/move", `{"ids":["5"],"position":"First"}`)
	same(t, "suggestions follow", mei.suggested("priority", "low"), "Lowest", "Low")

	for _, bad := range []string{`{}`, `{"ids":[]}`, `{"ids":["1"]}`, `{"ids":["1"],"after":"1","position":"First"}`,
		`{"ids":["1","1"],"position":"First"}`, `{"ids":["1"],"after":"1"}`, `{"ids":["1"],"position":"Second"}`,
		`{"ids":["999"],"position":"First"}`, `{"ids":["1"],"after":"999"}`} {
		ada.want(400, "PUT", a10PriorityPath+"/move", bad)
	}
	ada.want(400, "PUT", a10PriorityPath+"/default", `{}`)
	ada.want(400, "PUT", a10PriorityPath+"/default", `{"id":"999"}`)
	ada.want(204, "PUT", a10PriorityPath+"/default", `{"id":null}`)
	equal(t, "cleared default", ada.want(200, "GET", a10PriorityPath+"/3", "").at("isDefault"), false)
	ada.want(204, "PUT", a10PriorityPath+"/default", `{"id":"3"}`)
}

func TestA10PriorityCatalogue(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	demo := projectID(ada, "DEMO")
	incident := a10AddPriority(ada, `{"name":"Incident","statusColor":"#c00"}`)
	a10AddPriority(ada, `{"name":"Unused","statusColor":"#777"}`)
	custom := a10AddScheme(ada, fmt.Sprintf(`{"name":"Custom","priorityIds":[1,%s],"defaultPriorityId":%s}`, incident, incident))
	ada.want(204, "PUT", a10SchemePath+"/"+custom, fmt.Sprintf(`{"projects":{"add":{"ids":[%s]}}}`, demo))
	newTask(mei, "DEMO", "Task", "")
	newTask(mei, "DEMO", "Task", "")
	newTask(mei, "DEMO", "Task", `,"priority":{"id":"1"}`)

	mei.want(403, "GET", "/rest/gidora/1/priorities", "")
	all := ada.want(200, "GET", "/rest/gidora/1/priorities", "")
	equal(t, "priorities", all.texts(all.at("priorities"), "name"), "Highest, High, Medium, Low, Lowest, Incident, Unused")
	byName := map[string]map[string]any{}
	for _, entry := range all.at("priorities").([]any) {
		one := entry.(map[string]any)
		byName[one["name"].(string)] = one
	}
	equal(t, "used count", byName["Incident"]["issues"], 2.0)
	equal(t, "used", byName["Incident"]["inUse"], true)
	equal(t, "highest count", byName["Highest"]["issues"], 1.0)
	equal(t, "unused count", byName["Unused"]["issues"], 0.0)
	equal(t, "unused", byName["Unused"]["inUse"], false)
	equal(t, "schemes", all.texts(all.at("schemes"), "name"), "Default priority scheme, Custom")
	equal(t, "scheme priorities", fmt.Sprint(all.at("schemes", 1, "priorityIds")), "[1 "+incident+"]")
	equal(t, "scheme default", all.at("schemes", 1, "defaultPriorityId"), incident)
	equal(t, "scheme projects", all.at("schemes", 1, "projects", 0, "key"), "DEMO")
}

func TestA10ReplacePriorityOfArchivedIssue(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	incident := a10AddPriority(ada, `{"name":"Incident","statusColor":"#c00"}`)
	ada.want(204, "PUT", a10SchemePath+"/1", `{"priorities":{"add":{"ids":[`+incident+`]}}}`)
	issue := newTask(mei, "DEMO", "Task", `,"priority":{"id":"`+incident+`"}`)
	ada.archive(issue)
	ada.want(303, "DELETE", a10PriorityPath+"/"+incident+"?replaceWith=2", "")
	equal(t, "issue priority", ada.want(200, "GET", issuePath+"/"+issue, "").at("fields", "priority", "name"), "High")
}
