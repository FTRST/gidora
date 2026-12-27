package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

const (
	typePath   = restPath + "/issuetype"
	schemePath = restPath + "/issuetypescheme"
	usual      = schemePath + "/1"
)

// addType returns the ID of a new issue type, which no project offers yet.
func addType(ada *client, name string) string {
	ada.site.t.Helper()
	return ada.want(201, "POST", typePath, fmt.Sprintf(`{"name":%q}`, name)).at("id").(string)
}

// offerType adds a new issue type to the scheme of all projects.
func offerType(ada *client, name string) string {
	ada.site.t.Helper()
	id := addType(ada, name)
	ada.want(204, "PUT", usual+"/issuetype", `{"issueTypeIds":["`+id+`"]}`)
	return id
}

func addTypeScheme(ada *client, name string, types ...string) string {
	ada.site.t.Helper()
	return ada.want(201, "POST", schemePath, fmt.Sprintf(`{"name":%q,"issueTypeIds":["%s"]}`, name, strings.Join(types, `","`))).at("issueTypeSchemeId").(string)
}

func assignTypes(ada *client, status int, scheme, project string) reply {
	ada.site.t.Helper()
	return ada.want(status, "PUT", schemePath+"/project", fmt.Sprintf(`{"issueTypeSchemeId":%q,"projectId":%q}`, scheme, project))
}

func typesOf(c *client, project string) string {
	c.site.t.Helper()
	got := c.want(200, "GET", issuePath+"/createmeta/"+project+"/issuetypes", "")
	return got.texts(got.at("issueTypes"), "name")
}

func typeOf(c *client, issue string) any {
	c.site.t.Helper()
	return c.want(200, "GET", issuePath+"/"+issue, "").at("fields", "issuetype", "name")
}

func retype(kind string) string { return `{"fields":{"issuetype":{"id":"` + kind + `"}}}` }

func TestIssueTypes(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	const one = typePath + "/1"
	for _, r := range [][3]string{
		{"POST", typePath, `{"name":"Risk"}`}, {"PUT", one, `{"name":"Job"}`}, {"DELETE", one + "?alternativeIssueTypeId=2", ""},
		{"GET", schemePath, ""}, {"POST", schemePath, `{"name":"Few","issueTypeIds":["1"]}`}, {"GET", schemePath + "/mapping", ""},
		{"GET", schemePath + "/project?projectId=1", ""}, {"PUT", schemePath + "/project", `{"issueTypeSchemeId":"1","projectId":"1"}`},
		{"PUT", usual, `{"name":"Few"}`}, {"DELETE", usual, ""}, {"PUT", usual + "/issuetype", `{"issueTypeIds":["1"]}`},
		{"PUT", usual + "/issuetype/move", `{"issueTypeIds":["1"],"position":"Last"}`}, {"DELETE", usual + "/issuetype/1", ""},
		{"GET", "/rest/gidora/1/issue-types", ""},
	} {
		s.anonymous().want(401, r[0], r[1], r[2])
		mei.want(403, r[0], r[1], r[2])
	}

	got := mei.want(200, "GET", one, "")
	equal(t, "name", got.at("name"), "Task")
	equal(t, "icon", got.at("avatarId"), 1.0)
	equal(t, "level", got.at("hierarchyLevel"), 0.0)
	mei.want(404, "GET", typePath+"/9", "")
	mei.want(404, "GET", typePath+"/x", "")
	noam.want(404, "GET", one, "")
	noam.want(404, "GET", one+"/alternatives", "")

	for body, field := range map[string]string{
		`{}`: "name", `{"name":" "}`: "name", `{"name":"a\nb"}`: "name", `{"name":"10001"}`: "name", `{"name":"` + strings.Repeat("ä", 61) + `"}`: "name",
		`{"name":"x","description":"` + strings.Repeat("a", 256) + `"}`: "description", `{"name":"x","hierarchyLevel":2}`: "hierarchyLevel",
		`{"name":"x","type":"epic"}`: "type", `{"name":"x","type":"subtask","hierarchyLevel":0}`: "type", `{"name":"x","type":"standard","hierarchyLevel":-1}`: "type",
	} {
		if ada.want(400, "POST", typePath, body).at("errors", field) == nil {
			t.Errorf("%s: no error for %s", body, field)
		}
	}
	ada.want(400, "POST", typePath, `{"name":"x","iconUrl":"y"}`)
	ada.want(409, "POST", typePath, `{"name":"TASK"}`)
	made := ada.want(201, "POST", typePath, `{"name":" Customer request ","description":"From outside.","type":"standard","hierarchyLevel":0}`)
	id := made.at("id").(string)
	equal(t, "trimmed", made.at("name"), "Customer request")
	ada.want(409, "PUT", typePath+"/"+id, `{"name":"bug"}`)
	ada.want(400, "PUT", typePath+"/"+id, `{"avatarId":14}`)
	ada.want(404, "PUT", typePath+"/9", `{"name":"Other"}`)
	changed := ada.want(200, "PUT", typePath+"/"+id, `{"avatarId":5}`)
	equal(t, "kept", changed.at("description"), "From outside.")
	equal(t, "new icon", changed.at("avatarId"), 5.0)

	// Nobody offers it, so only administrators know it.
	mei.want(404, "GET", typePath+"/"+id, "")
	list := mei.want(200, "GET", typePath, "")
	equal(t, "for others", list.texts(list.body, "name"), "Task, Bug, Story, Epic, Sub-task")
	same(t, "suggested", mei.suggested("type", "cust"))
	same(t, "suggested to administrators", ada.suggested("type", "cust"), "Customer request")
	unknown := mei.want(400, "POST", searchPath, searchBody(`type = "Made up thing!!"`)).at("errorMessages", 0)
	equal(t, "private name", mei.want(400, "POST", searchPath, searchBody(`type = "Customer request"`)).at("errorMessages", 0), unknown)
	mei.want(400, "POST", issuePath, strings.Replace(newIssueBody("No"), "Task", "Customer request", 1))

	ada.want(204, "PUT", usual+"/issuetype", `{"issueTypeIds":["`+id+`"]}`)
	equal(t, "offered", typesOf(mei, "DEMO"), "Task, Bug, Story, Epic, Sub-task, Customer request")
	mei.want(200, "GET", typePath+"/"+id, "")
	noam.want(404, "GET", typePath+"/"+id, "")
	same(t, "suggested", mei.suggested("type", "cust"), "Customer request")
	same(t, "suggested to an outsider", noam.suggested("type", "cust"))
}

func TestIssuesWithNewType(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	id := offerType(ada, "Customer request")
	demo := projectID(ada, "DEMO")

	key := newTask(mei, "DEMO", "customer REQUEST", "")
	equal(t, "created", typeOf(mei, key), "Customer request")
	other := newTask(mei, "DEMO", "Task", "")
	mei.want(204, "PUT", issuePath+"/"+other, retype(id))
	log := mei.want(200, "GET", issuePath+"/"+other+"/changelog", "")
	equal(t, "from", log.at("values", 0, "items", 0, "fromString"), "Task")
	equal(t, "to", log.at("values", 0, "items", 0, "toString"), "Customer request")
	equal(t, "to ID", log.at("values", 0, "items", 0, "to"), id)
	meta := mei.want(200, "GET", issuePath+"/"+key+"/editmeta", "")
	equal(t, "choices", meta.texts(meta.at("fields", "issuetype", "allowedValues"), "id"), "1, 2, 3, 4, 5, "+id)
	equal(t, "types of the project", len(mei.want(200, "GET", projectPath+"/DEMO", "").at("issueTypes").([]any)), 6)
	equal(t, "statuses", len(mei.want(200, "GET", projectPath+"/DEMO/statuses", "").body.([]any)), 6)
	of := typePath + "/project?projectId=" + demo
	equal(t, "by project", len(mei.want(200, "GET", of+"&level=0", "").body.([]any)), 4)
	equal(t, "epics", len(mei.want(200, "GET", of+"&level=1", "").body.([]any)), 1)
	mei.want(400, "GET", of+"&level=5", "")
	mei.want(400, "GET", typePath+"/project", "")

	// Searches take the ID first, then the name.
	for query, want := range map[string]float64{`type = "customer request"`: 2, `type = ` + id: 2, `type != ` + id: 0, `type IN (Bug, "Customer request")`: 2, `type = Task`: 0} {
		equal(t, query, mei.want(200, "POST", countPath, searchBody(query)).at("count"), want)
	}

	// The type decides about fields and the form.
	field := addField(ada, "textfield")
	ada.want(201, "POST", contextsOf(field), `{"name":"Requests","projectIds":["`+demo+`"],"issueTypeIds":["`+id+`"]}`)
	mei.want(204, "PUT", issuePath+"/"+key, `{"fields":{"`+field+`":"Here"}}`)
	mei.want(204, "PUT", issuePath+"/"+key, retype("2"))
	mei.wantValue(key, field, "none")
	both := `{"fields":{"issuetype":{"id":"` + id + `"},"` + field + `":"Back"}}`
	mei.want(400, "PUT", issuePath+"/"+key, both) // Bug doesn't have the field.
	mei.want(204, "PUT", issuePath+"/"+key, retype(id))
	mei.want(204, "PUT", issuePath+"/"+key, both)
	equal(t, "value", mei.value(key, field), "Back")
	ada.want(404, "POST", contextsOf(field), `{"name":"None","projectIds":[],"issueTypeIds":["9"]}`)
	ada.want(204, "POST", "/rest/gidora/1/screens", fmt.Sprintf(`{"version":%v,"action":"assign","id":"1","projectId":%q,"issueTypeId":%q}`,
		ada.want(200, "GET", "/rest/gidora/1/screens", "").at("version"), demo, id))
}

func TestIssueTypeSchemes(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	demo := projectID(ada, "DEMO")
	risk := addType(ada, "Risk")
	for _, bad := range []string{
		`{"name":"Few"}`, `{"name":"Few","issueTypeIds":[]}`, `{"issueTypeIds":["1"]}`, `{"name":"Few","issueTypeIds":["1","1"]}`,
		`{"name":"Few","issueTypeIds":["9"]}`, `{"name":"Few","issueTypeIds":["1"],"defaultIssueTypeId":"2"}`, `{"name":"Few","issueTypeIds":["Task"]}`,
		`{"name":"` + strings.Repeat("x", 256) + `","issueTypeIds":["1"]}`,
	} {
		ada.want(400, "POST", schemePath, bad)
	}
	few := addTypeScheme(ada, "Few", risk, "1")
	ada.want(409, "POST", schemePath, `{"name":"FEW","issueTypeIds":["1"]}`)
	one := schemePath + "/" + few
	ada.want(400, "PUT", one, `{"name":"default issue type scheme"}`)
	ada.want(400, "PUT", one, `{"defaultIssueTypeId":"3"}`)
	ada.want(404, "PUT", schemePath+"/2", `{"name":"Other"}`)
	ada.want(204, "PUT", one, `{"description":"For the shop","defaultIssueTypeId":"1"}`)

	page := ada.want(200, "GET", schemePath+"?orderBy=-name&queryString=E", "")
	equal(t, "schemes", page.texts(page.at("values"), "name"), "Few, Default issue type scheme")
	equal(t, "default type", page.at("values", 0, "defaultIssueTypeId"), "1")
	equal(t, "default scheme", page.at("values", 1, "isDefault"), true)
	equal(t, "by ID", ada.want(200, "GET", schemePath+"?id="+few, "").at("total"), 1.0)
	ada.want(400, "GET", schemePath+"?orderBy=color", "")
	pairs := ada.want(200, "GET", schemePath+"/mapping?issueTypeSchemeId="+few, "")
	equal(t, "in order", pairs.texts(pairs.at("values"), "issueTypeId"), risk+", 1")

	// Order
	ada.want(400, "PUT", one+"/issuetype", `{"issueTypeIds":["2","1"]}`)
	ada.want(404, "PUT", one+"/issuetype", `{"issueTypeIds":["9"]}`)
	ada.want(204, "PUT", one+"/issuetype", `{"issueTypeIds":["3","2"]}`)
	for _, bad := range []string{`{"issueTypeIds":["1"]}`, `{"issueTypeIds":["1"],"after":"1"}`, `{"issueTypeIds":["1"],"position":"Second"}`, `{"issueTypeIds":["9"],"position":"First"}`} {
		ada.want(400, "PUT", one+"/issuetype/move", bad)
	}
	ada.want(204, "PUT", one+"/issuetype/move", `{"issueTypeIds":["2","3"],"position":"First"}`)
	ada.want(204, "PUT", one+"/issuetype/move", `{"issueTypeIds":["`+risk+`"],"after":"1"}`)

	// A project gets the scheme only if it fits its issues.
	story := newTask(mei, "DEMO", "Story", "")
	bug := newTask(mei, "DEMO", "Bug", "")
	narrow := addTypeScheme(ada, "Narrow", "2")
	equal(t, "in the way", assignTypes(ada, 400, narrow, demo).at("errors", "issues"), "1")
	assignTypes(ada, 404, "2", demo)
	assignTypes(ada, 404, few, "1")
	assignTypes(ada, 204, few, demo)
	equal(t, "offered", typesOf(mei, "DEMO"), "Bug, Story, Task, Risk")
	equal(t, "starts with", mei.want(200, "GET", issuePath+"/createmeta/DEMO/issuetypes", "").at("defaultIssueTypeId"), "1")
	with := ada.want(200, "GET", schemePath+"/project?projectId="+demo, "")
	equal(t, "scheme of the project", with.at("values", 0, "issueTypeScheme", "name"), "Few")
	ada.want(400, "GET", schemePath+"/project", "")

	// Types leave only when no issue has them.
	equal(t, "in the way", ada.want(400, "DELETE", one+"/issuetype/3", "").at("errors", "issues"), "1")
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	equal(t, "in the trash", ada.want(409, "DELETE", one+"/issuetype/3", "").at("errors", "trash"), "DEMO")
	ada.want(400, "DELETE", usual, "")
	equal(t, "used in the trash", ada.want(409, "DELETE", one, "").at("errors", "trash"), "DEMO")
	ada.want(200, "POST", restorePath(s.trashed("DEMO")), `{}`)
	mei.want(204, "PUT", issuePath+"/"+story, retype("1"))
	ada.want(204, "DELETE", one+"/issuetype/3", "")
	ada.want(404, "DELETE", one+"/issuetype/3", "")
	mei.want(400, "PUT", issuePath+"/"+bug, retype("3"))
	ada.want(400, "DELETE", schemePath+"/"+narrow+"/issuetype/2", "") // the last one

	// The default goes with its type.
	assignTypes(ada, 204, "1", demo)
	ada.want(204, "DELETE", one+"/issuetype/1", "")
	equal(t, "no default", ada.want(200, "GET", schemePath+"?id="+few, "").at("values", 0, "defaultIssueTypeId"), nil)
	ada.want(204, "DELETE", one, "")
	ada.want(404, "DELETE", one, "")

	all := ada.want(200, "GET", "/rest/gidora/1/issue-types", "")
	equal(t, "types", all.texts(all.at("types"), "name"), "Task, Bug, Story, Epic, Sub-task, Risk")
	equal(t, "issues", all.texts(all.at("types"), "issues"), "1, 1, 0, 0, 0, 0")
	equal(t, "schemes", all.texts(all.at("schemes"), "name"), "Default issue type scheme, Narrow")
	equal(t, "projects", all.at("schemes", 0, "projects", 0, "key"), "DEMO")
	equal(t, "no projects", fmt.Sprintf("%#v", all.at("schemes", 1, "projects")), "[]interface {}{}")
}

func TestDeleteIssueType(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	demo, shop := projectID(ada, "DEMO"), newShop(ada)
	ada.want(204, "DELETE", typePath+"/"+addType(ada, "Unused"), "")

	risk, chance := offerType(ada, "Risk"), offerType(ada, "Chance")
	path := typePath + "/" + risk
	with := path + "?alternativeIssueTypeId="
	key := newTask(mei, "DEMO", "Risk", "")
	hidden := newTask(ada, "SHOP", "Risk", "")
	ada.want(404, "DELETE", path, "") // in use
	ada.want(404, "DELETE", with+"9", "")
	ada.want(409, "DELETE", with+risk, "")
	ada.want(404, "DELETE", typePath+"/9", "")

	// SHOP doesn't offer the other type.
	assignTypes(ada, 204, addTypeScheme(ada, "Shop", risk, "1"), shop)
	list := ada.want(200, "GET", path+"/alternatives", "")
	equal(t, "alternatives", list.texts(list.body, "name"), "Task")
	if ada.want(400, "DELETE", with+chance, "").at("errors", "alternativeIssueTypeId") == nil {
		t.Error("no error for the other type")
	}
	assignTypes(ada, 204, "1", shop)

	field := addField(ada, "textfield")
	ada.want(201, "POST", contextsOf(field), `{"name":"Risks","projectIds":["`+demo+`"],"issueTypeIds":["`+risk+`"]}`)
	mei.want(204, "PUT", issuePath+"/"+key, `{"fields":{"`+field+`":"High"}}`)
	ada.want(204, "POST", "/rest/gidora/1/screens", fmt.Sprintf(`{"version":%v,"action":"assign","id":"1","projectId":%q,"issueTypeId":%q}`,
		ada.want(200, "GET", "/rest/gidora/1/screens", "").at("version"), demo, risk))
	ada.want(204, "PUT", usual, `{"defaultIssueTypeId":"`+risk+`"}`)

	ada.want(204, "DELETE", projectPath+"/SHOP", "")
	equal(t, "in the trash", ada.want(409, "DELETE", with+chance, "").at("errors", "trash"), "SHOP")
	ada.want(200, "POST", restorePath(s.trashed("SHOP")), `{}`)
	notes := func() (n int) {
		if err := s.db.QueryRow(t.Context(), "SELECT count(*) FROM notifications").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := notes()
	ada.want(204, "DELETE", with+chance, "")
	equal(t, "notifications", notes(), before)
	equal(t, "replaced", typeOf(mei, key), "Chance")
	equal(t, "in the other project", typeOf(ada, hidden), "Chance")
	log := mei.want(200, "GET", issuePath+"/"+key+"/changelog", "")
	last := len(log.at("values").([]any)) - 1
	equal(t, "from", log.at("values", last, "items", 0, "fromString"), "Risk")
	equal(t, "to", log.at("values", last, "items", 0, "to"), chance)
	equal(t, "author", log.at("values", last, "author", "accountId"), s.ada)
	equal(t, "value kept", mei.value(key, field), "High")
	equal(t, "screens", len(ada.want(200, "GET", "/rest/gidora/1/screens", "").at("assignments").([]any)), 0)
	equal(t, "next default", mei.want(200, "GET", issuePath+"/createmeta/DEMO/issuetypes", "").at("defaultIssueTypeId"), chance)
	mei.want(400, "POST", searchPath, searchBody("type = Risk"))

	// A context that is only for a type must not become one for all types.
	mei.want(204, "PUT", issuePath+"/"+key, retype("1"))
	ada.want(204, "PUT", issuePath+"/"+hidden, retype("1"))
	ada.want(404, "DELETE", typePath+"/"+chance, "")
	alone := addType(ada, "Alone")
	addTypeScheme(ada, "Alone", alone)
	equal(t, "only type", ada.want(400, "DELETE", typePath+"/"+alone+"?alternativeIssueTypeId=1", "").at("errors", "schemes"), "Alone")
}

// An issue never keeps a type that its project no longer offers.
func TestCreateWhileTypeLeaves(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	for n := range 10 {
		id := offerType(ada, fmt.Sprintf("Kind %d", n))
		var wg sync.WaitGroup
		start := make(chan struct{})
		run := func(code *int, c *client, method, path, body string) {
			wg.Go(func() {
				<-start
				var err error
				if *code, err = c.send(method, path, body); err != nil {
					t.Error(err)
				}
			})
		}
		var create, edit, remove int
		run(&create, mei, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"id":"`+id+`"},"summary":"New"}}`)
		run(&edit, mei, "PUT", issuePath+"/DEMO-1", retype(id))
		run(&remove, ada, "DELETE", usual+"/issuetype/"+id, "")
		close(start)
		wg.Wait()
		if create != 201 && create != 400 || edit != 204 && edit != 400 {
			t.Fatalf("create = %d, edit = %d", create, edit)
		}
		want := 204
		if create == 201 || edit == 204 {
			want = 400
		}
		equal(t, fmt.Sprintf("remove after %d and %d", create, edit), remove, want)
		mei.want(204, "PUT", issuePath+"/DEMO-1", retype("1"))
	}
}
