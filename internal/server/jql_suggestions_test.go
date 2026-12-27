package server

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/jql"
)

const referencePath = "/rest/api/3/jql/autocompletedata"

func suggestPath(field, typed string) string {
	return referencePath + "/suggestions?fieldName=" + url.QueryEscape(field) + "&fieldValue=" + url.QueryEscape(typed)
}

// suggested returns the values, and checks that a search accepts each of them.
func (c *client) suggested(field, typed string) []string {
	c.site.t.Helper()
	out := []string{}
	for _, item := range c.want(200, "GET", suggestPath(field, typed), "").at("results").([]any) {
		value := item.(map[string]any)["value"].(string)
		out = append(out, value)
		c.want(200, "POST", countPath, searchBody(field+" = "+jql.Quote(value)))
	}
	return out
}

func same(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func TestJQLReference(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	addField(ada, "float")
	id := addField(ada, "multiuserpicker")
	trashed := addField(ada, "select")
	ada.want(200, "POST", fieldPath+"/"+trashed+"/trash", "")
	ada.want(204, "PUT", fieldPath+"/"+id, `{"name":"Tech lead"}`)
	find := func(c *client, value string) map[string]any {
		t.Helper()
		for _, f := range c.want(200, "GET", referencePath, "").at("visibleFieldNames").([]any) {
			if f := f.(map[string]any); f["value"] == value {
				return f
			}
		}
		t.Fatalf("%s is missing", value)
		return nil
	}
	lead := find(mei, `"Tech lead"`)
	equal(t, "display name", lead["displayName"], "Tech lead - cf[10002]")
	equal(t, "reference", lead["cfid"], "cf[10002]")
	equal(t, "operators", fmt.Sprint(lead["operators"]), "[= != in not in is is not]")
	equal(t, "type", fmt.Sprint(lead["types"]), fmt.Sprint(find(mei, "assignee")["types"]))
	equal(t, "values", lead["auto"], "true")
	equal(t, "sorting", lead["orderable"], "false")
	equal(t, "values of text", find(mei, "summary")["auto"], "false")
	equal(t, "sorting", find(mei, "summary")["orderable"], "true")

	members := func(c *client) bool {
		return slices.ContainsFunc(c.want(200, "GET", referencePath, "").at("visibleFunctionNames").([]any), func(f any) bool {
			return f.(map[string]any)["value"] == "membersOf()"
		})
	}
	equal(t, "membersOf for an administrator", members(ada), true)
	equal(t, "membersOf for a member", members(mei), false)
	equal(t, "membersOf for an outsider", members(noam), false)
	for _, f := range noam.want(200, "GET", referencePath, "").at("visibleFieldNames").([]any) {
		f := f.(map[string]any)
		equal(t, fmt.Sprint(f["value"], " is in the trash"), f["cfid"] == "cf[10003]", false)
		if f["auto"] == "false" {
			equal(t, "values", len(noam.want(200, "GET", suggestPath(f["value"].(string), ""), "").at("results").([]any)), 0)
		}
		noam.want(200, "GET", suggestPath(f["value"].(string), "x"), "")
	}
	ada.site.anonymous().want(401, "GET", referencePath, "")
	ada.site.anonymous().want(401, "GET", suggestPath("project", ""), "")
}

func TestJQLSuggestions(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"Fix <b> & \"more\"","labels":["Shop","shop","100%"]}}`)
	mei.want(201, "POST", issuePath, newIssueBody("Second"))
	same(t, "types", mei.suggested("issuetype", ""), "Task", "Bug", "Story", "Epic", "Sub-task")
	same(t, "statuses", mei.suggested("status", "O"), "To Do", "In Progress", "Done")
	same(t, "categories", mei.suggested("statusCategory", "in"), "In Progress")
	same(t, "priorities", mei.suggested("priority", "LOW"), "Low", "Lowest")
	same(t, "resolutions", mei.suggested("resolution", ""), "Done")
	same(t, "projects by name", mei.suggested("project", "dem"), "DEMO")
	labels := mei.suggested("labels", "SHOP")
	slices.Sort(labels) // the database decides which case comes first
	same(t, "labels", labels, "Shop", "shop")
	same(t, "a percent sign", mei.suggested("labels", "%"), "100%")
	same(t, "an underscore", mei.suggested("labels", "_"))
	same(t, "issues by key", mei.suggested("key", "demo-1"), "DEMO-1")
	same(t, "issues by summary", mei.suggested("key", "SECOND"), "DEMO-2")
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"key":"SHOW","name":"Exhibition"}`)
	same(t, "a former project key", mei.suggested("project", "demo"), "SHOW")
	same(t, "a former issue key", mei.suggested("key", "demo-2"), "SHOW-2")

	name := func(field, typed string) any {
		t.Helper()
		return mei.want(200, "GET", suggestPath(field, typed), "").at("results", 0, "displayName")
	}
	equal(t, "highlighted", name("key", "b>"), "SHOW-1 Fix &lt;<b>b&gt;</b> &amp; &#34;more&#34;")
	equal(t, "not highlighted", name("key", ""), "SHOW-2 Second")
	equal(t, "project", name("project", "exh"), "<b>Exh</b>ibition (SHOW)")

	same(t, "people", mei.suggested("assignee", "a"), "Ada Bello", "Mei Tanaka")
	same(t, "own address", mei.suggested("reporter", "mei@example"), "Mei Tanaka")
	same(t, "another's address", mei.suggested("reporter", "ada@example"))
	same(t, "an address for an administrator", ada.suggested("watcher", "mei@example"), "Mei Tanaka")
	other := s.addUser("mei2@example.com", "mei tanaka", false)
	same(t, "a name that is hidden elsewhere", mei.suggested("assignee", "mei"), "Mei Tanaka")
	ids := []string{s.mei, other}
	slices.Sort(ids)
	same(t, "a shared name", ada.suggested("assignee", "mei"), ids...)

	mei.want(200, "GET", suggestPath("labels", strings.Repeat("é", 255)), "")
	for _, query := range []string{
		"", "?fieldName=nothing", "?fieldName=status&maxResults=x", "?fieldName=status&maxResults=-1",
		"?fieldName=status&predicateName=by", "?fieldName=status&fieldValue=%00", "?fieldName=status&fieldValue=%FF", "?fieldName=status&fieldValue=%zz",
		"?fieldName=labels&fieldValue=" + strings.Repeat("a", 256),
	} {
		mei.want(400, "GET", referencePath+"/suggestions"+query, "")
	}
	count := func(query string) int {
		t.Helper()
		return len(mei.want(200, "GET", suggestPath("labels", "l")+query, "").at("results").([]any))
	}
	labels = nil
	for i := range 60 {
		labels = append(labels, fmt.Sprintf(`"l%d"`, i))
	}
	mei.want(204, "PUT", issuePath+"/SHOW-1", `{"fields":{"labels":[`+strings.Join(labels, ",")+`]}}`)
	equal(t, "usual limit", count(""), 15)
	equal(t, "own limit", count("&maxResults=2"), 2)
	equal(t, "highest limit", count("&maxResults=1000"), 50)
}

// Something hidden must give the same answer as something that isn't there.
func TestJQLSuggestionsPrivacy(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+s.ada+`"}]}`)
	choice := addField(ada, "select")
	options := fieldPath + "/" + choice + "/context/" + strings.TrimPrefix(choice, "customfield_") + "/option"
	created := ada.want(200, "POST", options, `{"options":[{"value":"Secret choice"},{"value":"Open choice"}]}`)
	ada.planner().create("Secret sprint")
	ada.want(201, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"Secret plan","labels":["secret-label"],
		"assignee":{"accountId":"`+s.mei+`"},"`+choice+`":{"value":"Secret choice"}}}`)
	ada.want(200, "PUT", options, `{"options":[{"id":"`+created.at("options", 0, "id").(string)+`","disabled":true}]}`)

	hidden := map[string]string{
		"project": "DEMO", "key": "Secret plan", "issue": "DEMO-1", "labels": "secret", "sprint": "Secret", "level": "Secret",
		"assignee": "Mei Tanaka", "reporter": "Ada Bello", "watcher": "Ada", "cf[10001]": "Secret",
	}
	answer := func(c *client, field, typed string) string {
		t.Helper()
		return fmt.Sprint(c.want(200, "GET", suggestPath(field, typed), "").body)
	}
	unseen := func(c *client, fields ...string) {
		t.Helper()
		for _, field := range fields {
			equal(t, field, answer(c, field, hidden[field]), answer(c, field, "missing"))
			if all := answer(c, field, ""); strings.Contains(strings.ToLower(all), strings.ToLower(hidden[field])) {
				t.Errorf("%s without text shows %s", field, all)
			}
		}
	}
	for field := range hidden {
		if answer(ada, field, hidden[field]) == answer(ada, field, "missing") {
			t.Errorf("an administrator finds nothing for %s", field)
		}
		unseen(noam, field)
	}
	same(t, "yourself", noam.suggested("assignee", ""), "Noam Levy")
	same(t, "an open choice", noam.suggested("cf[10001]", ""), "Open choice")

	// Members see the issue until it gets a level.
	same(t, "label", mei.suggested("labels", ""), "secret-label")
	same(t, "disabled choice", mei.suggested("cf[10001]", "sec"), "Secret choice")
	unseen(mei, "level")
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"security":{"id":"`+level+`"}}}`)
	unseen(mei, "key", "issue", "labels", "level", "cf[10001]")
	same(t, "sprint", mei.suggested("sprint", ""), "Secret sprint")

	// Someone who left is known only through an issue.
	ada.want(204, "PUT", demoMembers+"/"+noamID, "")
	mei.want(201, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"Open","assignee":{"accountId":"`+noamID+`"}}}`)
	ada.want(204, "DELETE", demoMembers+"/"+noamID, "")
	same(t, "assigned to someone who left", mei.suggested("assignee", "noam"), "Noam Levy")
	ada.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"security":{"id":"`+level+`"}}}`)
	same(t, "on a hidden issue", mei.suggested("assignee", "noam"))

	ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	for _, field := range []string{"project", "key", "labels", "sprint", "level", "cf[10001]"} {
		unseen(ada, field)
	}
}

// A name that is also the ID of something else would find the wrong thing.
func TestJQLSuggestionsNumbers(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	choice := addField(ada, "select")
	options := fieldPath + "/" + choice + "/context/" + strings.TrimPrefix(choice, "customfield_") + "/option"
	first := ada.want(200, "POST", options, `{"options":[{"value":"Red"}]}`).at("options", 0, "id").(string)
	second := ada.want(200, "POST", options, `{"options":[{"value":"`+first+`"},{"value":"7"},{"value":"EMPTY"}]}`).at("options", 0, "id").(string)
	same(t, "choices", ada.suggested("cf[10001]", ""), "Red", second, "7", "EMPTY")
	planner := ada.planner()
	other := planner.create(planner.create("Week 1"))
	planner.create("week 1")
	same(t, "sprints, the newest first", ada.suggested("sprint", ""), "week 1", other)
}
