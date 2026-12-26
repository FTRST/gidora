package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

const issuePath = "/rest/api/3/issue"

// newIssueSite adds the project DEMO, led by Ada, with Mei as a member, and
// Noam, who isn't one.
func newIssueSite(t *testing.T) (s *site, ada, mei, noam *client, noamID string) {
	t.Helper()
	s = newSite(t)
	noamID = s.addUser("noam@example.com", "Noam Levy", false)
	ada, mei, noam = s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.signIn("noam@example.com")
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"DEMO","name":"Demo"}`)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+s.mei, "")
	return s, ada, mei, noam, noamID
}

func newIssueBody(summary string) string {
	return fmt.Sprintf(`{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":%q}}`, summary)
}

func TestIssues(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	// The table stands for content that the web app doesn't know.
	const text = `{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":"Hello","marks":[{"type":"link","attrs":{"href":"https://example.com"}}]}]},{"type":"table","attrs":{"layout":"wide"},"content":[]}]}`
	created := mei.want(201, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"id":"2"},"summary":" It breaks ",
		"description":`+text+`,"priority":{"name":"high"},"assignee":{"id":"`+s.ada+`"},"labels":["ui","ui","shop"],"duedate":"2027-01-31"}}`)
	equal(t, "key", created.at("key"), "DEMO-1")
	id := created.at("id").(string)

	for _, name := range []string{"DEMO-1", "demo-1", id} {
		got := mei.want(200, "GET", issuePath+"/"+name, "")
		equal(t, "id", got.at("id"), id)
		equal(t, "key", got.at("key"), "DEMO-1")
	}
	got := mei.want(200, "GET", issuePath+"/DEMO-1", "")
	equal(t, "summary", got.at("fields", "summary"), "It breaks")
	equal(t, "type", got.at("fields", "issuetype", "name"), "Bug")
	equal(t, "status", got.at("fields", "status", "name"), "To Do")
	equal(t, "status category", got.at("fields", "status", "statusCategory", "key"), "new")
	equal(t, "priority", got.at("fields", "priority", "name"), "High")
	equal(t, "project", got.at("fields", "project", "key"), "DEMO")
	equal(t, "assignee", got.at("fields", "assignee", "accountId"), s.ada)
	equal(t, "reporter", got.at("fields", "reporter", "accountId"), s.mei)
	equal(t, "labels", fmt.Sprint(got.at("fields", "labels")), "[ui shop]")
	equal(t, "due date", got.at("fields", "duedate"), "2027-01-31")
	equal(t, "link", got.at("fields", "description", "content", 0, "content", 0, "marks", 0, "attrs", "href"), "https://example.com")
	equal(t, "unknown content", got.at("fields", "description", "content", 1, "attrs", "layout"), "wide")
	// The published examples use exactly this format.
	if _, err := time.Parse("2006-01-02T15:04:05.000-0700", got.at("fields", "created").(string)); err != nil {
		t.Error(err)
	}

	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Fixed text","description":null,"assignee":null,"duedate":null},"update":{"labels":[{"remove":"ui"},{"add":"new"}]}}`)
	got = mei.want(200, "GET", issuePath+"/DEMO-1", "")
	equal(t, "summary", got.at("fields", "summary"), "Fixed text")
	equal(t, "labels", fmt.Sprint(got.at("fields", "labels")), "[shop new]")
	equal(t, "priority that wasn't sent", got.at("fields", "priority", "name"), "High")
	for _, field := range []string{"description", "assignee", "duedate", "resolution"} {
		value, present := got.at("fields").(map[string]any)[field]
		if !present || value != nil {
			t.Errorf("%s = %v (present: %v), want null", field, value, present)
		}
	}
	changed := mei.want(200, "PUT", issuePath+"/DEMO-1?returnIssue=true", `{"fields":{"issuetype":{"name":"Story"}}}`)
	equal(t, "returned type", changed.at("fields", "issuetype", "name"), "Story")

	mei.want(204, "PUT", issuePath+"/DEMO-1/assignee", `{"accountId":"`+s.mei+`"}`)
	equal(t, "assignee", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "assignee", "accountId"), s.mei)
	mei.want(204, "PUT", issuePath+"/DEMO-1/assignee", `{"accountId":null}`)
	equal(t, "assignee", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "assignee"), nil)
	mei.want(400, "PUT", issuePath+"/DEMO-1/assignee", `{}`)
	mei.want(400, "PUT", issuePath+"/DEMO-1/assignee", `{"accountId":"nobody"}`)

	mei.want(403, "DELETE", issuePath+"/DEMO-1", "")
	ada.want(204, "DELETE", issuePath+"/DEMO-1", "")
	ada.want(404, "GET", issuePath+"/DEMO-1", "")
	equal(t, "key after a deleted issue", mei.want(201, "POST", issuePath, newIssueBody("Next")).at("key"), "DEMO-2")

	// An issue keeps its number when the project gets another key.
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"key":"SHOW"}`)
	mei.want(200, "GET", issuePath+"/SHOW-2", "")
}

func TestProjectLeadDeletesIssues(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"leadAccountId":"`+s.mei+`"}`)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	mei.want(204, "DELETE", issuePath+"/DEMO-1", "")
}

func TestIssueFieldFilter(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	fields := func(query string) map[string]any {
		return ada.want(200, "GET", issuePath+"/DEMO-1?"+query, "").at("fields").(map[string]any)
	}
	if got := fields("fields=summary,status&fields=nonsense"); len(got) != 2 || got["summary"] != "One" || got["status"] == nil {
		t.Errorf("fields = %v, want only summary and status", got)
	}
	for _, query := range []string{"fields=-labels", "fields=*all,-labels", "fields=*navigable&fields=-labels"} {
		got := fields(query)
		_, labels := got["labels"]
		if labels || got["summary"] == nil {
			t.Errorf("%s gives %v, want everything but labels", query, got)
		}
	}
}

func TestIssueErrors(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, noamID := newIssueSite(t)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SECRET","name":"Secret"}`)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	doc := func(content string) string {
		return `{"description":{"type":"doc","version":1,"content":[` + content + `]}}`
	}
	link := func(href string) string {
		return doc(`{"type":"paragraph","content":[{"type":"text","text":"x","marks":[{"type":"link","attrs":{"href":"` + href + `"}}]}]}`)
	}
	deep := strings.Repeat(`{"type":"blockquote","content":[`, 60) + strings.Repeat(`]}`, 60)
	for _, tt := range []struct{ name, fields, field string }{
		{"empty summary", `{"summary":" "}`, "summary"},
		{"summary with lines", `{"summary":"a\nb"}`, "summary"},
		{"long summary", `{"summary":"` + strings.Repeat("x", 256) + `"}`, "summary"},
		{"unknown type", `{"issuetype":{"name":"Epic"}}`, "issuetype"},
		{"unknown priority", `{"priority":{"id":"9"}}`, "priority"},
		{"assignee outside the project", `{"assignee":{"accountId":"` + noamID + `"}}`, "assignee"},
		{"reporter by a member", `{"reporter":{"accountId":"` + s.ada + `"}}`, "reporter"},
		{"label with a space", `{"labels":["a b"]}`, "labels"},
		{"bad date", `{"duedate":"31/01/2027"}`, "duedate"},
		{"plain text description", `{"description":"text"}`, "description"},
		{"other document version", `{"description":{"type":"doc","version":2,"content":[]}}`, "description"},
		{"empty text", doc(`{"type":"text","text":""}`), "description"},
		{"script link", link("javascript:alert(1)"), "description"},
		{"script link in capitals", link("JavaScript:alert(1)"), "description"},
		{"deep text", doc(deep), "description"},
		{"long text", doc(`{"type":"text","text":"` + strings.Repeat("x", 32768) + `"}`), "description"},
		{"status", `{"status":{"name":"Done"}}`, "status"},
		{"custom field", `{"customfield_10010":1}`, "customfield_10010"},
	} {
		if mei.want(400, "PUT", issuePath+"/DEMO-1", `{"fields":`+tt.fields+`}`).at("errors", tt.field) == nil {
			t.Errorf("%s: no error for %s", tt.name, tt.field)
		}
	}
	equal(t, "summary after refused edits", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "summary"), "One")

	errs := mei.want(400, "POST", issuePath, `{"fields":{}}`).at("errors").(map[string]any)
	for _, field := range []string{"project", "issuetype", "summary"} {
		if errs[field] == nil {
			t.Errorf("no error for a missing %s", field)
		}
	}
	create := func(project string) any {
		return mei.want(400, "POST", issuePath, `{"fields":{"project":{"key":"`+project+`"},"issuetype":{"id":"1"},"summary":"x"}}`).at("errors", "project")
	}
	equal(t, "message for a hidden project", create("SECRET"), create("NOTHERE"))

	mei.want(400, "PUT", issuePath+"/DEMO-1", `{"fields":{"labels":[]},"update":{"labels":[{"add":"x"}]}}`)
	mei.want(400, "PUT", issuePath+"/DEMO-1", `{"update":{"summary":[{"add":"x"}]}}`)
	mei.want(400, "PUT", issuePath+"/DEMO-1", `{"fields":`+doc(`{"type":"text","text":"a\u0000b"}`)+`}`)
	mei.want(400, "PUT", issuePath+"/DEMO-1", ``)
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"reporter":{"accountId":"`+s.ada+`"}}}`)
}

func TestIssuesArePrivate(t *testing.T) {
	t.Parallel()
	s, ada, _, noam, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Hidden"))
	missing := noam.want(404, "GET", issuePath+"/DEMO-99", "").at("errorMessages", 0)
	for _, r := range [][3]string{
		{"GET", issuePath + "/DEMO-1", ""},
		{"PUT", issuePath + "/DEMO-1", `{"fields":{"summary":"x"}}`},
		{"PUT", issuePath + "/DEMO-1/assignee", `{"accountId":null}`},
		{"GET", issuePath + "/DEMO-1/editmeta", ""},
		{"DELETE", issuePath + "/DEMO-1", ""},
	} {
		equal(t, r[0]+" "+r[1], noam.want(404, r[0], r[1], r[2]).at("errorMessages", 0), missing)
		s.anonymous().want(401, r[0], r[1], r[2])
	}
	noam.want(404, "GET", issuePath+"/createmeta/DEMO/issuetypes", "")
	noam.want(404, "GET", issuePath+"/createmeta/DEMO/issuetypes/1", "")

	// Issues of a project in the trash are gone too.
	ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	ada.want(404, "GET", issuePath+"/DEMO-1", "")
}

func TestIssueMetadata(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	const meta = issuePath + "/createmeta/DEMO/issuetypes"
	types := mei.want(200, "GET", meta+"?maxResults=2", "")
	equal(t, "types on the page", len(types.at("issueTypes").([]any)), 2)
	equal(t, "total", types.at("total"), 3.0)
	equal(t, "types past the end", len(mei.want(200, "GET", meta+"?startAt=9", "").at("issueTypes").([]any)), 0)
	equal(t, "first field", mei.want(200, "GET", meta+"/1", "").at("fields", 0, "fieldId"), "summary")
	mei.want(404, "GET", meta+"/9", "")
	mei.want(400, "GET", meta+"?startAt=x", "")

	fields := mei.want(200, "GET", issuePath+"/DEMO-1/editmeta", "")
	equal(t, "summary is required", fields.at("fields", "summary", "required"), true)
	equal(t, "first type", fields.at("fields", "issuetype", "allowedValues", 0, "name"), "Task")
	equal(t, "reporter for a member", fields.at("fields", "reporter"), nil)
	if ada.want(200, "GET", issuePath+"/DEMO-1/editmeta", "").at("fields", "reporter") == nil {
		t.Error("an administrator can't choose the reporter")
	}
}

// Eight requests at once, each through the database, so without the locks
// numbers would clash and labels would get lost.
func TestIssuesAtTheSameTime(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	const people = 8
	together := func(send func(n int) (status int, err error), want int) {
		var wg sync.WaitGroup
		for n := range people {
			wg.Go(func() {
				if status, err := send(n); err != nil || status != want {
					t.Errorf("request %d gave %d, %v, want %d", n, status, err, want)
				}
			})
		}
		wg.Wait()
	}
	together(func(int) (int, error) { return ada.send("POST", issuePath, newIssueBody("Together")) }, 201)
	for n := range people {
		ada.want(200, "GET", fmt.Sprintf("%s/DEMO-%d", issuePath, n+1), "")
	}
	together(func(n int) (int, error) {
		return ada.send("PUT", issuePath+"/DEMO-1", fmt.Sprintf(`{"update":{"labels":[{"add":"l%d"}]}}`, n))
	}, 204)
	equal(t, "labels", len(ada.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "labels").([]any)), people)
}
