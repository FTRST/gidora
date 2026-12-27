package server

import (
	"fmt"
	"strings"
	"testing"
)

const homePath = "/rest/gidora/1/home"
const countsPath = "/rest/gidora/1/issue-counts"

func TestHomeDashboard(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	demo := projectNumber(ada, "DEMO")
	equal(t, "no choice", mei.want(200, "GET", homePath, "").at("dashboardId"), nil)
	share := `,"sharePermissions":[{"type":"project","project":{"id":"` + demo + `"}}]}`
	id := ada.want(200, "POST", dashboardPath, `{"name":"Team"`+share).at("id").(string)
	other := ada.want(200, "POST", dashboardPath, `{"name":"Other"`+share).at("id").(string)
	choose := func(id string) string { return "/rest/gidora/1/dashboard/" + id + "/home" }

	noam.want(404, "PUT", choose(id), "")
	noam.want(404, "PUT", choose("99999"), "")
	noam.want(404, "PUT", choose("x"), "")
	mei.site.anonymous().want(401, "GET", homePath, "")
	mei.want(204, "PUT", choose(id), "")
	equal(t, "chosen", mei.want(200, "GET", homePath, "").at("dashboardId"), id)
	equal(t, "of someone else", ada.want(200, "GET", homePath, "").at("dashboardId"), nil)
	mei.want(204, "PUT", choose(other), "")
	// Another page can still show the button for the one before.
	mei.want(204, "DELETE", choose(id), "")
	equal(t, "replaced", mei.want(200, "GET", homePath, "").at("dashboardId"), other)

	ada.want(200, "PUT", dashboardPath+"/"+other, `{"name":"Other"}`)
	equal(t, "no longer shared", mei.want(200, "GET", homePath, "").at("dashboardId"), nil)
	ada.want(200, "PUT", dashboardPath+"/"+other, `{"name":"Other"`+share)
	equal(t, "shared again", mei.want(200, "GET", homePath, "").at("dashboardId"), other)
	mei.want(204, "DELETE", choose(other), "")
	equal(t, "taken back", mei.want(200, "GET", homePath, "").at("dashboardId"), nil)
	mei.want(204, "PUT", choose(other), "")
	ada.want(204, "DELETE", dashboardPath+"/"+other, "")
	equal(t, "deleted", mei.want(200, "GET", homePath, "").at("dashboardId"), nil)
}

// countText is the values, those without one and the others, such as "ui 2, none 1, 3 others 4".
func countText(r reply) string {
	var out []string
	for _, v := range r.at("values").([]any) {
		v := v.(map[string]any)
		text := fmt.Sprintf("%v %v", v["name"], v["count"])
		if v["project"] != nil {
			text += fmt.Sprintf(" in %v", v["project"])
		}
		out = append(out, text)
	}
	if empty, ok := r.at("empty").(map[string]any); ok {
		out = append(out, fmt.Sprintf("none %v", empty["count"]))
	}
	if others, ok := r.at("others").(map[string]any); ok {
		out = append(out, fmt.Sprintf("%v others %v", others["values"], others["count"]))
	}
	return strings.Join(out, ", ")
}

func TestIssueCounts(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	add := func(c *client, project, fields string) {
		t.Helper()
		c.want(201, "POST", issuePath, `{"fields":{"project":{"key":"`+project+`"},"issuetype":{"name":"Task"},"summary":"Work"`+fields+`}}`)
	}
	component := func(project, name string) string {
		t.Helper()
		return ada.want(201, "POST", "/rest/api/3/component", `{"project":"`+project+`","name":"`+name+`"}`).at("id").(string)
	}
	ada.want(201, "POST", projectPath, `{"key":"OPEN","name":"Open"}`)
	ada.want(204, "PUT", "/rest/gidora/1/project/OPEN/member/"+s.mei, "")
	ada.want(201, "POST", projectPath, `{"key":"HUSH","name":"Hush"}`)
	shop, open, hush := component("DEMO", "Shop"), component("OPEN", "Shop"), component("HUSH", "Secret")
	add(ada, "DEMO", `,"labels":["a","b"],"assignee":{"id":"`+s.mei+`"},"components":[{"id":"`+shop+`"}]`)
	add(ada, "DEMO", `,"labels":["b","c"],"priority":{"name":"High"}`)
	add(ada, "DEMO", `,"labels":["b"],"assignee":{"id":"`+s.ada+`"}`)
	add(ada, "OPEN", `,"components":[{"id":"`+open+`"}]`)
	add(ada, "HUSH", `,"labels":["hidden"],"components":[{"id":"`+hush+`"}]`)

	for field, want := range map[string]string{
		"labels":     "b 3, a 1, c 1, none 1",
		"assignee":   "Ada Bello 1, Mei Tanaka 1, none 2",
		"priority":   "Medium 3, High 1",
		"status":     "To Do 4",
		"issuetype":  "Task 4",
		"reporter":   "Ada Bello 4",
		"project":    "Demo 3, Open 1",
		"resolution": "none 4",
		"component":  "Shop 1 in DEMO, Shop 1 in OPEN, none 2",
		"fixVersion": "none 4",
	} {
		got := mei.want(200, "POST", countsPath, `{"field":"`+field+`"}`)
		equal(t, field, countText(got), want)
		equal(t, field+" total", got.at("total"), float64(4))
		// Each number is what a search for it finds.
		for _, v := range got.at("values").([]any) {
			v := v.(map[string]any)
			body := fmt.Sprintf(`{"jql":%q}`, v["jql"])
			equal(t, body, mei.want(200, "POST", "/rest/api/3/search/approximate-count", body).at("count"), v["count"])
		}
	}
	// One issue has two of the others, but it's still one issue.
	equal(t, "limit", countText(mei.want(200, "POST", countsPath, `{"field":"labels","maxValues":1}`)), "b 3, none 1, 2 others 2")
	equal(t, "nobody", mei.want(200, "POST", countsPath, `{"field":"assignee","jql":"assignee IS EMPTY AND assignee IS NOT EMPTY"}`).at("total"), float64(0))
	narrowed := mei.want(200, "POST", countsPath, `{"field":"labels","jql":"labels = a OR labels = c ORDER BY created"}`)
	equal(t, "query", countText(narrowed), "b 2, a 1, c 1")
	equal(t, "query without its order", narrowed.at("jql"), `labels = "a" OR labels = "c"`)
	equal(t, "nothing visible", noam.want(200, "POST", countsPath, `{"field":"labels"}`).at("total"), float64(0))
	s.anonymous().want(401, "POST", countsPath, `{"field":"labels"}`)

	for body, field := range map[string]string{
		`{"field":"summary"}`:                             "field",
		`{"field":""}`:                                    "field",
		`{"field":"cf[99]"}`:                              "field",
		`{"field":"i.id; --"}`:                            "field",
		`{"field":"\u0000"}`:                              "field",
		`{"field":"status","maxValues":0}`:                "maxValues",
		`{"field":"status","maxValues":51}`:               "maxValues",
		`{"field":"status","filterId":"1","jql":"x = 1"}`: "jql",
	} {
		if mei.want(400, "POST", countsPath, body).at("errors", field) == nil {
			t.Errorf("%s has no error for %s", body, field)
		}
	}
	mei.want(400, "POST", countsPath, `{"field":"status","jql":"project = HUSH"}`)
	mei.want(400, "POST", countsPath, `{"field":"status","jql":"text ~ \"\u0000\""}`)
	mei.want(404, "POST", countsPath, `{"field":"status","filterId":"x"}`)
}

func TestIssueCountsOfCustomFields(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	field := ada.want(201, "POST", "/rest/api/3/field", `{"name":"Colour","type":"com.atlassian.jira.plugin.system.customfieldtypes:multiselect"}`).at("id").(string)
	number := strings.TrimPrefix(field, "customfield_")
	context := ada.want(200, "GET", "/rest/api/3/field/"+field+"/context", "").at("values", 0, "id").(string)
	options := ada.want(200, "POST", "/rest/api/3/field/"+field+"/context/"+context+"/option", `{"options":[{"value":"Red"},{"value":"Blue"}]}`)
	red := options.at("options", 0, "id").(string)
	key := mei.want(201, "POST", issuePath, newIssueBody("One")).at("key").(string)
	mei.want(201, "POST", issuePath, newIssueBody("Two"))
	// Whether the form shows the field doesn't matter here.
	if _, err := s.db.Exec(t.Context(), `INSERT INTO custom_values(issue_id, field_id, position, option_id)
		SELECT i.id, $2::text::bigint, 1, $3::text::bigint FROM issues i JOIN projects p ON p.id = i.project_id WHERE p.key || '-' || i.number = $1`, key, number, red); err != nil {
		t.Fatal(err)
	}
	got := mei.want(200, "POST", countsPath, `{"field":"cf[`+number+`]"}`)
	equal(t, "choices", countText(got), "Red 1, none 1")
	equal(t, "search", mei.want(200, "POST", "/rest/api/3/search/approximate-count", fmt.Sprintf(`{"jql":%q}`, got.at("values", 0, "jql"))).at("count"), float64(1))
}

func TestIssueCountsOfFilters(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	filter := func(jql, shares string) string {
		t.Helper()
		body := fmt.Sprintf(`{"name":%q,"jql":%q,"sharePermissions":[%s]}`, "Of "+jql, jql, shares)
		return `{"field":"status","filterId":"` + ada.want(200, "POST", "/rest/api/3/filter", body).at("id").(string) + `"}`
	}
	const everyone = `{"type":"loggedin"}`
	mei.want(404, "POST", countsPath, filter("type = Task", ""))
	mine := filter("reporter = currentUser()", everyone)
	equal(t, "as the reader", mei.want(200, "POST", countsPath, mine).at("total"), float64(1))
	equal(t, "as the owner", ada.want(200, "POST", countsPath, mine).at("total"), float64(0))
	hidden := filter("project = DEMO", everyone)
	mei.want(200, "POST", countsPath, hidden)
	refused := noam.want(400, "POST", countsPath, hidden)
	if text := fmt.Sprint(refused.body); refused.at("errors", "filter") == nil || strings.Contains(text, "DEMO") {
		t.Errorf("refused with %s", text)
	}
}

// Someone renames a dashboard after they lost sight of a project that it is shared with.
func TestDashboardKeepsHiddenShares(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	demo := projectNumber(ada, "DEMO")
	id := mei.want(200, "POST", dashboardPath, `{"name":"Team","sharePermissions":[{"type":"project","project":{"id":"`+demo+`"}}]}`).at("id").(string)
	path := dashboardPath + "/" + id
	ada.want(200, "GET", path, "")
	ada.want(204, "DELETE", "/rest/gidora/1/project/DEMO/member/"+s.mei, "")
	entry := mei.want(200, "GET", path, "").at("sharePermissions", 0).(map[string]any)
	equal(t, "type", entry["type"], "project-unknown")
	echo := fmt.Sprintf(`{"type":"project-unknown","id":%.0f}`, entry["id"])

	renamed := mei.want(200, "PUT", path, `{"name":"Renamed","sharePermissions":[`+echo+`]}`)
	equal(t, "kept", renamed.at("sharePermissions", 0, "id"), entry["id"])
	ada.want(200, "GET", path, "")
	mei.want(400, "PUT", path, `{"name":"Renamed","sharePermissions":[`+echo+`,{"type":"loggedin"}]}`)
	mei.want(400, "POST", dashboardPath, `{"name":"New","sharePermissions":[{"type":"project","project":{"id":"`+demo+`"}}]}`)
	equal(t, "of another dashboard", len(mei.want(200, "POST", dashboardPath, `{"name":"New","sharePermissions":[`+echo+`]}`).at("sharePermissions").([]any)), 0)
	bulk := func(list string) string {
		return `{"action":"changePermission","entityIds":[` + id + `],"permissionDetails":{"editPermissions":[],"sharePermissions":[` + list + `]}}`
	}
	mei.want(200, "PUT", dashboardPath+"/bulk/edit", bulk(echo))
	equal(t, "kept in bulk", len(mei.want(200, "GET", path, "").at("sharePermissions").([]any)), 1)
	mei.want(200, "PUT", dashboardPath+"/bulk/edit", bulk(""))
	equal(t, "removed", len(mei.want(200, "GET", path, "").at("sharePermissions").([]any)), 0)
}

func TestGadgetModulesOfTheApp(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	gadgets := dashboardPath + "/" + ada.want(200, "POST", dashboardPath, `{"name":"Mine"}`).at("id").(string) + "/gadget"
	for key, title := range map[string]string{"gidora:my-issues": "My open issues", "gidora:field-counts": "Issues by field"} {
		equal(t, key, ada.want(200, "POST", gadgets, `{"moduleKey":"`+key+`"}`).at("title"), title)
	}
}
