package server

import (
	"fmt"
	"strings"
	"testing"
)

func contextsOf(field string) string { return fieldPath + "/" + field + "/context" }

func settingsOf(field string) string { return "/rest/gidora/1/field/" + field + "/context" }

func projectID(c *client, key string) string {
	c.site.t.Helper()
	return c.want(200, "GET", projectPath+"/"+key, "").at("id").(string)
}

// addContext gives the projects other choices, Red and Green.
func addContext(ada *client, field, name string, projects ...string) (id, red, green string) {
	ada.site.t.Helper()
	id = ada.want(201, "POST", contextsOf(field), fmt.Sprintf(`{"name":%q,"projectIds":["%s"]}`, name, strings.Join(projects, `","`))).at("id").(string)
	got := ada.want(200, "POST", contextsOf(field)+"/"+id+"/option", `{"options":[{"value":"Red"},{"value":"Green"}]}`)
	return id, got.at("options", 0, "id").(string), got.at("options", 1, "id").(string)
}

func setDefault(ada *client, status int, field, context, value string) reply {
	ada.site.t.Helper()
	return ada.want(status, "PUT", contextsOf(field)+"/defaultValues",
		`{"contexts":[{"contextId":`+context+`,"mode":"replace","defaultValues":[{"isAnyIssueType":true,"operation":"set","value":`+value+`}]}]}`)
}

// newTask returns the key of a new issue with these fields, such as `,"labels":[]`.
func newTask(c *client, project, kind, more string) string {
	c.site.t.Helper()
	return c.want(201, "POST", issuePath, `{"fields":{"project":{"key":"`+project+`"},"issuetype":{"name":"`+kind+`"},"summary":"One"`+more+`}}`).at("key").(string)
}

func (c *client) value(issue, field string) any {
	c.site.t.Helper()
	return c.want(200, "GET", issuePath+"/"+issue, "").at("fields", field)
}

func (c *client) wantValue(issue, field, want string) {
	c.site.t.Helper()
	equal(c.site.t, issue+" "+field, brief(c.value(issue, field)), want)
}

// newShop adds the project SHOP, which Mei can't see.
func newShop(ada *client) string {
	ada.site.t.Helper()
	ada.want(201, "POST", projectPath, `{"key":"SHOP","name":"Shop"}`)
	return projectID(ada, "SHOP")
}

func TestFieldContextOverlap(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	demo, shop := projectID(ada, "DEMO"), newShop(ada)
	id := addField(ada, "select")
	all := contextsOf(id)
	usual := strings.TrimPrefix(id, "customfield_")

	list := ada.want(200, "GET", all, "")
	equal(t, "one", list.at("total"), 1.0)
	equal(t, "same ID", list.at("values", 0, "id"), usual)
	equal(t, "name of the field", list.at("values", 0, "name"), "Extra")
	equal(t, "for all", list.at("values", 0, "isGlobalContext"), true)

	made := ada.want(201, "POST", all, `{"name":"Demo","description":"Ours","projectIds":["`+demo+`"],"issueTypeIds":["1"]}`)
	equal(t, "description", made.at("description"), "Ours")
	equal(t, "project", made.at("projectIds", 0), demo)
	one := made.at("id").(string)
	for _, bad := range []struct {
		status int
		body   string
	}{
		{400, `{"name":"Twice","projectIds":["` + demo + `"]}`},
		{400, `{"name":"Twice","projectIds":["` + demo + `"],"issueTypeIds":["2"]}`},
		{400, `{"name":"General"}`},
		{400, `{"name":" DEMO ","projectIds":["` + shop + `"]}`},
		{400, `{"name":" ","projectIds":["` + shop + `"]}`},
		{400, `{"name":"Same","projectIds":["` + shop + `","` + shop + `"]}`},
		{400, `{"name":"Same","projectIds":["` + shop + `"],"issueTypeIds":["1","1"]}`},
		{404, `{"name":"None","projectIds":["1"]}`},
		{404, `{"name":"None","projectIds":["DEMO"]}`},
		{404, `{"name":"None","projectIds":["` + shop + `"],"issueTypeIds":["9"]}`},
	} {
		ada.want(bad.status, "POST", all, bad.body)
	}
	equal(t, "nothing was added", ada.want(200, "GET", all, "").at("total"), 2.0)
	equal(t, "counted", ada.want(200, "GET", fieldPath+"/search?id="+id, "").at("values", 0, "contextsCount"), 2.0)

	for _, r := range []struct{ method, path string }{
		{"GET", all}, {"POST", all}, {"PUT", all + "/" + one}, {"DELETE", all + "/" + one},
		{"GET", all + "/projectmapping"}, {"GET", all + "/issuetypemapping"}, {"POST", all + "/mapping"},
		{"PUT", all + "/" + one + "/project"}, {"POST", all + "/" + one + "/project/remove"},
		{"PUT", all + "/" + one + "/issuetype"}, {"POST", all + "/" + one + "/issuetype/remove"},
		{"GET", all + "/defaultValues"}, {"PUT", all + "/defaultValues"},
		{"GET", settingsOf(id)}, {"POST", settingsOf(id)}, {"PUT", settingsOf(id) + "/" + one},
	} {
		mei.want(403, r.method, r.path, "{}")
	}
	ada.want(404, "GET", contextsOf("customfield_1"), "")
	ada.want(404, "DELETE", all+"/1", "")
}

func TestFieldContextOperations(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	demo, shop := projectID(ada, "DEMO"), newShop(ada)
	id := addField(ada, "textfield")
	usual := strings.TrimPrefix(id, "customfield_")
	all := contextsOf(id)
	own := all + "/" + ada.want(201, "POST", all, `{"name":"Own","projectIds":["`+demo+`"]}`).at("id").(string)

	ada.want(204, "PUT", own, `{"description":"New"}`)
	ada.want(400, "PUT", own, `{"name":"extra"}`)
	ada.want(400, "PUT", own, `{"name":"`+strings.Repeat("x", 256)+`"}`)
	equal(t, "kept name", ada.want(200, "GET", all, "").at("values", 1, "name"), "Own")
	// The usual one follows the name of its field.
	ada.want(204, "PUT", fieldPath+"/"+id, `{"name":"Colour"}`)
	equal(t, "field name", ada.want(200, "GET", all, "").at("values", 0, "name"), "Colour")

	ada.want(400, "PUT", own+"/project", `{"projectIds":[]}`)
	ada.want(400, "PUT", own+"/project", `{"projectIds":["`+demo+`"]}`)
	ada.want(204, "PUT", own+"/project", `{"projectIds":["`+shop+`"]}`)
	ada.want(400, "POST", all, `{"name":"Shop","projectIds":["`+shop+`"]}`)
	mapping := ada.want(200, "GET", all+"/projectmapping", "")
	equal(t, "mappings", mapping.at("total"), 3.0)
	equal(t, "general", mapping.at("values", 0, "isGlobalContext"), true)
	equal(t, "own", mapping.at("values", 2, "projectId"), shop)
	equal(t, "one context", ada.want(200, "GET", all+"/projectmapping?contextId="+usual, "").at("total"), 1.0)
	ada.want(204, "POST", own+"/project/remove", `{"projectIds":["`+shop+`"]}`)
	ada.want(400, "POST", own+"/project/remove", `{"projectIds":["`+shop+`"]}`)
	// Without projects it would be a second one for all.
	ada.want(400, "POST", own+"/project/remove", `{"projectIds":["`+demo+`"]}`)

	ada.want(400, "PUT", own+"/issuetype", `{"isAnyIssueType":true}`)
	ada.want(400, "PUT", own+"/issuetype", `{"issueTypeIds":["1"],"isAnyIssueType":true}`)
	ada.want(400, "PUT", own+"/issuetype", `{"issueTypeIds":[]}`)
	ada.want(204, "PUT", own+"/issuetype", `{"issueTypeIds":["2","1"]}`)
	ada.want(400, "PUT", own+"/issuetype", `{"issueTypeIds":["1"]}`)
	ada.want(404, "PUT", own+"/issuetype", `{"issueTypeIds":["9"]}`)
	types := ada.want(200, "GET", all+"/issuetypemapping", "")
	equal(t, "any", types.at("values", 0, "isAnyIssueType"), true)
	equal(t, "order", types.at("values", 1, "issueTypeId"), "1")
	found := ada.want(200, "POST", all+"/mapping", `{"mappings":[{"projectId":"`+shop+`","issueTypeId":"3"},{"projectId":"`+demo+`","issueTypeId":"3"},{"projectId":"`+demo+`","issueTypeId":"1"}]}`)
	equal(t, "general one", found.at("values", 0, "contextId"), usual)
	equal(t, "none", found.at("values", 1, "contextId"), nil)
	equal(t, "own one", all+"/"+found.at("values", 2, "contextId").(string), own)
	ada.want(400, "POST", all+"/mapping", `{"mappings":[{"projectId":"`+demo+`","issueTypeId":"1"},{"projectId":"`+demo+`","issueTypeId":"1"}]}`)
	ada.want(404, "POST", all+"/mapping", `{"mappings":[{"projectId":"1","issueTypeId":"1"}]}`)
	ada.want(204, "POST", own+"/issuetype/remove", `{"issueTypeIds":["1"]}`)
	ada.want(400, "POST", own+"/issuetype/remove", `{"issueTypeIds":["1"]}`)
	ada.want(204, "POST", own+"/issuetype/remove", `{"issueTypeIds":["2"]}`)
	equal(t, "any again", ada.want(200, "GET", all+"?isAnyIssueType=true", "").at("total"), 2.0)

	// Once the general one is gone, removing the last project makes the other general.
	ada.want(204, "DELETE", all+"/"+usual, "")
	ada.want(204, "POST", own+"/project/remove", `{"projectIds":["`+demo+`"]}`)
	equal(t, "general", ada.want(200, "GET", all+"?isGlobalContext=true", "").at("values", 0, "name"), "Own")
	ada.want(400, "DELETE", own, "")
}

func TestFieldContextDefaults(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	context := func(field string) string { return strings.TrimPrefix(field, "customfield_") }
	for _, c := range []struct{ kind, value, want, bad string }{
		{"textfield", `{"type":"textfield","text":"Hi"}`, "Hi", `{"type":"textarea","text":"Hi"}`},
		{"textarea", `{"type":"textarea","text":"Hi"}`, `[{"content":[{"text":"Hi","type":"text"}],"type":"paragraph"}]`, `{"type":"textarea","text":5}`},
		{"float", `{"type":"float","number":2.5}`, "2.5", `{"type":"float","number":"2.5"}`},
		{"datepicker", `{"type":"datepicker","date":"2028-02-29","useCurrent":false}`, "2028-02-29", `{"type":"datepicker","useCurrent":true}`},
	} {
		field := addField(ada, c.kind)
		setDefault(ada, 400, field, context(field), c.bad)
		setDefault(ada, 204, field, context(field), c.value)
		mei.wantValue(newTask(mei, "DEMO", "Task", ""), field, c.want)
		mei.wantValue(newTask(mei, "DEMO", "Task", `,"`+field+`":null`), field, "none")
		setDefault(ada, 204, field, context(field), "null")
		mei.wantValue(newTask(mei, "DEMO", "Task", ""), field, "none")
	}
	buddy := addField(ada, "userpicker")
	setDefault(ada, 400, buddy, context(buddy), `{"type":"single.user.select","accountId":"`+s.mei+`"}`)
	ada.want(400, "GET", contextsOf(buddy)+"/defaultValues", "")

	field := addField(ada, "multiselect")
	red, blue := addChoices(ada, field)
	usual := context(field)
	setDefault(ada, 404, field, usual, `{"type":"option.multiple","optionIds":["`+red+`","1"]}`)
	setDefault(ada, 204, field, usual, `{"type":"option.multiple","optionIds":["`+red+`","`+blue+`"]}`)
	equal(t, "stored", ada.want(200, "GET", contextsOf(field)+"/defaultValues", "").at("values", 0, "defaultValues", 0, "value", "optionIds", 1), blue)
	_, _, green := addContext(ada, field, "Shop", newShop(ada))
	setDefault(ada, 404, field, usual, `{"type":"option.multiple","optionIds":["`+green+`"]}`)
	meta := mei.want(200, "GET", issuePath+"/createmeta/DEMO/issuetypes/1?maxResults=100", "").at("fields").([]any)
	last := reply{t, meta[len(meta)-1]}
	equal(t, "in forms", last.at("hasDefaultValue"), true)
	equal(t, "value in forms", brief(last.at("defaultValue")), red+","+blue)

	option := contextsOf(field) + "/" + usual + "/option"
	ada.want(200, "PUT", option, `{"options":[{"id":"`+red+`","disabled":true}]}`)
	mei.wantValue(newTask(mei, "DEMO", "Task", ""), field, blue)
	setDefault(ada, 204, field, usual, `{"type":"option.multiple","optionIds":["`+red+`","`+blue+`"]}`)
	ada.want(200, "PUT", option, `{"options":[{"id":"`+red+`","disabled":false}]}`)
	mei.wantValue(newTask(mei, "DEMO", "Task", ""), field, red+","+blue)

	// A default counts for a required field. Clearing it doesn't.
	const screens = "/rest/gidora/1/screens"
	ada.want(204, "POST", screens, fmt.Sprintf(`{"action":"update","version":%v,"id":"1","fields":[{"key":%q,"create":true,"edit":true,"page":true,"required":true}]}`,
		ada.want(200, "GET", screens, "").at("version"), field))
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	mei.want(400, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"One","`+field+`":[]}}`)

	third := ada.want(200, "POST", option, `{"options":[{"value":"Unused"}]}`).at("options", 0, "id").(string)
	setDefault(ada, 204, field, usual, `{"type":"option.multiple","optionIds":["`+third+`"]}`)
	ada.want(204, "DELETE", option+"/"+third, "")
	equal(t, "deleted choice", ada.want(200, "GET", contextsOf(field)+"/defaultValues", "").at("values", 0, "defaultValues", 0, "value"), nil)
}

func TestFieldContextValues(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	demo, shop := projectID(ada, "DEMO"), newShop(ada)
	field := addField(ada, "select")
	red, blue := addChoices(ada, field)
	set := func(option string) string { return `{"fields":{"` + field + `":{"id":"` + option + `"}}}` }
	one, two := newTask(mei, "DEMO", "Task", `,"`+field+`":{"id":"`+red+`"}`), newTask(mei, "DEMO", "Bug", "")
	theirs := newTask(ada, "SHOP", "Task", `,"`+field+`":{"id":"`+red+`"}`)

	own, _, green := addContext(ada, field, "Demo", demo)
	allowed := func(c *client, issue string) string {
		return brief(c.want(200, "GET", issuePath+"/"+issue+"/editmeta", "").at("fields", field, "allowedValues", 1))
	}
	equal(t, "their form", allowed(mei, one), green)
	equal(t, "other form", allowed(ada, theirs), blue)
	// The old choice stays, but nobody can choose it again.
	mei.wantValue(one, field, red)
	mei.want(204, "PUT", issuePath+"/"+one, `{"fields":{"summary":"Changed"}}`)
	mei.want(204, "PUT", issuePath+"/"+one, set(red))
	mei.want(400, "PUT", issuePath+"/"+one, set(blue))
	mei.want(400, "PUT", issuePath+"/"+two, set(red))
	mei.want(204, "PUT", issuePath+"/"+two, set(green))
	mei.want(204, "PUT", issuePath+"/"+one, `{"fields":{"`+field+`":null}}`)
	mei.want(400, "PUT", issuePath+"/"+one, set(red))
	mei.want(204, "PUT", issuePath+"/"+one, set(green))

	// For bugs only: the value of the task is hidden, not lost.
	ada.want(204, "PUT", contextsOf(field)+"/"+own+"/issuetype", `{"issueTypeIds":["2"]}`)
	mei.wantValue(one, field, "none")
	mei.wantValue(two, field, green)
	mei.want(400, "PUT", issuePath+"/"+one, set(green))
	mei.want(204, "PUT", issuePath+"/"+one, `{"fields":{"summary":"Again"}}`)
	equal(t, "no field", mei.want(200, "GET", issuePath+"/"+one+"/editmeta", "").at("fields", field), nil)
	mei.want(204, "PUT", issuePath+"/"+one, `{"fields":{"issuetype":{"name":"Bug"}}}`)
	mei.wantValue(one, field, green)
	mei.want(400, "PUT", issuePath+"/"+one, `{"fields":{"issuetype":{"name":"Task"},"`+field+`":{"id":"`+green+`"}}}`)
	mei.want(204, "PUT", issuePath+"/"+one, `{"fields":{"issuetype":{"name":"Task"}}}`)
	mei.wantValue(one, field, "none")
	ada.want(204, "PUT", contextsOf(field)+"/"+own+"/issuetype", `{"isAnyIssueType":true}`)
	mei.wantValue(one, field, green)

	// Used choices outlive their context. The others go with it.
	ada.want(204, "DELETE", contextsOf(field)+"/"+own, "")
	mei.wantValue(one, field, green)
	mei.want(400, "PUT", issuePath+"/"+newTask(mei, "DEMO", "Task", ""), set(green))
	mei.want(204, "PUT", issuePath+"/"+one, set(blue))
	ada.wantValue(theirs, field, red)

	// Limiting the field to one project, which is then deleted for good.
	usual := strings.TrimPrefix(field, "customfield_")
	ada.want(204, "PUT", contextsOf(field)+"/"+usual+"/project", `{"projectIds":["`+shop+`"]}`)
	mei.wantValue(one, field, "none")
	ada.want(204, "DELETE", projectPath+"/SHOP", "")
	equal(t, "still limited", ada.want(200, "GET", contextsOf(field), "").at("values", 0, "isGlobalContext"), false)
	ada.want(200, "POST", restorePath(shop), "{}")
	ada.wantValue(theirs, field, red)
	ada.want(204, "DELETE", projectPath+"/SHOP?enableUndo=false", "")
	mei.wantValue(one, field, "none")
	ada.want(201, "POST", projectPath, `{"key":"NEXT","name":"Next"}`)
	ada.wantValue(newTask(ada, "NEXT", "Task", ""), field, "none")
	ada.want(204, "PUT", contextsOf(field)+"/"+usual+"/project", `{"projectIds":["`+demo+`"]}`)
	mei.wantValue(one, field, blue)
}

func TestFieldContextSearch(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	shop := newShop(ada)
	field := addField(ada, "select")
	red, _ := addChoices(ada, field)
	own, shopRed, green := addContext(ada, field, "Shop", shop)
	first := newTask(mei, "DEMO", "Task", `,"`+field+`":{"id":"`+red+`"}`)
	empty := newTask(mei, "DEMO", "Bug", "")
	theirs := newTask(ada, "SHOP", "Task", `,"`+field+`":{"id":"`+shopRed+`"}`)
	find := func(c *client, query string) string {
		c.site.t.Helper()
		got := c.want(200, "POST", "/rest/api/3/search/jql", fmt.Sprintf(`{"jql":%q,"fields":["summary"]}`, query+" ORDER BY created"))
		return got.texts(got.at("issues"), "key")
	}
	equal(t, "by name", find(ada, "Extra = red"), first+", "+theirs)
	equal(t, "by name in a list", find(ada, "Extra IN (Red, Green)"), first+", "+theirs)
	equal(t, "by ID", find(ada, "Extra = "+shopRed), theirs)
	equal(t, "what Mei sees", find(mei, "Extra = Red"), first)
	equal(t, "negative", find(ada, "Extra != Green"), first+", "+theirs)
	equal(t, "negative by ID", find(ada, "Extra != "+shopRed), first)

	// Nobody can tell a private choice from one that doesn't exist.
	for _, name := range []string{"Green", green, shopRed} {
		private := mei.want(400, "POST", "/rest/api/3/search/jql", searchBody("Extra = "+name)).at("errorMessages", 0)
		equal(t, "error for "+name, private, mei.want(400, "POST", "/rest/api/3/search/jql", searchBody("Extra = Nothing")).at("errorMessages", 0))
		if name != "Green" {
			mei.want(404, "GET", "/rest/api/3/customFieldOption/"+name, "")
			ada.want(200, "GET", "/rest/api/3/customFieldOption/"+name, "")
		}
	}
	same(t, "suggested to Mei", mei.suggested("Extra", ""), "Red", "Blue")
	same(t, "suggested to Ada", ada.suggested("Extra", "e"), "Red", "Blue", "Green")

	ada.want(204, "PUT", contextsOf(field)+"/"+strings.TrimPrefix(field, "customfield_")+"/issuetype", `{"issueTypeIds":["2"]}`)
	equal(t, "hidden", find(mei, "Extra IS EMPTY"), first+", "+empty)
	equal(t, "hidden value", find(mei, "Extra = Red"), "")
	equal(t, "hidden in a negative", find(mei, "Extra != Blue"), "")
	mei.want(200, "POST", "/rest/api/3/search/jql", searchBody("project = DEMO ORDER BY Extra"))

	// Without a context, a choice is known only through an issue that shows it.
	ada.want(204, "DELETE", contextsOf(field)+"/"+own, "")
	ada.want(400, "POST", "/rest/api/3/search/jql", searchBody("Extra = "+shopRed))
	ada.want(204, "PUT", contextsOf(field)+"/"+strings.TrimPrefix(field, "customfield_")+"/issuetype", `{"isAnyIssueType":true}`)
	equal(t, "kept choice again", find(ada, "Extra = "+shopRed), theirs)
	ada.want(404, "GET", "/rest/api/3/customFieldOption/"+green, "")
}

func TestFieldContextUses(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	shop := newShop(ada)
	field := addField(ada, "select")
	addChoices(ada, field)
	own, _, green := addContext(ada, field, "Shop", shop)
	// The choice of the action fits only in SHOP. In DEMO nothing happens.
	useActing(ada, "Acting", updateField(field, "replace", green), "")
	mei.wantValue(newTask(mei, "DEMO", "Task", ""), field, "none")
	if got := ada.want(409, "DELETE", contextsOf(field)+"/"+own, "").at("errorMessages", 0).(string); !strings.Contains(got, "Acting") {
		t.Error(got)
	}

	// The workflow has two columns: Done, and To Do for new issues.
	size := useEstimates(ada)
	key := newTask(mei, "DEMO", "Task", `,"`+size+`":5`)
	wantSum(t, mei, limitsPath, "1", "5", 1)
	limit := contextsOf(size) + "/" + strings.TrimPrefix(size, "customfield_")
	ada.want(204, "PUT", limit+"/issuetype", `{"issueTypeIds":["2"]}`)
	wantSum(t, mei, limitsPath, "1", "0", 2)
	ada.want(204, "PUT", limit+"/project", `{"projectIds":["`+shop+`"]}`)
	equal(t, "no field for estimates", ada.want(200, "GET", estimationPath, "").at("fieldId"), nil)
	ada.want(400, "PUT", estimationPath, `{"fieldId":"`+size+`"}`)
	mei.wantValue(key, size, "none")
	ada.want(204, "PUT", limit+"/project", `{"projectIds":["`+projectID(ada, "DEMO")+`"]}`)
	ada.want(204, "PUT", limit+"/issuetype", `{"isAnyIssueType":true}`)
	mei.wantValue(key, size, "5")
	wantSum(t, mei, limitsPath, "1", "5", 1)

	// Noam may edit the issue only because a field names them.
	buddy := addField(ada, "userpicker")
	scheme := ada.want(201, "POST", schemesPath, `{"name":"Named","permissions":[`+grant("BROWSE_PROJECTS", "user", s.mei)+`,`+
		grant("BROWSE_PROJECTS", "user", noamID)+`,`+grant("CREATE_ISSUES", "user", s.mei)+`,`+grant("EDIT_ISSUES", "userCustomField", buddy)+`]}`)
	ada.want(200, "PUT", "/rest/api/3/project/DEMO/permissionscheme", fmt.Sprintf(`{"id":%v}`, scheme.at("id")))
	if _, err := s.db.Exec(t.Context(), `INSERT INTO custom_values(issue_id, field_id, position, account_id)
		SELECT i.id, $1::bigint, 1, $2 FROM issues i WHERE i.number = 1`, strings.TrimPrefix(buddy, "customfield_"), noamID); err != nil {
		t.Fatal(err)
	}
	noam.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Mine"}}`)
	ada.want(204, "PUT", contextsOf(buddy)+"/"+strings.TrimPrefix(buddy, "customfield_")+"/project", `{"projectIds":["`+shop+`"]}`)
	noam.want(403, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Mine"}}`)
}

func TestFieldSettings(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	demo, shop := projectID(ada, "DEMO"), newShop(ada)
	field := addField(ada, "textfield")
	all := settingsOf(field)
	usual := all + "/" + strings.TrimPrefix(field, "customfield_")
	body := func(name, projects, types, value string) string {
		return fmt.Sprintf(`{"name":%q,"projectIds":%s,"issueTypeIds":%s,"defaultValue":%q}`, name, projects, types, value)
	}
	made := ada.want(201, "POST", all, body(" Demo ", `["`+demo+`"]`, `["2"]`, "Hello"))
	equal(t, "name", made.at("name"), "Demo")
	ada.want(400, "POST", all, body("Other", `["`+demo+`"]`, `[]`, ""))
	ada.want(400, "POST", all, body("Other", `null`, `[]`, ""))
	ada.want(400, "POST", all, body("Other", `[]`, `[]`, ""))
	ada.want(404, "POST", all, body("Other", `["1"]`, `[]`, ""))
	equal(t, "error beside the value", ada.want(400, "PUT", usual, body("Extra", `null`, `[]`, strings.Repeat("x", 256))).at("errors", "defaultValue") != nil, true)
	ada.want(404, "PUT", all+"/1", body("Extra", `null`, `[]`, ""))
	ada.want(204, "PUT", usual, body("Extra", `["`+shop+`"]`, `[]`, "Usual"))
	ada.want(204, "PUT", all+"/"+made.at("id").(string), body("Demo", `null`, `[]`, "Hi"))
	list := ada.want(200, "GET", all, "")
	equal(t, "limited", list.at(0, "projectIds", 0), shop)
	equal(t, "general", list.at(1, "projectIds"), nil)
	equal(t, "default", list.at(1, "defaultValue"), "Hi")
	ada.wantValue(newTask(ada, "SHOP", "Task", ""), field, "Usual")
	ada.wantValue(newTask(ada, "DEMO", "Task", ""), field, "Hi")
}
