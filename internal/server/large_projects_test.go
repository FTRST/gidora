package server

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/store"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

// SeesIssue answers for many people at once what VisibleIssue answers for one.
// Compare them for everyone and every issue, after each change of who sees what.
func TestSeesIssueLikeVisibleIssue(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, noamID := newIssueSite(t)
	left := s.addUser("lea@example.com", "Lea Moreau", false)
	ada.want(204, "PUT", demoMembers+"/"+left, "")
	team := ada.want(201, "POST", groupPath, `{"name":"Team"}`).at("groupId").(string)
	ada.want(201, "POST", groupUsers+team, person(s.mei))
	ada.want(201, "POST", groupUsers+team, person(noamID))
	ada.want(201, "POST", restPath+"/project", `{"key":"OTHER","name":"Other"}`)
	members := []string{
		`{"type":"user","value":"` + s.mei + `"}`, `{"type":"group","value":"` + team + `"}`, `{"type":"projectRole","value":"2"}`,
		`{"type":"projectLead"}`, `{"type":"reporter"}`, `{"type":"assignee"}`,
	}
	levels := make([]string, len(members)+1)
	for n := range levels {
		levels[n] = fmt.Sprintf(`{"name":"Level %d","members":[%s]}`, n, strings.Join(members[n:min(n+1, len(members))], ""))
	}
	secureDemo(ada, strings.Join(levels, ","))
	// In each project, each level and none, with each combination of people.
	s.exec(`INSERT INTO issues (project_id, number, type_id, status_id, priority_id, summary, reporter_account_id, assignee_account_id, level_id, rank)
		SELECT p.id, n, 1, 1, 3, 'Issue', r, a, l, n FROM (
			SELECT p.id, r.account_id AS r, a.account_id AS a, l.id AS l, 1000 + row_number() OVER () AS n
			FROM projects p CROSS JOIN users r CROSS JOIN (SELECT account_id FROM users UNION ALL SELECT NULL) a
			CROSS JOIN (SELECT id, scheme_id FROM security_levels UNION ALL SELECT NULL, NULL) l
			WHERE l.id IS NULL OR l.scheme_id = p.security_scheme_id) p`)
	s.exec("INSERT INTO issue_watchers (issue_id, account_id, watching) SELECT i.id, u.account_id, (i.id + length(u.email)) % 4 > 0 FROM issues i CROSS JOIN users u")
	check := func(when string) {
		t.Helper()
		var all, seen, different, watched int
		err := s.db.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE one), count(*) FILTER (WHERE one IS DISTINCT FROM many OR one IS DISTINCT FROM named) FROM (
			SELECT `+access.VisibleIssue("i", "u.account_id")+` AS one, `+access.SeesIssue("i", "u", "")+` AS many,
				`+access.SeesIssue("i", "u", "IN (SELECT account_id FROM users)")+` AS named
			FROM issues i CROSS JOIN users u WHERE u.active) x`).Scan(&all, &seen, &different)
		if err != nil {
			t.Fatal(err)
		}
		if different != 0 || seen == 0 || seen == all {
			t.Errorf("%s: %d of %d differ, %d are visible", when, different, all, seen)
		}
		// The search must find what the list of watchers of each issue says.
		err = s.db.QueryRow(t.Context(), `SELECT count(*) FROM issues i WHERE `+access.VisibleIssue("i", "$1")+` AND $2 = ANY(watcher_ids(i.id, i.project_id))`, s.ada, s.mei).Scan(&watched)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, when, ada.want(200, "POST", countPath, searchBody(`watcher = "`+s.mei+`"`)).at("count"), float64(watched))
	}
	check("at first")
	ada.want(200, "PUT", restPath+"/project/DEMO", `{"leadAccountId":"`+s.mei+`"}`)
	check("another lead")
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Viewer", "")
	check("another role")
	s.deactivate(left)
	check("someone inactive")
	ada.want(204, "DELETE", demoMembers+"/"+s.mei, "")
	check("no longer a member")
	mei.want(200, "POST", countPath, "{}")
	ada.want(204, "DELETE", restPath+"/project/OTHER", "")
	check("a project in the trash")
}

func TestWatcherComparisons(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	ada.want(201, "POST", groupPath, `{"name":"Nobody"}`)
	mei.issues(4)
	// 1: Mei. 2: Mei and Ada. 3: nobody. 4: only Noam, who can't see it.
	s.exec("DELETE FROM issue_watchers")
	s.exec(`INSERT INTO issue_watchers (issue_id, account_id, watching) SELECT i.id, u.account_id, true FROM issues i JOIN users u
		ON (i.number, u.email) IN ((1, 'mei@example.com'), (2, 'mei@example.com'), (2, 'ada@example.com'), (4, 'noam@example.com'))`)
	check := func(c *client, q, want string) {
		t.Helper()
		got := c.want(200, "GET", searchPath+"?fields=summary&jql="+url.QueryEscape(q+" ORDER BY key"), "")
		equal(t, q, got.texts(got.at("issues"), "key"), want)
	}
	for q, want := range map[string]string{
		`watcher = "Ada Bello"`:                               "DEMO-2",
		`watcher = "Mei Tanaka"`:                              "DEMO-1, DEMO-2",
		`watcher != "Ada Bello"`:                              "DEMO-1",
		`NOT watcher = "Ada Bello"`:                           "DEMO-1",
		`NOT watcher != "Ada Bello"`:                          "DEMO-2",
		`watcher IN ("Ada Bello", "Mei Tanaka")`:              "DEMO-1, DEMO-2",
		`watcher NOT IN ("Mei Tanaka")`:                       "",
		`watcher IS EMPTY`:                                    "DEMO-3, DEMO-4",
		`watcher IS NOT EMPTY`:                                "DEMO-1, DEMO-2",
		`NOT watcher IS EMPTY`:                                "DEMO-1, DEMO-2",
		`NOT (watcher IS NOT EMPTY OR key = DEMO-3)`:          "DEMO-4",
		`NOT (watcher = "Ada Bello" OR watcher IS EMPTY)`:     "DEMO-1",
		`NOT (watcher != "Ada Bello" AND watcher IS EMPTY)`:   "DEMO-1, DEMO-2",
		`watcher = currentUser() OR summary ~ "Card 3"`:       "DEMO-2, DEMO-3",
		`watcher = "Mei Tanaka" AND NOT watcher="Ada Bello"`:  "DEMO-1",
		`watcher IN membersOf(Nobody)`:                        "",
		`watcher NOT IN membersOf(Nobody)`:                    "DEMO-1, DEMO-2",
		`watcher IN membersOf("gidora-administrators")`:       "DEMO-2",
		`watcher NOT IN membersOf("gidora-administrators")`:   "DEMO-1",
		`NOT watcher NOT IN membersOf(gidora-administrators)`: "DEMO-2",
	} {
		check(ada, q, want)
	}
	check(mei, "watcher = currentUser()", "DEMO-1, DEMO-2")
	check(noam, "watcher = currentUser()", "")
	check(noam, "watcher IS EMPTY", "")
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Viewer", "")
	check(noam, "watcher = currentUser()", "DEMO-4")
	check(ada, "watcher IS EMPTY", "DEMO-3")
}

func TestWordComparisons(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	long := strings.Repeat("x", 130)
	text := func(summary, description string) {
		ada.want(201, "POST", issuePath, fmt.Sprintf(`{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":%q,
			"description":{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":%q}]}]}}}`, summary, description))
	}
	text("Paper invoice", "The printer is out of paper")
	text("Printer", "An invoice for "+long+"a")
	ada.want(201, "POST", issuePath, newIssueBody("Printer without a text"))
	for q, want := range map[string]string{
		"text ~ invoice":                                 "DEMO-1, DEMO-2",
		"text ~ INVOICE":                                 "DEMO-1, DEMO-2",
		"text ~ invoic":                                  "",
		`text ~ "paper printer"`:                         "DEMO-1",
		"summary ~ invoice":                              "DEMO-1",
		"summary !~ invoice":                             "DEMO-2, DEMO-3",
		"NOT summary ~ invoice":                          "DEMO-2, DEMO-3",
		"description ~ invoice":                          "DEMO-2",
		"description !~ invoice":                         "DEMO-1", // none without a description
		"NOT description ~ invoice":                      "DEMO-1",
		`text ~ "."`:                                     "",
		`summary ~ "?!"`:                                 "",
		"text ~ " + long + "a":                           "DEMO-2",
		"text ~ " + long + "b":                           "",
		"text ~ " + long:                                 "",
		"text ~ " + long[:40]:                            "",
		"description ~ " + long + "a":                    "DEMO-2",
		`text ~ "` + strings.Repeat("invoice ", 9) + `"`: "DEMO-1, DEMO-2",
	} {
		got := ada.want(200, "GET", searchPath+"?fields=summary&jql="+url.QueryEscape(q+" ORDER BY key"), "")
		equal(t, q, got.texts(got.at("issues"), "key"), want)
	}
}

// The index of words has all fields together. Each search is about one of them.
func TestWordsInOneField(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	long := strings.Repeat("x", 130)
	for _, kind := range []string{"textfield", "textfield", "textarea", "textarea"} {
		addField(ada, kind)
	}
	set := func(n int, short, text string) {
		ada.want(201, "POST", issuePath, newIssueBody("Fields"))
		ada.want(204, "PUT", fmt.Sprintf("%s/DEMO-%d", issuePath, n), fmt.Sprintf(`{"fields":{%s,%s}}`, short, text))
	}
	doc := func(id, text string) string {
		return fmt.Sprintf(`%q:{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":%q}]}]}`, id, text)
	}
	set(1, `"customfield_10001":"Paper","customfield_10002":"Invoice"`, doc("customfield_10003", "Paper")+","+doc("customfield_10004", "Invoice"))
	set(2, `"customfield_10001":"Invoice `+long+`a"`, doc("customfield_10003", "Invoice "+long+"a"))
	ada.want(201, "POST", issuePath, newIssueBody("Nothing"))
	for _, field := range []string{"cf[10001]", "cf[10003]"} {
		for q, want := range map[string]string{
			" ~ paper": "DEMO-1", " ~ invoice": "DEMO-2", " ~ PAPER": "DEMO-1", ` ~ "paper invoice"`: "",
			" !~ paper": "DEMO-2", " !~ invoice": "DEMO-1", ` ~ "."`: "",
			" ~ " + long + "a": "DEMO-2", " ~ " + long + "b": "", " ~ " + long: "",
		} {
			got := ada.want(200, "GET", searchPath+"?fields=summary&jql="+url.QueryEscape(field+q+" ORDER BY key"), "")
			equal(t, field+q, got.texts(got.at("issues"), "key"), want)
			if positive, ok := strings.CutPrefix(q, " !"); ok {
				got = ada.want(200, "GET", searchPath+"?fields=summary&jql="+url.QueryEscape("NOT "+field+" "+positive+" ORDER BY key"), "")
				equal(t, "NOT "+field+positive, got.texts(got.at("issues"), "key"), want)
			}
		}
	}
}

func TestColumnIssues(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	const path = "/rest/gidora/1/project/DEMO/board-issues"
	mei.issues(6)
	s.exec("UPDATE issues SET status_id = 2, in_backlog = false WHERE number IN (2, 4, 5, 6)")
	s.exec("UPDATE issues SET in_backlog = true WHERE number = 1")
	s.exec("UPDATE issues SET in_backlog = false WHERE number = 3")
	s.exec("UPDATE issues SET rank = 1 WHERE number = 5")
	keys := func(c *client, query string) string {
		t.Helper()
		got := c.want(200, "GET", path+query, "")
		equal(t, query, got.at("isLast"), true)
		return got.texts(got.at("issues"), "key")
	}
	s.anonymous().want(401, "GET", path+"?status=2", "")
	hidden := noam.want(404, "GET", path+"?status=2", "")
	absent := noam.want(404, "GET", strings.Replace(path, "DEMO", "NONE", 1)+"?status=2", "")
	equal(t, "the same answer", hidden.at("errorMessages", 0), absent.at("errorMessages", 0))
	for _, bad := range []string{"", "?status=", "?status=x", "?status=0", "?status=-2", "?status=2,3", "?status=2&startAt=1", "?status=2&jql=x", "?status=2&maxResults=0", "?status=2&nextPageToken=x"} {
		mei.want(400, "GET", path+bad, "")
	}
	equal(t, "in the board's order", keys(mei, "?status=2"), "DEMO-5, DEMO-2, DEMO-4, DEMO-6")
	equal(t, "without the backlog", keys(mei, "?status=1"), "DEMO-3")
	equal(t, "two statuses", keys(mei, "?status=1&status=2"), "DEMO-5, DEMO-2, DEMO-3, DEMO-4, DEMO-6")
	equal(t, "an unknown status", keys(mei, "?status=99"), "")
	first := mei.want(200, "GET", path+"?status=2&maxResults=2&fields=summary", "")
	equal(t, "first page", first.texts(first.at("issues"), "key"), "DEMO-5, DEMO-2")
	equal(t, "fields", len(first.at("issues", 0, "fields").(map[string]any)), 1)
	equal(t, "second page", keys(mei, "?status=2&nextPageToken="+first.at("nextPageToken").(string)), "DEMO-4, DEMO-6")

	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+noamID+`"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-4", `{"fields":{"security":{"id":"`+level+`"}}}`)
	equal(t, "a hidden issue", keys(mei, "?status=2"), "DEMO-5, DEMO-2, DEMO-6")
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Viewer", "")
	equal(t, "for its member", keys(noam, "?status=2"), "DEMO-5, DEMO-2, DEMO-4, DEMO-6")

	board := ada.planner()
	sprint := board.create("Week 1")
	equal(t, "no active sprint", keys(ada, "?status=2"), "")
	board.add(sprint, "DEMO-6", "DEMO-3")
	board.start(sprint)
	equal(t, "only the active sprint", keys(ada, "?status=2"), "DEMO-6")
	ada.want(204, "DELETE", restPath+"/project/DEMO", "")
	ada.want(404, "GET", path+"?status=2", "")
}

func TestCompilingQueriesIsOff(t *testing.T) {
	t.Parallel()
	for query, want := range map[string]string{"": "off", "jit=on": "on"} {
		address, err := url.Parse(storetest.URL(t))
		if err != nil {
			t.Fatal(err)
		}
		q := address.Query()
		if name, value, ok := strings.Cut(query, "="); ok {
			q.Set(name, value)
		}
		address.RawQuery = q.Encode()
		db, err := store.Open(t.Context(), address.String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		var got string
		if err := db.QueryRow(t.Context(), "SHOW jit").Scan(&got); err != nil {
			t.Fatal(err)
		}
		equal(t, "jit "+query, got, want)
	}
}
