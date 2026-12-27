package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

const versionPath = "/rest/api/3/version"

// newVersion adds a version to a project and returns its ID. more is the rest of the
// body, such as `,"released":true`.
func newVersion(c *client, project, name, more string) string {
	c.site.t.Helper()
	return c.want(201, "POST", versionPath, fmt.Sprintf(`{"projectId":%s,"name":%q%s}`, projectID(c, project), name, more)).at("id").(string)
}

// having is the rest of the body of newTask for an issue with versions in field.
func having(field string, names ...string) string {
	return `,"` + field + `":[{"name":"` + strings.Join(names, `"},{"name":"`) + `"}]`
}

// shipped returns the names of the versions that an issue affects and those that fix it.
func shipped(c *client, key string) string {
	c.site.t.Helper()
	got := c.want(200, "GET", issuePath+"/"+key+"?fields=versions,fixVersions", "")
	return got.texts(got.at("fields", "versions"), "name") + " / " + got.texts(got.at("fields", "fixVersions"), "name")
}

// versionHistory lists what the history says about versions, oldest first.
func versionHistory(c *client, key string) string {
	c.site.t.Helper()
	log := c.want(200, "GET", issuePath+"/"+key+"/changelog", "")
	var out []string
	for n := range log.at("values").([]any) {
		for _, item := range log.at("values", n, "items").([]any) {
			item := item.(map[string]any)
			if item["field"] != "versions" && item["field"] != "fixVersions" {
				continue
			}
			sign, id, name := "+", item["to"], item["toString"]
			if id == nil {
				sign, id, name = "-", item["from"], item["fromString"]
			}
			out = append(out, fmt.Sprint(item["field"], sign, name, "/", id))
		}
	}
	return strings.Join(out, " ")
}

func versionNames(c *client, path string) string {
	c.site.t.Helper()
	got := c.want(200, "GET", path, "")
	if list, ok := got.at().([]any); ok {
		return got.texts(list, "name")
	}
	return got.texts(got.at("values"), "name")
}

func TestVersions(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	demo := projectID(ada, "DEMO")
	got := ada.want(201, "POST", versionPath, `{"project":"DEMO","name":" 1.0 ","description":"First","startDate":"2026-01-02","releaseDate":"2026-02-03"}`)
	id := got.at("id").(string)
	path := versionPath + "/" + id
	for _, r := range []reply{got, mei.want(200, "GET", path, "")} {
		for field, want := range map[string]any{"name": "1.0", "description": "First", "startDate": "2026-01-02", "releaseDate": "2026-02-03", "released": false, "archived": false, "overdue": true} {
			equal(t, field, r.at(field), want)
		}
		equal(t, "project", fmt.Sprintf("%.0f", r.at("projectId")), demo)
		equal(t, "address", strings.HasSuffix(r.at("self").(string), path), true)
	}
	// Only what is sent changes, and the answer can be sent back.
	put := func(body string) reply { t.Helper(); return ada.want(200, "PUT", path, body) }
	equal(t, "released", put(`{"released":true}`).at("overdue"), false)
	equal(t, "start stays", put(`{"name":"2027","projectId":`+demo+`,"project":"DEMO"}`).at("startDate"), "2026-01-02")
	equal(t, "without a start", put(`{"startDate":null}`).at("startDate"), nil)
	equal(t, "without a release", put(`{"releaseDate":""}`).at("releaseDate"), nil)
	equal(t, "taken back", put(`{"released":false,"archived":true,"releaseDate":"2026-02-03"}`).at("overdue"), false)
	equal(t, "tomorrow isn't late", put(`{"archived":false,"releaseDate":"`+time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)+`"}`).at("overdue"), false)

	newShop(ada)
	other := newVersion(ada, "SHOP", "2027", "")
	for body, field := range map[string]string{
		`{"project":"DEMO"}`:                                                                "name",
		`{"project":"DEMO","name":"  "}`:                                                    "name",
		`{"project":"DEMO","name":"a\nb"}`:                                                  "name",
		`{"project":"DEMO","name":"` + long(256) + `"}`:                                     "name",
		`{"project":"DEMO","name":"2027"}`:                                                  "name",
		`{"name":"New"}`:                                                                    "projectId",
		`{"project":"DEMO","name":"New","startDate":"2026-02-30"}`:                          "startDate",
		`{"project":"DEMO","name":"New","startDate":5}`:                                     "startDate",
		`{"project":"DEMO","name":"New","releaseDate":"0000-01-01"}`:                        "releaseDate",
		`{"project":"DEMO","name":"New","releaseDate":"1/Jan/26"}`:                          "releaseDate",
		`{"project":"DEMO","name":"N","startDate":"2026-02-02","releaseDate":"2026-02-01"}`: "releaseDate",
		`{"project":"DEMO","name":"New","description":"` + long(16385) + `"}`:               "description",
		`{"project":"DEMO","name":"New","driver":"` + s.mei + `"}`:                          "driver",
		`{"project":"DEMO","name":"New","moveUnfixedIssuesTo":"x"}`:                         "moveUnfixedIssuesTo",
	} {
		if ada.want(400, "POST", versionPath, body).at("errors", field) == nil {
			t.Errorf("no error of %s for %.80s", field, body)
		}
	}
	ada.want(400, "PUT", path, `{"projectId":`+projectID(ada, "SHOP")+`}`)
	ada.want(400, "PUT", path, `{"name":""}`)
	equal(t, "start after the release", ada.want(400, "PUT", path, `{"startDate":"2999-01-01"}`).at("errors", "startDate") != nil, true)
	put(`{"name":"` + strings.Repeat("א", 255) + `"}`)

	// Members read, and outsiders learn nothing.
	mei.want(403, "POST", versionPath, `{"project":"DEMO","name":"Mine"}`)
	missing := fmt.Sprint(noam.want(404, "GET", versionPath+"/999", "").body)
	for _, r := range []struct{ method, path, body string }{
		{"PUT", path, `{"name":"Mine"}`}, {"POST", path + "/move", `{"position":"First"}`},
		{"POST", path + "/removeAndSwap", `{}`}, {"PUT", path + "/mergeto/" + id, ""},
	} {
		mei.want(403, r.method, r.path, r.body)
		equal(t, r.method+r.path, fmt.Sprint(noam.want(404, r.method, r.path, r.body).body), missing)
		s.anonymous().want(401, r.method, r.path, r.body)
	}
	for _, p := range []string{path, path + "/relatedIssueCounts", path + "/unresolvedIssueCount"} {
		equal(t, p, fmt.Sprint(noam.want(404, "GET", p, "").body), missing)
		mei.want(200, "GET", p, "")
	}
	noam.want(404, "POST", versionPath, `{"project":"DEMO","name":"Mine"}`)
	mei.want(404, "GET", versionPath+"/"+other, "")
	mei.want(404, "GET", versionPath+"/x", "")
	board := fmt.Sprint(ada.want(200, "GET", boardPath+"?projectKeyOrId=DEMO", "").at("values", 0, "id"))
	for _, list := range []string{projectPath + "/DEMO/version", projectPath + "/DEMO/versions", boardPath + "/" + board + "/version"} {
		mei.want(200, "GET", list, "")
		noam.want(404, "GET", list, "")
		s.anonymous().want(401, "GET", list, "")
	}
	ada.want(200, "PUT", projectPath+"/DEMO", `{"key":"NEW"}`)
	equal(t, "new key", len(mei.want(200, "GET", projectPath+"/NEW/versions", "").at().([]any)), 1)
	ada.want(204, "DELETE", projectPath+"/NEW", "")
	ada.want(404, "GET", path, "")
	ada.want(200, "POST", projectPath+"/NEW/restore", "")
	ada.want(200, "GET", path, "")
}

func TestVersionLists(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	const page, all = projectPath + "/DEMO/version", projectPath + "/DEMO/versions"
	equal(t, "none", len(mei.want(200, "GET", all, "").at().([]any)), 0)
	newVersion(ada, "DEMO", "b", `,"description":"Z","releaseDate":"2026-03-01","startDate":"2026-01-01","released":true`)
	newVersion(ada, "DEMO", "C", `,"description":"x","releaseDate":"2026-02-01"`)
	newVersion(ada, "DEMO", "a", `,"startDate":"2025-01-01"`)
	newVersion(ada, "DEMO", "old", `,"released":true,"archived":true`)
	equal(t, "all", versionNames(mei, all), "b, C, a, old")
	for query, want := range map[string]string{
		"": "b, C, a, old", "?orderBy=name": "a, b, C, old", "?orderBy=-name": "old, C, b, a", "?orderBy=-sequence": "old, a, C, b", "?orderBy=%2Bsequence": "b, C, a, old",
		"?orderBy=releaseDate": "C, b, a, old", "?orderBy=-releaseDate": "b, C, a, old", "?orderBy=startDate": "a, b, C, old", "?orderBy=description": "a, old, C, b",
		"?query=Z": "b", "?query=C": "C", "?query=%25": "", "?status=released": "b", "?status=unreleased": "C, a", "?status=archived": "old", "?status=released,archived": "b, old",
		"?startAt=1&maxResults=2": "C, a", "?startAt=9": "", "?expand=operations": "b, C, a, old",
	} {
		equal(t, query, versionNames(mei, page+query), want)
	}
	mei.want(400, "GET", page+"?orderBy=id", "")
	mei.want(400, "GET", page+"?status=open", "")
	first := mei.want(200, "GET", page+"?maxResults=2", "")
	equal(t, "total", first.at("total"), 4.0)
	equal(t, "last", first.at("isLast"), false)

	board := boardPath + "/" + fmt.Sprint(ada.want(200, "GET", boardPath+"?projectKeyOrId=DEMO", "").at("values", 0, "id")) + "/version"
	equal(t, "board", versionNames(mei, board), "b, C, a, old")
	equal(t, "released", versionNames(mei, board+"?released=true"), "b, old")
	equal(t, "unreleased", versionNames(mei, board+"?released=false&maxResults=1"), "C")
	mei.want(400, "GET", board+"?released=maybe", "")
}

func TestVersionOrder(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	ids := map[string]string{}
	for _, name := range []string{"A", "B", "C", "D"} {
		ids[name] = newVersion(ada, "DEMO", name, "")
	}
	newShop(ada)
	foreign := newVersion(ada, "SHOP", "S", "")
	move := func(status int, name, body string) reply {
		t.Helper()
		return ada.want(status, "POST", versionPath+"/"+ids[name]+"/move", body)
	}
	after := func(id string) string { return `{"after":"https://elsewhere.example/rest/api/3/version/` + id + `"}` }
	for _, tc := range []struct{ name, body, want string }{
		{"C", `{"position":"First"}`, "C, A, B, D"}, {"C", `{"position":"Earlier"}`, "C, A, B, D"},
		{"C", `{"position":"Later"}`, "A, C, B, D"}, {"D", `{"position":"Earlier"}`, "A, C, D, B"},
		{"A", `{"position":"Last"}`, "C, D, B, A"}, {"A", `{"position":"Later"}`, "C, D, B, A"},
		{"C", after(ids["B"]), "D, B, C, A"}, {"A", after(ids["D"]), "D, A, B, C"},
	} {
		equal(t, "the version", move(200, tc.name, tc.body).at("name"), tc.name)
		equal(t, tc.name+tc.body, versionNames(ada, projectPath+"/DEMO/versions"), tc.want)
	}
	missing := fmt.Sprint(move(404, "A", after("999")).body)
	equal(t, "another project", fmt.Sprint(move(404, "A", after(foreign)).body), missing)
	equal(t, "itself", fmt.Sprint(move(404, "A", after(ids["A"])).body), missing)
	for _, body := range []string{`{}`, `{"position":"Middle"}`, `{"position":"First","after":"x"}`} {
		move(400, "A", body)
	}
	newVersion(ada, "DEMO", "E", "")
	equal(t, "new ones are last", versionNames(ada, projectPath+"/DEMO/versions"), "D, A, B, C, E")
}

func TestVersionCounts(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	path := versionPath + "/" + newVersion(ada, "DEMO", "1.0", "")
	newVersion(ada, "DEMO", "2.0", "")
	one := having("fixVersions", "1.0")
	newTask(mei, "DEMO", "Task", one)
	newTask(mei, "DEMO", "Task", one+having("versions", "1.0", "2.0"))
	finish(t, mei, newTask(mei, "DEMO", "Task", one))
	_, level := secureDemo(ada, `{"name":"Admins","members":[]}`)
	hidden := newTask(ada, "DEMO", "Task", one+having("versions", "1.0"))
	ada.want(204, "PUT", issuePath+"/"+hidden, `{"fields":{"security":{"id":"`+level+`"}}}`)
	for _, tc := range []struct {
		c                            *client
		fixed, affected, open, total float64
	}{{mei, 3, 1, 2, 3}, {ada, 4, 2, 3, 4}} {
		got := tc.c.want(200, "GET", path+"/relatedIssueCounts", "")
		equal(t, "fixed", got.at("issuesFixedCount"), tc.fixed)
		equal(t, "affected", got.at("issuesAffectedCount"), tc.affected)
		equal(t, "custom fields", len(got.at("customFieldUsage").([]any)), 0)
		got = tc.c.want(200, "GET", path+"/unresolvedIssueCount", "")
		equal(t, "open", got.at("issuesUnresolvedCount"), tc.open)
		equal(t, "total", got.at("issuesCount"), tc.total)
		for _, got := range []any{
			tc.c.want(200, "GET", path+"?expand=operations,issuesstatus", "").at("issuesStatusForFixVersion"),
			tc.c.want(200, "GET", projectPath+"/DEMO/version?expand=issuesstatus", "").at("values", 0, "issuesStatusForFixVersion"),
			tc.c.want(200, "GET", projectPath+"/DEMO/versions?expand=issuesstatus", "").at(0, "issuesStatusForFixVersion"),
		} {
			equal(t, "progress", fmt.Sprint(got), fmt.Sprintf("map[done:1 inProgress:0 toDo:%v unmapped:0]", tc.open))
		}
	}
	equal(t, "not asked for", mei.want(200, "GET", path, "").at("issuesStatusForFixVersion"), nil)
}

// finish moves an issue to a status that finishes it.
func finish(t *testing.T, c *client, key string) {
	t.Helper()
	moves := c.want(200, "GET", issuePath+"/"+key+"/transitions", "")
	for _, m := range moves.at("transitions").([]any) {
		m := m.(map[string]any)
		if m["to"].(map[string]any)["statusCategory"].(map[string]any)["key"] == "done" {
			c.want(204, "POST", issuePath+"/"+key+"/transitions", fmt.Sprintf(`{"transition":{"id":%q}}`, m["id"]))
			return
		}
	}
	t.Fatal("no move finishes ", key)
}

func TestIssueVersions(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	const one = issuePath + "/DEMO-1"
	newTask(mei, "DEMO", "Task", "")
	form := func(field string) any {
		t.Helper()
		return mei.want(200, "GET", one+"/editmeta", "").at("fields", field)
	}
	// Without versions there are no fields.
	equal(t, "field", form("fixVersions"), nil)
	equal(t, "value", shipped(mei, "DEMO-1"), " / ")
	equal(t, "error", mei.want(400, "PUT", one, `{"fields":{"versions":[]}}`).at("errors", "versions") != nil, true)

	first, second := newVersion(ada, "DEMO", "Beta", `,"releaseDate":"2026-05-06","startDate":"2026-05-05"`), newVersion(ada, "DEMO", "alpha", "")
	old := newVersion(ada, "DEMO", "Old", "")
	newShop(ada)
	secret := newVersion(ada, "SHOP", "Secret", "")
	for _, tc := range []struct{ body, want string }{
		{`{"fields":{"fixVersions":[{"name":"ALPHA"},{"id":"` + first + `"}],"versions":[{"name":"Old"}]}}`, "Old / Beta, alpha"},
		{`{"update":{"fixVersions":[{"remove":{"name":"beta"}}],"versions":[{"add":{"id":` + first + `}},{"add":{"name":"Beta"}}]}}`, "Beta, Old / alpha"},
		{`{"update":{"fixVersions":[{"set":[{"id":"` + first + `"}]}]}}`, "Beta, Old / Beta"},
		{`{"fields":{"fixVersions":null}}`, "Beta, Old / "},
		{`{"fields":{"summary":"Two"}}`, "Beta, Old / "},
	} {
		mei.want(204, "PUT", one, tc.body)
		equal(t, tc.body, shipped(mei, "DEMO-1"), tc.want)
	}
	equal(t, "history", versionHistory(mei, "DEMO-1"), fmt.Sprintf("versions+Old/%[3]s fixVersions+Beta/%[1]s fixVersions+alpha/%[2]s versions+Beta/%[1]s fixVersions-Beta/%[1]s fixVersions-alpha/%[2]s fixVersions+Beta/%[1]s fixVersions-Beta/%[1]s", first, second, old))
	got := mei.want(200, "GET", one, "").at("fields", "versions", 0).(map[string]any)
	equal(t, "release date", got["releaseDate"], "2026-05-06")
	equal(t, "marks", fmt.Sprint(got["released"], got["archived"]), "false false")
	equal(t, "the rest stays out", fmt.Sprint(got["startDate"], got["projectId"]), "<nil> <nil>")

	// An archived version stays where it is, and nothing new gets it.
	ada.want(200, "PUT", versionPath+"/"+old, `{"archived":true}`)
	field := mei.want(200, "GET", one+"/editmeta", "")
	equal(t, "choices", field.texts(field.at("fields", "versions", "allowedValues"), "name"), "Beta, alpha")
	mei.want(204, "PUT", one, `{"fields":{"versions":[{"name":"Old"},{"name":"alpha"}]}}`)
	equal(t, "kept", shipped(mei, "DEMO-1"), "alpha, Old / ")
	// One of a hidden project is as unknown as one that doesn't exist, and so is an archived one.
	refusal := ""
	for _, value := range []string{`[{"id":"999"}]`, `[{"id":"` + secret + `"}]`, `[{"name":"Secret"}]`, `[{"name":"Old"}]`, `[{}]`, `["Beta"]`, `"Beta"`, `[null]`} {
		body := fmt.Sprint(mei.want(400, "PUT", one, `{"fields":{"fixVersions":`+value+`}}`).body)
		if refusal == "" {
			refusal = body
		}
		equal(t, value, body, refusal)
		mei.want(400, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"No","versions":`+value+`}}`)
	}
	mei.want(400, "PUT", one, `{"update":{"fixVersions":[{"add":{"name":"Old"}}]}}`)
	mei.want(400, "PUT", one, `{"update":{"fixVersions":[{"edit":{"name":"Beta"}}]}}`)
	mei.want(204, "PUT", one, `{"update":{"versions":[{"remove":{"name":"Old"}}]}}`)
	mei.want(400, "PUT", one, `{"update":{"versions":[{"add":{"name":"Old"}}]}}`)
	equal(t, "after refusals", shipped(mei, "DEMO-1"), "alpha / ")

	ada.want(200, "PUT", versionPath+"/"+second, `{"name":"Gamma"}`)
	equal(t, "new name", shipped(mei, "DEMO-1"), "Gamma / ")
	equal(t, "old name", strings.Contains(versionHistory(mei, "DEMO-1"), "Gamma"), false)
}

func TestRequiredVersions(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	ada.want(204, "POST", "/rest/gidora/1/screens", `{"version":1,"action":"update","id":"1","fields":[{"key":"fixVersions","create":true,"edit":true,"page":true,"required":true}]}`)
	newTask(ada, "DEMO", "Task", "")
	id := newVersion(ada, "DEMO", "1.0", "")
	equal(t, "needed", ada.want(400, "POST", issuePath, newIssueBody("No")).at("errors", "fixVersions") != nil, true)
	newTask(ada, "DEMO", "Task", having("fixVersions", "1.0"))
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Two"}}`)
	mei.want(400, "PUT", issuePath+"/DEMO-2", `{"fields":{"fixVersions":[]}}`)
	// Nobody could choose an archived one.
	ada.want(200, "PUT", versionPath+"/"+id, `{"archived":true}`)
	newTask(ada, "DEMO", "Task", "")
	mei.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"fixVersions":[]}}`)
	equal(t, "still a field", mei.want(200, "GET", issuePath+"/DEMO-2/editmeta", "").at("fields", "fixVersions", "required"), false)
}

func TestReleaseVersion(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ids := map[string]string{}
	for name, more := range map[string]string{"1.0": "", "1.1": "", "0.9": `,"released":true`, "0.8": `,"archived":true`} {
		ids[name] = newVersion(ada, "DEMO", name, more)
	}
	newShop(ada)
	foreign := newVersion(ada, "SHOP", "Foreign", "")
	ada.want(200, "POST", versionPath+"/"+ids["1.1"]+"/move", `{"position":"Last"}`)
	one := having("fixVersions", "1.0")
	newTask(mei, "DEMO", "Task", one+having("versions", "1.0"))
	newTask(mei, "DEMO", "Task", having("fixVersions", "1.0", "1.1"))
	finish(t, mei, newTask(mei, "DEMO", "Task", one))
	newTask(ada, "DEMO", "Task", one)
	_, level := secureDemo(ada, `{"name":"Admins","members":[]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-4", `{"fields":{"security":{"id":"`+level+`"}}}`)
	ada.want(200, "PUT", projectPath+"/DEMO", `{"leadAccountId":"`+s.mei+`"}`)
	mei.want(404, "GET", issuePath+"/DEMO-4", "")

	path := versionPath + "/" + ids["1.0"]
	to := func(id string) string {
		return `"moveUnfixedIssuesTo":"http://localhost` + versionPath + `/` + id + `"`
	}
	refusal := ""
	for _, id := range []string{"999", foreign, ids["1.0"], ids["0.9"], ids["0.8"], "x"} {
		body := fmt.Sprint(mei.want(400, "PUT", path, `{"released":true,`+to(id)+`}`).body)
		if refusal == "" {
			refusal = body
		}
		equal(t, "refusal for "+id, body, refusal)
	}
	mei.want(400, "PUT", path, `{`+to(ids["1.1"])+`}`)
	equal(t, "nothing happened", mei.want(200, "GET", path, "").at("released"), false)
	equal(t, "nothing moved", shipped(mei, "DEMO-1"), "1.0 / 1.0")

	got := mei.want(200, "PUT", path, `{"released":true,"releaseDate":"2026-07-08",`+to(ids["1.1"])+`}`)
	equal(t, "released", got.at("released"), true)
	equal(t, "date", got.at("releaseDate"), "2026-07-08")
	for key, want := range map[string]string{"DEMO-1": "1.0 / 1.1", "DEMO-2": " / 1.1", "DEMO-3": " / 1.0", "DEMO-4": " / 1.1"} {
		equal(t, key, shipped(ada, key), want)
	}
	moved := fmt.Sprintf("fixVersions-1.0/%s fixVersions+1.1/%s", ids["1.0"], ids["1.1"])
	for key, want := range map[string]string{"DEMO-1": moved, "DEMO-2": "fixVersions-1.0/" + ids["1.0"], "DEMO-3": "", "DEMO-4": moved} {
		equal(t, "history of "+key, versionHistory(ada, key), want)
	}
	// Again changes nothing, whatever it names.
	mei.want(200, "PUT", path, `{"released":true,`+to("999")+`}`)
	// Taking it back brings no issue back.
	mei.want(200, "PUT", path, `{"released":false}`)
	equal(t, "after taking it back", shipped(mei, "DEMO-1"), "1.0 / 1.1")
	// Without a target, unfinished issues stay.
	mei.want(200, "PUT", versionPath+"/"+ids["1.1"], `{"released":true}`)
	equal(t, "left alone", shipped(mei, "DEMO-1"), "1.0 / 1.1")
}

func TestDeleteVersion(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ids := map[string]string{}
	for _, name := range []string{"A", "B", "C", "D"} {
		ids[name] = newVersion(ada, "DEMO", name, "")
	}
	archived := newVersion(ada, "DEMO", "Old", `,"archived":true`)
	newShop(ada)
	foreign := newVersion(ada, "SHOP", "Foreign", "")
	both := having("versions", "A") + having("fixVersions", "A")
	newTask(mei, "DEMO", "Task", both)
	newTask(mei, "DEMO", "Task", having("versions", "A", "C")+having("fixVersions", "A", "B"))
	newTask(ada, "DEMO", "Task", both)
	_, level := secureDemo(ada, `{"name":"Admins","members":[]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-3", `{"fields":{"security":{"id":"`+level+`"}}}`)
	ada.want(200, "PUT", projectPath+"/DEMO", `{"leadAccountId":"`+s.mei+`"}`)

	path := versionPath + "/" + ids["A"]
	refusal := ""
	for _, to := range []string{"999", foreign, archived, ids["A"]} {
		got := mei.want(400, "POST", path+"/removeAndSwap", `{"moveFixIssuesTo":`+to+`}`)
		if refusal == "" {
			refusal = fmt.Sprint(got.body)
		}
		equal(t, "refusal for "+to, fmt.Sprint(got.body), refusal)
		equal(t, "field", mei.want(400, "POST", path+"/removeAndSwap", `{"moveAffectedIssuesTo":`+to+`}`).at("errors", "moveAffectedIssuesTo") != nil, true)
	}
	mei.want(400, "POST", path+"/removeAndSwap", `{"customFieldReplacementList":[{"customFieldId":1,"moveTo":2}]}`)
	mei.want(404, "PUT", path+"/mergeto/999", "")
	mei.want(404, "PUT", path+"/mergeto/"+foreign, "")
	mei.want(400, "PUT", path+"/mergeto/"+archived, "")
	mei.want(400, "PUT", path+"/mergeto/"+ids["A"], "")
	equal(t, "nothing changed", shipped(mei, "DEMO-2"), "A, C / A, B")

	mei.want(204, "POST", path+"/removeAndSwap", `{"moveFixIssuesTo":`+ids["B"]+`,"moveAffectedIssuesTo":`+ids["C"]+`}`)
	mei.want(404, "GET", path, "")
	swapped := fmt.Sprintf("fixVersions-A/%[1]s fixVersions+B/%[2]s versions-A/%[1]s versions+C/%[3]s", ids["A"], ids["B"], ids["C"])
	for key, history := range map[string]string{"DEMO-1": swapped, "DEMO-2": fmt.Sprintf("fixVersions-A/%[1]s versions-A/%[1]s", ids["A"]), "DEMO-3": swapped} {
		equal(t, key, shipped(ada, key), "C / B")
		equal(t, "history of "+key, versionHistory(ada, key), history)
	}
	// Merging moves both fields.
	mei.want(204, "PUT", versionPath+"/"+ids["C"]+"/mergeto/"+ids["D"], "")
	mei.want(204, "PUT", versionPath+"/"+ids["B"]+"/mergeto/"+ids["D"], "")
	equal(t, "merged", shipped(ada, "DEMO-3"), "D / D")
	mei.want(204, "POST", versionPath+"/"+ids["D"]+"/removeAndSwap", `{}`)
	equal(t, "without", shipped(ada, "DEMO-3"), " / ")
}

// Whoever saves an issue and whoever deletes the version wait for each other.
func TestDeleteVersionWhileSaving(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	next := newVersion(ada, "DEMO", "Next", "")
	for n := range 6 {
		newTask(mei, "DEMO", "Task", "")
		id := newVersion(ada, "DEMO", fmt.Sprint("1.", n), "")
		var wg sync.WaitGroup
		wg.Go(func() {
			status, err := mei.send("PUT", fmt.Sprintf("%s/DEMO-%d", issuePath, n+1), `{"fields":{"fixVersions":[{"id":"`+id+`"}]}}`)
			if err != nil || status != 204 && status != 400 {
				t.Errorf("edit: %d %v", status, err)
			}
		})
		wg.Go(func() {
			if status, err := ada.send("POST", versionPath+"/"+id+"/removeAndSwap", `{"moveFixIssuesTo":`+next+`}`); err != nil || status != 204 {
				t.Errorf("deletion: %d %v", status, err)
			}
		})
		wg.Wait()
		if got := shipped(mei, fmt.Sprintf("DEMO-%d", n+1)); got != " / Next" && got != " / " {
			t.Errorf("versions after both = %q", got)
		}
	}
	equal(t, "left over", s.count("SELECT count(*) FROM versions"), 1)
}

func TestVersionSearch(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	newVersion(ada, "DEMO", "1.0", `,"released":true`)
	two := newVersion(ada, "DEMO", "2.0", `,"released":true`)
	newVersion(ada, "DEMO", "3.0", "")
	newVersion(ada, "DEMO", "4.0", "")
	old := newVersion(ada, "DEMO", "Old", "")
	digits := newVersion(ada, "DEMO", two, "") // named like the ID of another
	newShop(ada)
	newVersion(ada, "SHOP", "2.0", `,"released":true`)
	newVersion(ada, "SHOP", "Secret", "")
	newTask(mei, "DEMO", "Task", having("fixVersions", "1.0", "2.0")+having("versions", "3.0"))
	newTask(mei, "DEMO", "Task", having("fixVersions", "3.0"))
	newTask(mei, "DEMO", "Task", "")
	newTask(mei, "DEMO", "Task", having("fixVersions", "Old", "4.0"))
	newTask(ada, "SHOP", "Task", having("fixVersions", "2.0", "Secret"))
	ada.want(200, "PUT", versionPath+"/"+old, `{"archived":true}`)
	for query, want := range map[string]string{
		`fixVersion = 2.0`: "DEMO-1", `fixVersion = ` + two: "DEMO-1", `fixVersion = ` + digits: "", `fixVersion != 2.0`: "DEMO-2, DEMO-4", `NOT fixVersion = 2.0`: "DEMO-2, DEMO-4",
		`fixVersion IN (1.0, "3.0")`: "DEMO-1, DEMO-2", `fixVersion NOT IN (1.0, "3.0")`: "DEMO-4", `NOT fixVersion IN (1.0)`: "DEMO-2, DEMO-4",
		`fixVersion IS EMPTY`: "DEMO-3", `fixVersion IS NOT EMPTY`: "DEMO-1, DEMO-2, DEMO-4", `fixVersion = EMPTY`: "DEMO-3", `NOT fixVersion IS EMPTY`: "DEMO-1, DEMO-2, DEMO-4",
		`affectedVersion = 3.0`: "DEMO-1", `affectedVersion IS EMPTY`: "DEMO-2, DEMO-3, DEMO-4", `affectedVersion = 2.0`: "", `fixVersion = old`: "DEMO-4",
		`fixVersion IN releasedVersions()`: "DEMO-1", `fixVersion IN unreleasedVersions(DEMO)`: "DEMO-2, DEMO-4", `fixVersion NOT IN unreleasedVersions()`: "DEMO-1",
		`fixVersion = latestReleasedVersion(demo)`: "DEMO-1", `fixVersion != latestReleasedVersion("Demo")`: "DEMO-2, DEMO-4",
		`fixVersion = earliestUnreleasedVersion(DEMO)`: "DEMO-2", `affectedVersion IN (1.0, earliestUnreleasedVersion(DEMO))`: "DEMO-1",
		`fixVersion IN (earliestUnreleasedVersion(DEMO), latestReleasedVersion(DEMO), releasedVersions())`: "DEMO-1, DEMO-2",
	} {
		equal(t, query, mei.found(query), want)
	}
	equal(t, "in both projects", ada.found("fixVersion = 2.0"), "DEMO-1, SHOP-1")
	equal(t, "of both projects", ada.found("fixVersion IN releasedVersions()"), "DEMO-1, SHOP-1")
	equal(t, "of each project", ada.found("fixVersion IN (latestReleasedVersion(DEMO), earliestUnreleasedVersion(SHOP))"), "DEMO-1, SHOP-1")
	equal(t, "of a project without any", ada.found("affectedVersion = latestReleasedVersion(SHOP)"), "")

	// Nobody learns of a hidden project or its versions.
	refusal := func(query, name string) string {
		t.Helper()
		return strings.ReplaceAll(fmt.Sprint(mei.want(400, "POST", searchPath, fmt.Sprintf(`{"jql":%q}`, fmt.Sprintf(query, name))).body), name, "")
	}
	equal(t, "hidden version", refusal("fixVersion = %s", "Secret"), refusal("fixVersion = %s", "Absent"))
	equal(t, "hidden project", refusal("fixVersion = latestReleasedVersion(%s)", "SHOP"), refusal("fixVersion = latestReleasedVersion(%s)", "NONE"))
	refusal("fixVersion IN releasedVersions(%s)", "SHOP")
	noam.want(400, "POST", searchPath, `{"jql":"fixVersion = 2.0"}`)
	equal(t, "an outsider", noam.found("fixVersion IN releasedVersions()"), "")
	for _, query := range []string{"ORDER BY fixVersion", "fixVersion ~ 2.0", "fixVersion < 2.0", "fixVersion = currentUser()"} {
		mei.want(400, "POST", searchPath, fmt.Sprintf(`{"jql":%q}`, query))
	}
	parsed := mei.want(200, "POST", "/rest/api/3/jql/parse", `{"queries":["fixVersion in releasedVersions(DEMO) and affectedVersion = latestReleasedVersion(DEMO)"]}`)
	equal(t, "function in a list", fmt.Sprint(parsed.at("queries", 0, "structure", "where", "clauses", 0, "operand", "values", 0)), "map[arguments:[DEMO] function:releasedVersions]")
	equal(t, "function", fmt.Sprint(parsed.at("queries", 0, "structure", "where", "clauses", 1, "operand", "function")), "latestReleasedVersion")

	// What comes next, what was released last, and archived ones.
	same(t, "suggestions", mei.suggested("fixVersion", ""), "3.0", "4.0", digits, "2.0", "1.0", "Old")
	same(t, "affected", mei.suggested("affectedVersion", "OL"), "Old")
	same(t, "hidden", mei.suggested("fixVersion", "secret"))
	same(t, "outsider", noam.suggested("fixVersion", ""))
	ada.want(204, "DELETE", projectPath+"/SHOP", "")
	ada.want(400, "POST", searchPath, `{"jql":"fixVersion = Secret"}`)
	ada.want(400, "POST", searchPath, `{"jql":"fixVersion in releasedVersions(SHOP)"}`)
	same(t, "in the trash", ada.suggested("fixVersion", "secret"))
}

func TestVersionWebhooks(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	one, two := newVersion(h.ada, "DEMO", "1.0", ""), newVersion(h.ada, "DEMO", "2.0", "")
	newTask(h.mei, "DEMO", "Task", "")
	h.hook("/versions", "jira:issue_updated", `,"jql":"fixVersion is not empty"`)
	h.mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"fixVersions":[{"name":"1.0"}]}}`)
	arrived := h.deliver()
	equal(t, "events", len(arrived), 1)
	body := string(arrived[0].raw)
	for _, part := range []string{`"fixVersions":[{`, `"field":"fixVersions"`, `"to":"` + one + `"`, `"toString":"1.0"`} {
		if !strings.Contains(body, part) {
			t.Errorf("no %s in %s", part, body)
		}
	}
	h.ada.want(200, "PUT", versionPath+"/"+one, `{"released":true,"moveUnfixedIssuesTo":"`+versionPath+`/`+two+`"}`)
	equal(t, "moved", shipped(h.mei, "DEMO-1"), " / 2.0")
	h.ada.want(204, "PUT", versionPath+"/"+two+"/mergeto/"+one, "")
	equal(t, "after a release and a merge", len(h.deliver()), 0)
	equal(t, "waiting", h.waiting(), 0)
}
