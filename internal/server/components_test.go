package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

const componentPath = "/rest/api/3/component"

// newComponent adds a component to a project and returns its ID. more is the rest of
// the body, such as `,"assigneeType":"PROJECT_LEAD"`.
func newComponent(c *client, project, name, more string) string {
	c.site.t.Helper()
	return c.want(201, "POST", componentPath, fmt.Sprintf(`{"project":%q,"name":%q%s}`, project, name, more)).at("id").(string)
}

func ledBy(account string) string {
	return `,"assigneeType":"COMPONENT_LEAD","leadAccountId":"` + account + `"`
}

// in is the rest of the body of newTask for an issue with components.
func in(names ...string) string {
	return `,"components":[{"name":"` + strings.Join(names, `"},{"name":"`) + `"}]`
}

// parts returns the names of an issue's components.
func parts(c *client, key string) string {
	c.site.t.Helper()
	got := c.want(200, "GET", issuePath+"/"+key+"?fields=components", "")
	return got.texts(got.at("fields", "components"), "name")
}

// componentHistory lists what the history says about components.
func componentHistory(c *client, key string) string {
	c.site.t.Helper()
	log := c.want(200, "GET", issuePath+"/"+key+"/changelog", "")
	var out []string
	for n := range log.at("values").([]any) {
		for _, item := range log.at("values", n, "items").([]any) {
			item := item.(map[string]any)
			if item["field"] != "components" {
				continue
			}
			if item["to"] != nil {
				out = append(out, fmt.Sprint("+", item["toString"], "/", item["to"]))
			} else {
				out = append(out, fmt.Sprint("-", item["fromString"], "/", item["from"]))
			}
		}
	}
	return strings.Join(out, " ")
}

func TestComponents(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	got := ada.want(201, "POST", componentPath, `{"project":"DEMO","name":" Shop ","description":"The cart","leadAccountId":"`+s.mei+`","assigneeType":"COMPONENT_LEAD"}`)
	id := got.at("id").(string)
	path := componentPath + "/" + id
	for _, r := range []reply{got, mei.want(200, "GET", path, "")} {
		for field, want := range map[string]any{"name": "Shop", "description": "The cart", "project": "DEMO", "assigneeType": "COMPONENT_LEAD", "realAssigneeType": "COMPONENT_LEAD", "isAssigneeTypeValid": true} {
			equal(t, field, r.at(field), want)
		}
		equal(t, "lead", r.at("lead", "displayName"), "Mei Tanaka")
		equal(t, "who gets issues", r.at("realAssignee", "accountId"), s.mei)
		equal(t, "address", strings.HasSuffix(r.at("self").(string), path), true)
	}
	equal(t, "email address for a member", mei.want(200, "GET", path, "").at("lead", "emailAddress") != nil, true)
	equal(t, "ID of the project", fmt.Sprintf("%.0f", got.at("projectId")), projectID(ada, "DEMO"))

	// Only what is sent changes, and the answer can be sent back.
	equal(t, "new name", ada.want(200, "PUT", path, `{"name":"SHOP"}`).at("name"), "SHOP")
	got = ada.want(200, "PUT", path, `{"project":"DEMO","assignee":{},"description":""}`)
	equal(t, "description", got.at("description"), "")
	equal(t, "lead", got.at("lead", "accountId"), s.mei)
	got = ada.want(200, "PUT", path, `{"leadAccountId":""}`)
	equal(t, "no lead", got.at("lead"), nil)
	equal(t, "a rule without a lead", got.at("isAssigneeTypeValid"), false)
	equal(t, "what happens instead", got.at("realAssigneeType"), "PROJECT_DEFAULT")
	for rule, person := range map[string]any{"PROJECT_LEAD": s.ada, "UNASSIGNED": nil, "PROJECT_DEFAULT": nil} {
		got = ada.want(200, "PUT", path, `{"assigneeType":"`+rule+`"}`)
		equal(t, rule, got.at("realAssigneeType"), rule)
		if got.at("realAssignee") != nil || person != nil {
			equal(t, rule, got.at("realAssignee", "accountId"), person)
		}
	}

	ada.want(201, "POST", projectPath, `{"key":"SHOP","name":"Shop"}`)
	other := newComponent(ada, "SHOP", "Shop", "")
	for body, field := range map[string]string{
		`{"project":"DEMO"}`:                                                  "name",
		`{"project":"DEMO","name":"  "}`:                                      "name",
		`{"project":"DEMO","name":"a\nb"}`:                                    "name",
		`{"project":"DEMO","name":"` + strings.Repeat("a", 256) + `"}`:        "name",
		`{"project":"DEMO","name":"shop"}`:                                    "name",
		`{"name":"New"}`:                                                      "project",
		`{"project":"DEMO","name":"New","assigneeType":"SOMEONE"}`:            "assigneeType",
		`{"project":"DEMO","name":"New","leadUserName":"mei"}`:                "leadUserName",
		`{"project":"DEMO","name":"New","leadAccountId":"nobody"}`:            "leadAccountId",
		`{"project":"DEMO","name":"New","leadAccountId":"` + noamID + `"}`:    "leadAccountId",
		`{"project":"DEMO","name":"New","description":"` + long(32768) + `"}`: "description",
	} {
		if ada.want(400, "POST", componentPath, body).at("errors", field) == nil {
			t.Errorf("no error of %s for %.80s", field, body)
		}
	}
	equal(t, "the same for unknown people", fmt.Sprint(ada.want(400, "PUT", path, `{"leadAccountId":"nobody"}`).body), fmt.Sprint(ada.want(400, "PUT", path, `{"leadAccountId":"`+noamID+`"}`).body))
	ada.want(400, "PUT", path, `{"project":"SHOP"}`)
	ada.want(400, "PUT", path, `{"name":""}`)
	ada.want(200, "PUT", path, `{"name":"`+strings.Repeat("א", 255)+`"}`)

	// Members read, and outsiders learn nothing.
	mei.want(403, "POST", componentPath, `{"project":"DEMO","name":"Mine"}`)
	mei.want(403, "PUT", path, `{"name":"Mine"}`)
	mei.want(403, "DELETE", path, "")
	missing := fmt.Sprint(noam.want(404, "GET", componentPath+"/999", "").body)
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		equal(t, method, fmt.Sprint(noam.want(404, method, path, `{"name":"Mine"}`).body), missing)
	}
	noam.want(404, "GET", path+"/relatedIssueCounts", "")
	noam.want(404, "POST", componentPath, `{"project":"DEMO","name":"Mine"}`)
	mei.want(404, "GET", componentPath+"/"+other, "")
	mei.want(404, "GET", componentPath+"/x", "")
	for _, list := range []string{projectPath + "/DEMO/component", projectPath + "/DEMO/components", componentPath + "?projectIdsOrKeys=DEMO"} {
		noam.want(404, "GET", list, "")
		s.anonymous().want(401, "GET", list, "")
	}
	s.anonymous().want(401, "GET", path, "")
}

func long(n int) string { return strings.Repeat("a", n) }

func TestComponentLists(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	const page, all = projectPath + "/DEMO/component", projectPath + "/DEMO/components"
	equal(t, "none", len(mei.want(200, "GET", all, "").at().([]any)), 0)
	newComponent(ada, "DEMO", "shop", `,"description":"B","leadAccountId":"`+s.mei+`"`)
	newComponent(ada, "DEMO", "Basket", `,"description":"C","leadAccountId":"`+s.ada+`"`)
	newComponent(ada, "DEMO", "Texts", `,"description":"A shop has them"`)
	newShop(ada)
	newComponent(ada, "SHOP", "Secret", "")
	newTask(mei, "DEMO", "Task", in("shop", "Texts"))
	newTask(mei, "DEMO", "Task", in("shop"))
	_, level := secureDemo(ada, `{"name":"Admins","members":[]}`)
	hidden := newTask(ada, "DEMO", "Task", in("Basket", "Basket"))
	ada.want(204, "PUT", issuePath+"/"+hidden, `{"fields":{"security":{"id":"`+level+`"}}}`)

	names := func(c *client, path string) string {
		t.Helper()
		got := c.want(200, "GET", path, "")
		return got.texts(got.at("values"), "name")
	}
	got := mei.want(200, "GET", all, "")
	equal(t, "all", got.texts(got.at(), "name"), "Basket, shop, Texts")
	for query, want := range map[string]string{
		"": "Basket, shop, Texts", "?orderBy=-name": "Texts, shop, Basket", "?orderBy=%2Bname": "Basket, shop, Texts",
		"?orderBy=description": "Texts, shop, Basket", "?orderBy=-issueCount": "shop, Texts, Basket", "?orderBy=lead": "Texts, Basket, shop",
		"?query=SHOP": "shop, Texts", "?query=%25": "", "?componentSource=compass": "", "?componentSource=auto": "Basket, shop, Texts",
		"?startAt=1&maxResults=1": "shop", "?startAt=9": "",
	} {
		equal(t, query, names(mei, page+query), want)
	}
	mei.want(400, "GET", page+"?orderBy=id", "")
	mei.want(400, "GET", page+"?componentSource=other", "")
	first := mei.want(200, "GET", page+"?maxResults=2", "")
	equal(t, "total", first.at("total"), 3.0)
	equal(t, "last", first.at("isLast"), false)
	equal(t, "a hidden issue isn't counted", first.at("values", 0, "issueCount"), 0.0)
	equal(t, "an administrator counts it", ada.want(200, "GET", page, "").at("values", 0, "issueCount"), 1.0)
	basket := componentPath + "/" + first.at("values", 0, "id").(string) + "/relatedIssueCounts"
	equal(t, "related", mei.want(200, "GET", basket, "").at("issueCount"), 0.0)
	equal(t, "related for an administrator", ada.want(200, "GET", basket, "").at("issueCount"), 1.0)

	equal(t, "every project", names(ada, componentPath), "Basket, Secret, shop, Texts")
	equal(t, "every visible project", names(mei, componentPath), "Basket, shop, Texts")
	equal(t, "named projects", names(ada, componentPath+"?projectIdsOrKeys=SHOP,DEMO&orderBy=-description"), "Basket, shop, Texts, Secret")
	equal(t, "one project", names(ada, componentPath+"?projectIdsOrKeys="+projectID(ada, "SHOP")), "Secret")
	mei.want(404, "GET", componentPath+"?projectIdsOrKeys=DEMO,SHOP", "")
	mei.want(400, "GET", componentPath+"?orderBy=lead", "")

	// The trash hides them, and a restored project has them again.
	ada.want(204, "DELETE", projectPath+"/SHOP", "")
	equal(t, "in the trash", names(ada, componentPath), "Basket, shop, Texts")
	ada.want(200, "POST", projectPath+"/SHOP/restore", "")
	equal(t, "restored", names(ada, componentPath), "Basket, Secret, shop, Texts")
}

func TestIssueComponents(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	const one = issuePath + "/DEMO-1"
	newTask(mei, "DEMO", "Task", "")
	form := func(c *client) any {
		t.Helper()
		return c.want(200, "GET", one+"/editmeta", "").at("fields", "components")
	}
	// Without components there is no field, also if a screen requires it.
	equal(t, "field", form(mei), nil)
	equal(t, "value", parts(mei, "DEMO-1"), "")
	equal(t, "error", mei.want(400, "PUT", one, `{"fields":{"components":[]}}`).at("errors", "components") != nil, true)

	shop, cart := newComponent(ada, "DEMO", "Shop", `,"description":"All"`), newComponent(ada, "DEMO", "cart", "")
	newShop(ada)
	secret := newComponent(ada, "SHOP", "Secret", "")
	field := mei.want(200, "GET", one+"/editmeta", "")
	equal(t, "choices", field.texts(field.at("fields", "components", "allowedValues"), "name"), "cart, Shop")
	equal(t, "operations", fmt.Sprint(field.at("fields", "components", "operations")), "[add set remove]")

	for _, tc := range []struct{ body, want string }{
		{`{"fields":{"components":[{"name":"SHOP"},{"id":"` + cart + `"},{"id":"` + shop + `"}]}}`, "cart, Shop"},
		{`{"update":{"components":[{"remove":{"name":"cart"}}]}}`, "Shop"},
		{`{"update":{"components":[{"remove":{"name":"cart"}},{"add":{"id":"` + cart + `"}},{"add":{"name":"Cart"}}]}}`, "cart, Shop"},
		{`{"update":{"components":[{"set":[{"id":"` + shop + `"}]}]}}`, "Shop"},
		{`{"fields":{"components":null}}`, ""},
		{`{"fields":{"components":[{"id":` + shop + `}]}}`, "Shop"},
		{`{"fields":{"summary":"Two"}}`, "Shop"},
	} {
		mei.want(204, "PUT", one, tc.body)
		equal(t, tc.body, parts(mei, "DEMO-1"), tc.want)
	}
	equal(t, "history", componentHistory(mei, "DEMO-1"), strings.NewReplacer("cart", "cart/"+cart, "Shop", "Shop/"+shop).Replace("+cart +Shop -cart +cart -cart -Shop +Shop"))
	got := mei.want(200, "GET", one, "").at("fields", "components", 0).(map[string]any)
	equal(t, "description", got["description"], "All")
	equal(t, "settings stay out", got["assigneeType"], nil)

	// One of a hidden project is as unknown as one that doesn't exist.
	refusal := ""
	for _, value := range []string{`[{"id":"999"}]`, `[{"id":"` + secret + `"}]`, `[{"name":"Secret"}]`, `[{}]`, `["Shop"]`, `"Shop"`, `[null]`} {
		body := fmt.Sprint(mei.want(400, "PUT", one, `{"fields":{"components":`+value+`}}`).body)
		if refusal == "" {
			refusal = body
		}
		equal(t, value, body, refusal)
		mei.want(400, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"No","components":`+value+`}}`)
	}
	for _, operation := range []string{`{"add":"Shop"}`, `{"add":{"name":"Secret"}}`, `{"remove":{"id":"999"}}`, `{"edit":{"name":"Shop"}}`} {
		mei.want(400, "PUT", one, `{"update":{"components":[`+operation+`]}}`)
	}
	mei.want(400, "PUT", one, `{"fields":{"components":[]},"update":{"components":[{"add":{"name":"Shop"}}]}}`)
	equal(t, "after refusals", parts(mei, "DEMO-1"), "Shop")

	// A new name shows everywhere but in the history.
	ada.want(200, "PUT", componentPath+"/"+shop, `{"name":"Store"}`)
	equal(t, "new name", parts(mei, "DEMO-1"), "Store")
	equal(t, "old name", strings.Contains(componentHistory(mei, "DEMO-1"), "Store"), false)
	ada.want(200, "PUT", projectPath+"/DEMO", `{"key":"NEW"}`)
	equal(t, "new key", mei.want(200, "GET", componentPath+"/"+shop, "").at("project"), "NEW")
	equal(t, "new key", parts(mei, "NEW-1"), "Store")
}

func TestRequiredComponents(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	const screens = "/rest/gidora/1/screens"
	ada.want(204, "POST", screens, `{"version":1,"action":"update","id":"1","fields":[
		{"key":"components","create":true,"edit":true,"page":true,"required":true},{"key":"assignee","create":true,"edit":true,"page":true,"required":true}]}`)
	newShop(ada)
	assigned := `,"assignee":{"accountId":"` + s.ada + `"}`
	newTask(ada, "SHOP", "Task", assigned)
	newComponent(ada, "DEMO", "Shop", ledBy(s.mei))
	newComponent(ada, "DEMO", "Texts", "")
	refused := func(body, field string) {
		t.Helper()
		if ada.want(400, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"No"`+body+`}}`).at("errors", field) == nil {
			t.Errorf("no error of %s for %s", field, body)
		}
	}
	refused(assigned, "components")
	refused(assigned+`,"components":[]`, "components")
	refused(in("Texts"), "assignee")
	refused(in("Shop")+`,"assignee":null`, "assignee")
	// The component gives it to someone, so there is an assignee.
	newTask(ada, "DEMO", "Task", in("Shop"))
	equal(t, "assignee", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "assignee", "accountId"), s.mei)
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Two"}}`)
	mei.want(400, "PUT", issuePath+"/DEMO-1", `{"update":{"components":[{"remove":{"name":"Shop"}}]}}`)
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"update":{"components":[{"remove":{"name":"Shop"}},{"add":{"name":"Texts"}}]}}`)
}

func TestComponentAssignee(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, noamID := newIssueSite(t)
	ada.want(204, "PUT", demoMembers+"/"+noamID, "")
	newComponent(ada, "DEMO", "1 Nobody", `,"assigneeType":"UNASSIGNED","leadAccountId":"`+s.mei+`"`)
	newComponent(ada, "DEMO", "2 Default", `,"leadAccountId":"`+s.mei+`"`)
	newComponent(ada, "DEMO", "3 Without", `,"assigneeType":"COMPONENT_LEAD"`)
	left := newComponent(ada, "DEMO", "4 Noam", ledBy(noamID))
	newComponent(ada, "DEMO", "5 Mei", ledBy(s.mei))
	newComponent(ada, "DEMO", "6 Project", `,"assigneeType":"PROJECT_LEAD"`)
	assignee := func(more string) any {
		t.Helper()
		got := ada.want(200, "GET", issuePath+"/"+newTask(ada, "DEMO", "Task", more), "")
		if got.at("fields", "assignee") == nil {
			return nil
		}
		return got.at("fields", "assignee", "accountId")
	}
	equal(t, "no component", assignee(""), nil)
	equal(t, "nobody", assignee(in("1 Nobody", "2 Default", "3 Without")), nil)
	equal(t, "the lead", assignee(in("5 Mei")), s.mei)
	equal(t, "the first by name", assignee(in("6 Project", "5 Mei", "4 Noam", "1 Nobody")), noamID)
	equal(t, "the project's lead", assignee(in("6 Project")), s.ada)
	equal(t, "a named person", assignee(in("5 Mei")+`,"assignee":{"accountId":"`+noamID+`"}`), noamID)
	equal(t, "nobody on purpose", assignee(in("5 Mei")+`,"assignee":null`), nil)
	equal(t, "automatic", assignee(in("5 Mei")+`,"assignee":{"accountId":"-1"}`), s.mei)

	// Someone who can't assign issues still gets the help of the component.
	const member = "BROWSE_PROJECTS,CREATE_ISSUES,EDIT_ISSUES,ASSIGNABLE_USER"
	allow(ada, "2", strings.Split(member, ",")...)
	key := newTask(mei, "DEMO", "Task", in("4 Noam"))
	equal(t, "without the permission to assign", mei.want(200, "GET", issuePath+"/"+key, "").at("fields", "assignee", "accountId"), noamID)
	// An edit assigns nobody.
	mei.want(204, "PUT", issuePath+"/"+key, `{"fields":{"components":[{"name":"5 Mei"}]}}`)
	equal(t, "after an edit", mei.want(200, "GET", issuePath+"/"+key, "").at("fields", "assignee", "accountId"), noamID)

	// A lead who left stays named, and the next component helps.
	ada.want(204, "DELETE", demoMembers+"/"+noamID, "")
	got := mei.want(200, "GET", componentPath+"/"+left, "")
	equal(t, "lead who left", got.at("lead", "displayName"), "Noam Levy")
	equal(t, "email address", got.at("lead", "emailAddress"), nil)
	equal(t, "valid", got.at("isAssigneeTypeValid"), false)
	equal(t, "real", got.at("realAssignee"), nil)
	ada.want(200, "PUT", componentPath+"/"+left, `{"name":"4 Left","leadAccountId":"`+noamID+`"}`)
	equal(t, "after leaving", assignee(in("4 Left")), nil)
	equal(t, "next", assignee(in("4 Left", "5 Mei")), s.mei)
	s.exec("UPDATE users SET active = false WHERE account_id = $1", s.mei)
	equal(t, "inactive", assignee(in("5 Mei")), nil)
	equal(t, "still there", assignee(in("5 Mei", "6 Project")), s.ada)
}

// The lead must be able to see the new issue.
func TestComponentAssigneeAndSecurity(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	newComponent(ada, "DEMO", "A", ledBy(s.mei))
	newComponent(ada, "DEMO", "B", `,"assigneeType":"PROJECT_LEAD"`)
	_, level := secureDemo(ada, `{"name":"Lead","members":[{"type":"user","parameter":"`+s.ada+`"}]}`)
	secret := `,"security":{"id":"` + level + `"}`
	first, second := newTask(ada, "DEMO", "Task", in("A")+secret), newTask(ada, "DEMO", "Task", in("A", "B")+secret)
	equal(t, "a lead who can't see it", ada.want(200, "GET", issuePath+"/"+first, "").at("fields", "assignee"), nil)
	equal(t, "one who can", ada.want(200, "GET", issuePath+"/"+second, "").at("fields", "assignee", "accountId"), s.ada)
}

func TestDeleteComponent(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	shop, cart := newComponent(ada, "DEMO", "Shop", ""), newComponent(ada, "DEMO", "Cart", "")
	newShop(ada)
	foreign := newComponent(ada, "SHOP", "Foreign", "")
	newTask(mei, "DEMO", "Task", in("Shop"))
	newTask(mei, "DEMO", "Task", in("Shop", "Cart"))
	newTask(ada, "DEMO", "Task", in("Shop"))
	newTask(mei, "DEMO", "Task", in("Cart"))
	// Someone who isn't a server administrator leads the project, and can't see DEMO-3.
	_, level := secureDemo(ada, `{"name":"Admins","members":[]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-3", `{"fields":{"security":{"id":"`+level+`"}}}`)
	ada.want(200, "PUT", projectPath+"/DEMO", `{"leadAccountId":"`+ada.site.mei+`"}`)
	mei.want(404, "GET", issuePath+"/DEMO-3", "")

	path := componentPath + "/" + shop
	missing := ""
	for _, to := range []string{"999", "x", foreign, shop} {
		body := fmt.Sprint(mei.want(404, "DELETE", path+"?moveIssuesTo="+to, "").body)
		if missing == "" {
			missing = body
		}
		equal(t, "refusal for "+to, body, missing)
	}
	noam.want(404, "DELETE", path, "")
	equal(t, "nothing changed", parts(mei, "DEMO-2"), "Cart, Shop")

	mei.want(204, "DELETE", path+"?moveIssuesTo="+cart, "")
	mei.want(404, "GET", path, "")
	mei.want(404, "DELETE", path, "")
	for key, want := range map[string]string{
		"DEMO-1": fmt.Sprintf("-Shop/%s +Cart/%s", shop, cart), "DEMO-2": fmt.Sprintf("-Shop/%s", shop),
		"DEMO-3": fmt.Sprintf("-Shop/%s +Cart/%s", shop, cart), "DEMO-4": "",
	} {
		equal(t, key, parts(ada, key), "Cart")
		equal(t, "history of "+key, componentHistory(ada, key), want)
	}
	mei.want(204, "DELETE", componentPath+"/"+cart, "")
	for _, key := range []string{"DEMO-1", "DEMO-2", "DEMO-3", "DEMO-4"} {
		equal(t, key, parts(ada, key), "")
	}
	equal(t, "field without components", mei.want(200, "GET", issuePath+"/DEMO-1/editmeta", "").at("fields", "components"), nil)
	// The same name can come back, as another component.
	newComponent(mei, "DEMO", "Shop", "")
	equal(t, "after a new one", parts(ada, "DEMO-1"), "")
}

// Whoever saves an issue and whoever deletes the component wait for each other.
func TestDeleteComponentWhileSaving(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	next := newComponent(ada, "DEMO", "Next", "")
	const people = 6
	for n := range people {
		newTask(mei, "DEMO", "Task", "")
		id := newComponent(ada, "DEMO", fmt.Sprint("Part ", n), "")
		var wg sync.WaitGroup
		wg.Go(func() {
			status, err := mei.send("PUT", fmt.Sprintf("%s/DEMO-%d", issuePath, n+1), `{"fields":{"components":[{"id":"`+id+`"}]}}`)
			if err != nil || status != 204 && status != 400 {
				t.Errorf("edit: %d %v", status, err)
			}
		})
		wg.Go(func() {
			if status, err := ada.send("DELETE", componentPath+"/"+id+"?moveIssuesTo="+next, ""); err != nil || status != 204 {
				t.Errorf("deletion: %d %v", status, err)
			}
		})
		wg.Wait()
		if got := parts(mei, fmt.Sprintf("DEMO-%d", n+1)); got != "Next" && got != "" {
			t.Errorf("components after both = %q", got)
		}
	}
	equal(t, "left over", s.count("SELECT count(*) FROM components"), 1)
}

func TestComponentSearch(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	shop := newComponent(ada, "DEMO", "Shop", "")
	newComponent(ada, "DEMO", "Cart", "")
	digits := newComponent(ada, "DEMO", shop, "") // named like the ID of another
	newComponent(ada, "DEMO", `Say "hi"`, "")
	newShop(ada)
	newComponent(ada, "SHOP", "shop", "")
	newComponent(ada, "SHOP", "Secret", "")
	newTask(mei, "DEMO", "Task", in("Shop", "Cart"))
	newTask(mei, "DEMO", "Task", in("Cart"))
	newTask(mei, "DEMO", "Task", "")
	newTask(ada, "SHOP", "Task", in("shop", "Secret"))
	for query, want := range map[string]string{
		`component = shop`: "DEMO-1", `component = ` + shop: "DEMO-1", `component != Shop`: "DEMO-2", `NOT component = Shop`: "DEMO-2",
		`component IN (Shop, "cart")`: "DEMO-1, DEMO-2", `component NOT IN (Shop, Cart)`: "", `NOT component IN (Shop)`: "DEMO-2",
		`component IS EMPTY`: "DEMO-3", `component IS NOT EMPTY`: "DEMO-1, DEMO-2", `component = EMPTY`: "DEMO-3", `component != EMPTY`: "DEMO-1, DEMO-2",
		`NOT component IS EMPTY`: "DEMO-1, DEMO-2", `component = ` + digits: "", `component = "Say \"hi\""`: "",
	} {
		equal(t, query, mei.found(query), want)
	}
	equal(t, "in both projects", ada.found("component = Shop"), "DEMO-1, SHOP-1")

	// Nobody learns of a component in a hidden project.
	refusal := func(name string) string {
		t.Helper()
		return strings.ReplaceAll(fmt.Sprint(mei.want(400, "POST", searchPath, fmt.Sprintf(`{"jql":%q}`, "component = "+name)).body), name, "")
	}
	equal(t, "hidden", refusal("Secret"), refusal("Nothing"))
	noam.want(400, "POST", searchPath, `{"jql":"component = Shop"}`)
	for _, query := range []string{"ORDER BY component", "component ~ shop", "component > Shop", "component = currentUser()"} {
		mei.want(400, "POST", searchPath, fmt.Sprintf(`{"jql":%q}`, query))
	}

	same(t, "suggestions", mei.suggested("component", ""), digits, "Cart", `Say "hi"`, "Shop")
	same(t, "typed", mei.suggested("component", "SHO"), "Shop")
	same(t, "hidden", mei.suggested("component", "secret"))
	same(t, "outsider", noam.suggested("component", ""))
	same(t, "one name of two projects", ada.suggested("component", "sho"), "Shop")
	ada.want(204, "DELETE", projectPath+"/SHOP", "")
	ada.want(400, "POST", searchPath, `{"jql":"component = Secret"}`)
	same(t, "in the trash", ada.suggested("component", "secret"))
}

func TestComponentWebhooks(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	shop := newComponent(h.ada, "DEMO", "Shop", "")
	cart := newComponent(h.ada, "DEMO", "Cart", "")
	newTask(h.mei, "DEMO", "Task", "")
	h.hook("/parts", "jira:issue_updated", `,"jql":"component = Shop"`)
	h.mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"components":[{"name":"Shop"}]}}`)
	arrived := h.deliver()
	equal(t, "events", len(arrived), 1)
	body := string(arrived[0].raw)
	for _, part := range []string{`"components":[{`, `"field":"components"`, `"to":"` + shop + `"`, `"toString":"Shop"`} {
		if !strings.Contains(body, part) {
			t.Errorf("no %s in %s", part, body)
		}
	}
	h.ada.want(204, "DELETE", componentPath+"/"+cart, "")
	h.ada.want(204, "DELETE", componentPath+"/"+shop, "")
	equal(t, "after deletions", len(h.deliver()), 0)
	equal(t, "waiting", h.waiting(), 0)
}
