package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/jira"
	"github.com/occupysaas/gidora/internal/jira/jiratest"
)

type jiraTransport struct {
	http.Handler
}

func (h jiraTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result(), nil
}

func TestJiraImport(t *testing.T) {
	s, ada, mei, noam, noamID := newIssueSite(t)
	ctx := t.Context()
	exec := func(q string) {
		t.Helper()
		if _, err := s.db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE statuses SET category='done' WHERE name='To Do';
 INSERT INTO permission_grants(scheme_id,permission,holder,group_id)
 SELECT 1,'BROWSE_PROJECTS','group',id FROM groups WHERE built_in='everyone'`)
	c, err := jira.New("https://example.org", "ada@example.com", "private")
	if err != nil {
		t.Fatal(err)
	}
	// Keep this test sequential. Only the Jira client uses the default transport directly.
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	fake := &jiratest.Site{Extended: true}
	c.FileTransport = jiraTransport{fake}
	stop, cancel := context.WithCancel(ctx)
	defer cancel()
	http.DefaultTransport = jiraTransport{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("nextPageToken") == "last" {
			cancel()
		}
		fake.ServeHTTP(w, r)
	})}
	run := func(ctx context.Context, out io.Writer) error {
		return c.Import(ctx, []string{"SHOP"}, "", "", s.db, out)
	}
	if run(stop, io.Discard) == nil || stop.Err() == nil {
		t.Fatal("did not reach second page")
	}
	http.DefaultTransport = old
	const project = "/rest/api/3/project/SHOP"
	const first = issuePath + "/SHOP-1"
	const last = issuePath + "/SHOP-3"
	ada.want(200, "GET", first, "")
	mei.want(404, "GET", project, "")
	noam.want(404, "GET", project, "")
	exec("DELETE FROM permission_grants WHERE holder='group'")
	http.DefaultTransport = jiraTransport{fake}
	var out strings.Builder
	if err := run(ctx, &out); err != nil {
		t.Fatal(err)
	}
	http.DefaultTransport = old
	mei.want(404, "GET", project, "")
	mei.want(404, "GET", last, "")
	equal(t, "description", noam.want(200, "GET", project, "").at("description"), "A made-up shop")
	noam.want(404, "GET", first, "")
	noam.want(404, "GET", first+"/comment", "")
	noam.want(404, "GET", first+"/changelog", "")
	got := ada.want(200, "GET", first, "")
	for _, v := range []struct {
		want any
		path []any
	}{
		{12345.6789012345, []any{"customfield_10001"}}, {"Blue", []any{"customfield_10002", "value"}},
		{"Plain", []any{"customfield_10003", 1, "value"}}, {"Current", []any{"sprint", "name"}},
		{"2026-12-25T12:00:00.000+0000", []any{"customfield_10004"}},
		{"Past", []any{"closedSprints", 0, "name"}},
		{"Fix the cart", []any{"summary"}}, {"Epic", []any{"issuetype", "name"}}, {"Medium", []any{"priority", "name"}},
		{"To Do (SHOP)", []any{"status", "name"}}, {"new", []any{"status", "statusCategory", "key"}},
		{"Restricted in Jira", []any{"security", "name"}}, {noamID, []any{"assignee", "accountId"}}, {s.ada, []any{"reporter", "accountId"}},
		{"2027-01-31", []any{"duedate"}}, {"2026-12-25T12:00:00.000+0000", []any{"created"}},
		{"2026-12-25T12:00:00.000+0000", []any{"updated"}},
		{"Review", []any{"description", "content", 0, "content", 0, "text"}},
		{s.ada, []any{"description", "content", 0, "content", 1, "attrs", "id"}},
		{"unknown", []any{"description", "content", 0, "content", 2, "type"}},
	} {
		equal(t, fmt.Sprint(v.path), got.at(append([]any{"fields"}, v.path...)...), v.want)
	}
	equal(t, "labels", fmt.Sprint(got.at("fields", "labels")), "[two-words]")
	equal(t, "components", got.texts(got.at("fields", "components"), "name"), "Cart")
	equal(t, "components of the project", len(ada.want(200, "GET", project+"/components", "").at().([]any)), 1)
	// By release date, and those without one in the order in which they came.
	equal(t, "affected versions", got.texts(got.at("fields", "versions"), "name"), "One, Two")
	equal(t, "fix versions", got.texts(got.at("fields", "fixVersions"), "name"), "Two, Never")
	shipped := ada.want(200, "GET", project+"/versions", "")
	equal(t, "versions of the project", shipped.texts(shipped.at(), "name"), "One, Two, Never")
	for field, want := range map[string]any{"description": "The first", "releaseDate": "2026-12-01", "released": true, "archived": false} {
		equal(t, "version "+field, shipped.at(0, field), want)
	}
	equal(t, "a wrong date", shipped.at(2, "releaseDate"), nil)
	equal(t, "archived", shipped.at(2, "archived"), true)
	if strings.Contains(fmt.Sprint(got.body), "javascript:") {
		t.Fatal("kept unsafe link")
	}
	query := searchBody(`"Shade" = "Blue"`)
	equal(t, "field search", ada.want(200, "POST", countPath, query).at("count"), float64(1))
	for _, viewer := range []*client{mei, noam} {
		equal(t, "hidden value", viewer.want(200, "POST", countPath, query).at("count"), float64(0))
	}
	board := fmt.Sprint(ada.want(200, "GET", boardPath+"?projectKeyOrId=SHOP", "").at("values", 0, "id"))
	path := boardPath + "/" + board + "/sprint"
	mei.want(404, "GET", path, "")
	list := noam.want(200, "GET", path, "")
	equal(t, "sprints", list.at("total"), float64(3))
	equal(t, "end fallback", list.at("values", 0, "completeDate"), "2026-12-25T12:00:00.000Z")
	equal(t, "demoted", list.at("values", 2, "name"), "Earlier")
	cards := "/rest/software/1.0/board/" + board + "/issue"
	equal(t, "active", ada.want(200, "GET", cards, "").at("issues", 0, "key"), "SHOP-1")
	equal(t, "hidden card", len(noam.want(200, "GET", cards, "").at("issues").([]any)), 0)
	comments := ada.want(200, "GET", first+"/comment", "")
	equal(t, "comments", comments.at("total"), float64(1))
	equal(t, "body", comments.at("comments", 0, "body", "content", 0, "content", 0, "text"), "Ready")
	equal(t, "edited", comments.at("comments", 0, "updated"), "2026-12-26T12:00:00.000+0000")
	equal(t, "inactive", comments.at("comments", 0, "author", "active"), false)
	history := ada.want(200, "GET", first+"/changelog", "")
	equal(t, "history", history.at("total"), float64(101))
	equal(t, "author", history.at("values", 0, "author", "accountId"), noamID)
	got = noam.want(200, "GET", last, "")
	if !strings.Contains(fmt.Sprint(got.at("fields", "customfield_10006")), "original") {
		t.Fatal("missing custom document repair")
	}
	equal(t, "person", got.at("fields", "customfield_10007", "accountId"), s.ada)
	equal(t, "people", got.at("fields", "customfield_10008", 0, "accountId"), noamID)
	equal(t, "day", got.at("fields", "customfield_10009"), "2026-12-25")
	equal(t, "late status", got.at("fields", "status", "name"), "Shipped")
	moves := noam.want(200, "GET", last+"/transitions", "")
	equal(t, "global move", moves.at("transitions", 0, "isGlobal"), true)
	equal(t, "fallback", got.at("fields", "reporter", "accountId"), s.ada)
	equal(t, "resolution", got.at("fields", "resolution", "name"), "Fixed")
	all := ada.want(200, "GET", restPath+"/resolution/search", "")
	equal(t, "added once", all.texts(all.at("values"), "name"), "Done, Fixed")
	equal(t, "resolution of an open issue", ada.want(200, "GET", first, "").at("fields", "resolution"), nil)
	if !strings.Contains(fmt.Sprint(got.at("fields", "description")), "original") {
		t.Fatal("missing repair note")
	}
	history = noam.want(200, "GET", last+"/changelog", "")
	equal(t, "choice change", history.at("values", 0, "items", 4, "to"), got.at("fields", "customfield_10002", "id"))
	equal(t, "history only", history.at("values", 0, "items", 5, "field"), "Earlier")
	equal(t, "moment", history.at("values", 0, "items", 6, "from"), "2026-12-25T12:30:00.000+0000")
	equal(t, "moment in words", history.at("values", 0, "items", 6, "fromString"), "2026-12-25 12:30:00 UTC")
	equal(t, "moment without an offset", history.at("values", 0, "items", 6, "toString"), "26/Dec/26 1:30 PM")
	equal(t, "entries", history.at("total"), float64(1))
	equal(t, "mapped", history.at("values", 0, "items", 0, "to"), got.at("fields", "status", "id"))
	if strings.Contains(fmt.Sprint(history.body), "hidden") {
		t.Fatal("description in history")
	}
	for _, want := range []string{"Restricted comments", "Documents converted to plain text", "History entries without supported fields", "Issues imported 2", "Accounts created 1", "Other active sprints moved to future"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("report missing %s", want)
		}
	}
	var ok bool
	err = s.db.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM notifications) AND (SELECT count(*) FROM issue_watchers)=2
 AND EXISTS(SELECT FROM users WHERE email='mei@jira.invalid' AND NOT active AND NOT administrator AND password_hash='')
 AND NOT EXISTS(SELECT FROM jira_originals WHERE data->'fields' ? 'comment' OR data::text LIKE '%private text%')`).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("unexpected side effects or private content: %v", err)
	}
	ada.want(204, "PUT", "/rest/gidora/1/project/SHOP/member/"+noamID+"?role=Administrator", "")
	noam.want(200, "GET", first, "")
	added := ada.want(201, "POST", issuePath, strings.ReplaceAll(newIssueBody("New"), "DEMO", "SHOP"))
	equal(t, "number", added.at("key"), "SHOP-4")
}

func TestRenameDuringJiraImport(t *testing.T) {
	s, ada, mei, _, _ := newIssueSite(t)
	c, err := jira.New("https://example.org", "ada@example.com", "private")
	if err != nil {
		t.Fatal(err)
	}
	// Not parallel, like the test above. Ada's requests keep the real transport.
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	ada.http.Transport = old
	fake := &jiratest.Site{}
	c.FileTransport = jiraTransport{fake}
	const flow = "/rest/gidora/1/project/SHOP/workflow"
	renamed := false
	http.DefaultTransport = jiraTransport{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("nextPageToken") == "last" && !renamed {
			renamed = true
			id := ada.want(200, "GET", flow, "").at("workflowId").(string)
			read := ada.want(200, "POST", flows, `{"workflowIds":["`+id+`"]}`)
			ada.want(200, "PUT", "/rest/gidora/1/workflow/"+id+"/name", fmt.Sprintf(`{"name":"Mine","version":%v}`, read.at("workflows", 0, "version", "versionNumber")))
		}
		fake.ServeHTTP(w, r)
	})}
	if err := c.Import(t.Context(), []string{"SHOP"}, "", "", s.db, io.Discard); err != nil {
		t.Fatalf("import with a rename: %v", err)
	}
	http.DefaultTransport = old
	if !renamed {
		t.Fatal("did not reach the second page")
	}
	equal(t, "name", ada.want(200, "GET", flow, "").at("workflowName"), "Mine")
	ada.want(200, "GET", issuePath+"/SHOP-3", "")
	mei.want(404, "GET", "/rest/api/3/project/SHOP", "")
}
