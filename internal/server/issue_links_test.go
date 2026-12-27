package server

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

const (
	linkPath     = restPath + "/issueLink"
	linkTypePath = restPath + "/issueLinkType"
	linkTypesUse = "/rest/gidora/1/issue-link-types"
)

func linkBody(kind, source, destination string) string {
	return fmt.Sprintf(`{"type":{"name":%q},"inwardIssue":{"key":%q},"outwardIssue":{"key":%q}}`, kind, source, destination)
}

// newLinkSite adds the issues DEMO-1 to DEMO-3, and HIDE-1 in a project that
// only Ada sees.
func newLinkSite(t *testing.T) (s *site, ada, mei, noam *client) {
	t.Helper()
	s, ada, mei, noam, _ = newIssueSite(t)
	for _, summary := range []string{"One", "Two", "Three"} {
		mei.want(201, "POST", issuePath, newIssueBody(summary))
	}
	ada.want(201, "POST", projectPath, `{"key":"HIDE","name":"Private"}`)
	ada.want(201, "POST", issuePath, strings.Replace(newIssueBody("Hidden"), "DEMO", "HIDE", 1))
	return s, ada, mei, noam
}

// linksOn lists the links that the page of an issue shows, such as "blocks DEMO-2".
func linksOn(c *client, key string) string {
	c.site.t.Helper()
	got := c.want(200, "GET", issuePath+"/"+key+"?fields=issuelinks", "")
	var out []string
	for n := range got.at("fields", "issuelinks").([]any) {
		side, other := "outward", "outwardIssue"
		if got.at("fields", "issuelinks", n, other) == nil {
			side, other = "inward", "inwardIssue"
		}
		out = append(out, fmt.Sprint(got.at("fields", "issuelinks", n, "type", side))+" "+fmt.Sprint(got.at("fields", "issuelinks", n, other, "key")))
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

// linkHistory lists what the history of an issue says about links, and checks
// that the total counts nothing else.
func linkHistory(c *client, key string) string {
	c.site.t.Helper()
	log := c.want(200, "GET", issuePath+"/"+key+"/changelog", "")
	var out []string
	for n := range log.at("values").([]any) {
		for _, item := range log.at("values", n, "items").([]any) {
			item := item.(map[string]any)
			if _, sent := item["linked"]; sent {
				c.site.t.Error("the history sends the ID of the other issue")
			}
			if item["field"] != "Link" {
				continue
			}
			if text, ok := item["toString"].(string); ok && text != "" {
				out = append(out, "+"+text)
			} else {
				out = append(out, "-"+fmt.Sprint(item["fromString"]))
			}
		}
	}
	equal(c.site.t, "total of "+key, log.at("total"), float64(len(log.at("values").([]any))))
	return strings.Join(out, ", ")
}

func updatedAt(c *client, key string) any {
	c.site.t.Helper()
	return c.want(200, "GET", issuePath+"/"+key, "").at("fields", "updated")
}

func firstLink(c *client, key string) string {
	c.site.t.Helper()
	return c.want(200, "GET", issuePath+"/"+key, "").at("fields", "issuelinks", 0, "id").(string)
}

func TestIssueLinks(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam := newLinkSite(t)
	equal(t, "none", linksOn(mei, "DEMO-1"), "")
	before := updatedAt(mei, "DEMO-2")
	mei.want(201, "POST", linkPath, linkBody("blocks", "demo-1", "DEMO-2"))
	equal(t, "source", linksOn(mei, "DEMO-1"), "blocks DEMO-2")
	equal(t, "destination", linksOn(mei, "DEMO-2"), "is blocked by DEMO-1")
	equal(t, "history of the source", linkHistory(mei, "DEMO-1"), "+blocks DEMO-2")
	equal(t, "history of the destination", linkHistory(mei, "DEMO-2"), "+is blocked by DEMO-1")
	if updatedAt(mei, "DEMO-2") == before {
		t.Error("the other issue doesn't count as updated")
	}

	one := mei.want(200, "GET", issuePath+"/DEMO-2", "")
	end := []any{"fields", "issuelinks", 0, "inwardIssue"}
	equal(t, "summary", one.at(append(end, "fields", "summary")...), "One")
	equal(t, "status", one.at(append(end, "fields", "status", "statusCategory", "key")...), "new")
	equal(t, "type", one.at(append(end, "fields", "issuetype", "name")...), "Task")
	equal(t, "priority", one.at(append(end, "fields", "priority", "name")...), "Medium")
	id := one.at("fields", "issuelinks", 0, "id").(string)
	equal(t, "self", one.at("fields", "issuelinks", 0, "self"), s.url+linkPath+"/"+id)
	got := mei.want(200, "GET", linkPath+"/"+id, "")
	equal(t, "inward issue", got.at("inwardIssue", "key"), "DEMO-1")
	equal(t, "outward issue", got.at("outwardIssue", "key"), "DEMO-2")
	equal(t, "kind", got.at("type", "name"), "Blocks")

	// Sending it again changes nothing. The other direction is another link.
	before = updatedAt(mei, "DEMO-1")
	mei.want(201, "POST", linkPath, linkBody("Blocks", "DEMO-1", "DEMO-2"))
	equal(t, "twice", linksOn(mei, "DEMO-1"), "blocks DEMO-2")
	equal(t, "updated by nothing", updatedAt(mei, "DEMO-1"), before)
	mei.want(201, "POST", linkPath, linkBody("Blocks", "DEMO-2", "DEMO-1"))
	equal(t, "both directions", linksOn(mei, "DEMO-1"), "blocks DEMO-2, is blocked by DEMO-2")
	// This one reads the same from both ends.
	mei.want(201, "POST", linkPath, linkBody("Relates", "DEMO-1", "DEMO-3"))
	mei.want(201, "POST", linkPath, linkBody("Relates", "DEMO-3", "DEMO-1"))
	equal(t, "reversed", linksOn(mei, "DEMO-3"), "relates to DEMO-1")

	for body, status := range map[string]int{
		linkBody("Blocks", "DEMO-1", "DEMO-1"):                                               400,
		linkBody("Blocks", "DEMO-1", "DEMO-9"):                                               404,
		linkBody("Blocks", "DEMO-9", "DEMO-1"):                                               404,
		linkBody("Nothing", "DEMO-1", "DEMO-3"):                                              404,
		`{"type":{"id":"9"},"inwardIssue":{"key":"DEMO-1"},"outwardIssue":{"key":"DEMO-3"}}`: 404,
		`{"type":{"id":"1"},"inwardIssue":{"key":"DEMO-1"}}`:                                 400,
		`{"inwardIssue":{"key":"DEMO-1"},"outwardIssue":{"key":"DEMO-3"}}`:                   400,
		`{"type":{"id":"1"},"inwardIssue":"DEMO-1","outwardIssue":{"key":"DEMO-3"}}`:         404,
	} {
		mei.want(status, "POST", linkPath, body)
	}
	s.anonymous().want(401, "POST", linkPath, linkBody("Blocks", "DEMO-1", "DEMO-3"))
	for _, method := range []string{"GET", "DELETE"} {
		s.anonymous().want(401, method, linkPath+"/"+id, "")
		noam.want(404, method, linkPath+"/"+id, "")
		mei.want(400, method, linkPath+"/x", "")
		mei.want(404, method, linkPath+"/1", "")
	}
	noam.want(404, "POST", linkPath, linkBody("Blocks", "DEMO-1", "DEMO-3"))

	mei.want(204, "DELETE", linkPath+"/"+id, "")
	mei.want(404, "DELETE", linkPath+"/"+id, "")
	equal(t, "after removing", linksOn(mei, "DEMO-2"), "blocks DEMO-1")
	if got := linkHistory(mei, "DEMO-2"); !strings.HasSuffix(got, ", -is blocked by DEMO-1") {
		t.Errorf("history = %s", got)
	}
	// IDs work as well, and links go with their issue.
	other := mei.want(200, "GET", issuePath+"/DEMO-3", "").at("id").(string)
	mei.want(201, "POST", linkPath, `{"type":{"id":"4"},"inwardIssue":{"id":"`+other+`"},"outwardIssue":{"key":"DEMO-2"}}`)
	equal(t, "by ID", linksOn(mei, "DEMO-3"), "causes DEMO-2, relates to DEMO-1")
	ada.want(204, "DELETE", issuePath+"/DEMO-3", "")
	equal(t, "after deleting the issue", linksOn(mei, "DEMO-1"), "is blocked by DEMO-2")
	equal(t, "links left", s.count("SELECT count(*) FROM issue_links"), 1)
	if got := linkHistory(mei, "DEMO-1"); strings.Contains(got, "DEMO-3") {
		t.Errorf("the history names a deleted issue: %s", got)
	}
}

// The heart of it: who sees only one of the issues can't tell that it has a link.
func TestLinksArePrivate(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newLinkSite(t)
	order := func() string {
		got := mei.want(200, "POST", searchPath, `{"jql":"project = DEMO ORDER BY updated DESC","fields":["summary"]}`)
		return got.texts(got.at("issues"), "key")
	}
	state := func() string {
		log := mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "")
		return fmt.Sprint(updatedAt(mei, "DEMO-1"), linksOn(mei, "DEMO-1"), log.at("total"), linkHistory(mei, "DEMO-1"), order(),
			mei.want(200, "GET", inbox, "").at("values"))
	}
	before := state()
	ada.want(201, "POST", linkPath, linkBody("Blocks", "HIDE-1", "DEMO-1"))
	id := firstLink(ada, "DEMO-1")
	equal(t, "for Ada", linksOn(ada, "DEMO-1"), "is blocked by HIDE-1")
	equal(t, "history for Ada", linkHistory(ada, "DEMO-1"), "+is blocked by HIDE-1")
	equal(t, "for Mei", state(), before)
	equal(t, "asked for", mei.want(404, "GET", linkPath+"/"+id, "").at("errorMessages", 0), mei.want(404, "GET", linkPath+"/1", "").at("errorMessages", 0))
	mei.want(404, "DELETE", linkPath+"/"+id, "")
	equal(t, "linking to it", mei.want(404, "POST", linkPath, linkBody("Blocks", "DEMO-1", "HIDE-1")).at("errorMessages", 0),
		mei.want(404, "POST", linkPath, linkBody("Blocks", "DEMO-1", "HIDE-9")).at("errorMessages", 0))
	add := func(key string) any {
		return mei.want(400, "PUT", issuePath+"/DEMO-1", `{"update":{"issuelinks":[{"add":{"type":{"name":"Blocks"},"outwardIssue":{"key":"`+key+`"}}}]}}`).at("errors", "issuelinks")
	}
	equal(t, "linking in an edit", add("HIDE-1"), add("HIDE-9"))
	equal(t, "still", state(), before)

	// Gaining access shows it, and losing access hides it again.
	ada.want(204, "PUT", "/rest/gidora/1/project/HIDE/member/"+s.mei, "")
	equal(t, "as a member", linksOn(mei, "DEMO-1"), "is blocked by HIDE-1")
	equal(t, "history as a member", linkHistory(mei, "DEMO-1"), "+is blocked by HIDE-1")
	mei.want(200, "GET", linkPath+"/"+id, "")
	ada.want(204, "DELETE", "/rest/gidora/1/project/HIDE/member/"+s.mei, "")
	equal(t, "after leaving", state(), before)
	ada.want(204, "DELETE", linkPath+"/"+id, "")
	equal(t, "after removing", state(), before)
}

func TestLinksFollowLevelsAndTrash(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newLinkSite(t)
	mei.want(201, "POST", linkPath, linkBody("Causes", "DEMO-1", "DEMO-2"))
	id := firstLink(mei, "DEMO-1")
	// Mei reports all issues, so they need another reporter to be hidden.
	ada.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"reporter":{"accountId":"`+s.ada+`"}}}`)
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+s.ada+`"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"security":{"id":"`+level+`"}}}`)
	equal(t, "at a level", linksOn(mei, "DEMO-1"), "")
	equal(t, "its history", linkHistory(mei, "DEMO-1"), "")
	mei.want(404, "GET", linkPath+"/"+id, "")
	equal(t, "for Ada", linksOn(ada, "DEMO-1"), "causes DEMO-2")
	// In one project, but Mei would wonder what changed.
	before := updatedAt(mei, "DEMO-1")
	ada.want(201, "POST", linkPath, linkBody("Blocks", "DEMO-1", "DEMO-2"))
	equal(t, "updated", updatedAt(mei, "DEMO-1"), before)
	ada.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"security":null}}`)
	equal(t, "without the level", linksOn(mei, "DEMO-1"), "blocks DEMO-2, causes DEMO-2")

	ada.want(201, "POST", linkPath, linkBody("Relates", "DEMO-1", "HIDE-1"))
	ada.want(204, "DELETE", projectPath+"/HIDE", "")
	equal(t, "in the trash", linksOn(ada, "DEMO-1"), "blocks DEMO-2, causes DEMO-2")
	equal(t, "history", strings.Contains(linkHistory(ada, "DEMO-1"), "HIDE"), false)
	ada.want(200, "POST", restorePath(s.trashed("HIDE")), `{}`)
	equal(t, "restored", linksOn(ada, "DEMO-1"), "blocks DEMO-2, causes DEMO-2, relates to HIDE-1")
}

func TestLinkPermission(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newLinkSite(t)
	ada.want(204, "PUT", "/rest/gidora/1/project/HIDE/member/"+s.mei+"?role=Viewer", "")
	// One of the two issues is enough, whichever it is.
	mei.want(201, "POST", linkPath, linkBody("Blocks", "HIDE-1", "DEMO-1"))
	mei.want(201, "POST", linkPath, linkBody("Blocks", "DEMO-2", "HIDE-1"))
	mei.want(204, "DELETE", linkPath+"/"+firstLink(mei, "DEMO-1"), "")
	// The comment goes to the source.
	comment := strings.TrimSuffix(linkBody("Causes", "HIDE-1", "DEMO-1"), "}") + `,"comment":` + commentBody("Why") + "}"
	mei.want(404, "POST", linkPath, comment)
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Viewer", "")
	mei.want(404, "POST", linkPath, linkBody("Causes", "DEMO-1", "HIDE-1"))
	mei.want(404, "DELETE", linkPath+"/"+firstLink(mei, "DEMO-2"), "")
	equal(t, "unchanged", linksOn(mei, "DEMO-2"), "blocks HIDE-1")
}

func TestLinkComment(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newLinkSite(t)
	with := func(kind, comment string) string {
		return strings.TrimSuffix(linkBody(kind, "DEMO-1", "DEMO-2"), "}") + `,"comment":` + comment + "}"
	}
	total := func(key string) any {
		return ada.want(200, "GET", issuePath+"/"+key+"/comment", "").at("total")
	}
	mei.want(201, "POST", linkPath, with("Duplicate", commentBody("The same thing")))
	equal(t, "on the source", total("DEMO-1"), 1.0)
	equal(t, "on the destination", total("DEMO-2"), 0.0)
	equal(t, "for its watcher", ada.want(200, "GET", itsComments, "").at("comments", 0, "author", "accountId"), s.mei)
	mei.want(201, "POST", linkPath, with("Duplicate", commentBody("Again")))
	equal(t, "with a link that exists", total("DEMO-1"), 2.0)

	// Without the comment there is no link either.
	for _, bad := range []string{`{}`, commentBody(" "), limitedBody(mentioning(), `{"type":"role","value":"Administrator"}`), limitedBody(mentioning(), `{"type":"group","value":"Nobody"}`)} {
		mei.want(400, "POST", linkPath, with("Blocks", bad))
	}
	equal(t, "links", linksOn(mei, "DEMO-1"), "duplicates DEMO-2")
	mei.want(201, "POST", linkPath, with("Blocks", limitedBody(mentioning(), `{"type":"role","value":"Member"}`)))
	equal(t, "visibility", ada.want(200, "GET", itsComments, "").at("comments", 2, "visibility", "value"), "Member")
	// Version 2 has text.
	mei.want(201, "POST", strings.Replace(linkPath, "/3/", "/2/", 1), with("Causes", `{"body":"In words"}`))
	equal(t, "version 2", ada.want(200, "GET", itsComments, "").at("comments", 3, "body", "content", 0, "content", 0, "text"), "In words")
}

func TestLinksInCreateAndEdit(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newLinkSite(t)
	add := func(kind, end, key string) string {
		return fmt.Sprintf(`{"add":{"type":{"name":%q},%q:{"key":%q}}}`, kind, end, key)
	}
	created := func(operations string) string {
		return strings.TrimSuffix(newIssueBody("New"), "}") + `,"update":{"issuelinks":[` + operations + `]}}`
	}
	key := mei.want(201, "POST", issuePath, created(add("Blocks", "outwardIssue", "DEMO-1")+","+add("Blocks", "inwardIssue", "DEMO-2"))).at("key").(string)
	equal(t, "created", linksOn(mei, key), "blocks DEMO-1, is blocked by DEMO-2")
	equal(t, "its history", linkHistory(mei, key), "")
	equal(t, "history of the other", linkHistory(mei, "DEMO-1"), "+is blocked by "+key)

	mei.want(204, "PUT", issuePath+"/DEMO-3", `{"fields":{"summary":"Changed"},"update":{"issuelinks":[`+add("Relates", "inwardIssue", "DEMO-1")+`]}}`)
	equal(t, "edited", linksOn(mei, "DEMO-3"), "relates to DEMO-1")
	equal(t, "one entry", mei.want(200, "GET", issuePath+"/DEMO-3/changelog", "").at("total"), 1.0)
	equal(t, "history", linkHistory(mei, "DEMO-3"), "+relates to DEMO-1")

	// A project that hides the other issue keeps the rest of the entry.
	ada.want(204, "PUT", issuePath+"/DEMO-3", `{"fields":{"summary":"Again"},"update":{"issuelinks":[`+add("Relates", "outwardIssue", "HIDE-1")+`]}}`)
	equal(t, "entries for Mei", mei.want(200, "GET", issuePath+"/DEMO-3/changelog", "").at("total"), 2.0)
	equal(t, "links for Mei", linkHistory(mei, "DEMO-3"), "+relates to DEMO-1")

	issues := s.count("SELECT last_issue_number FROM projects WHERE key = 'DEMO'")
	for _, bad := range []string{
		add("Nothing", "outwardIssue", "DEMO-1"), add("Blocks", "outwardIssue", "DEMO-99"), add("Blocks", "issue", "DEMO-1"),
		`{"set":[]}`, `{"remove":{"id":"10000"}}`, `{"add":"DEMO-1"}`,
		`{"add":{"type":{"name":"Blocks"},"inwardIssue":{"key":"DEMO-1"},"outwardIssue":{"key":"DEMO-2"}}}`,
	} {
		if mei.want(400, "POST", issuePath, created(bad)).at("errors", "issuelinks") == nil {
			t.Errorf("creating with %s: no error for issuelinks", bad)
		}
		if mei.want(400, "PUT", issuePath+"/DEMO-3", `{"update":{"issuelinks":[`+bad+`]}}`).at("errors", "issuelinks") == nil {
			t.Errorf("editing with %s: no error for issuelinks", bad)
		}
	}
	equal(t, "to itself", mei.want(400, "PUT", issuePath+"/DEMO-3", `{"update":{"issuelinks":[`+add("Blocks", "outwardIssue", "DEMO-3")+`]}}`).at("errors", "issuelinks") != nil, true)
	mei.want(400, "PUT", issuePath+"/DEMO-3", `{"fields":{"issuelinks":[]}}`)
	mei.want(400, "PUT", issuePath+"/DEMO-3", `{"fields":{"summary":""},"update":{"issuelinks":[`+add("Causes", "outwardIssue", "DEMO-1")+`]}}`)
	mei.want(400, "POST", issuePath+"/DEMO-3/transitions", `{"transition":{"id":"3"},"update":{"issuelinks":[`+add("Causes", "outwardIssue", "DEMO-1")+`]}}`)
	equal(t, "nothing was saved", linksOn(mei, "DEMO-3"), "relates to DEMO-1")
	equal(t, "no issue was created", s.count("SELECT last_issue_number FROM projects WHERE key = 'DEMO'"), issues)
}

func TestLinkLimit(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newLinkSite(t)
	source := func(key string) string { return ada.want(200, "GET", issuePath+"/"+key, "").at("id").(string) }
	fill := func(project, source string, n int) {
		s.exec(`WITH added AS (INSERT INTO issues (project_id, number, type_id, status_id, priority_id, summary, reporter_account_id, rank)
				SELECT p.id, 1000 + n, 1, 1, 3, 'Many', $1, n FROM projects p, generate_series(1, $3::int) n
				WHERE p.key = $2 RETURNING id)
			INSERT INTO issue_links (type_id, source_id, destination_id) SELECT 1, $4::text::bigint, id FROM added`, s.ada, project, n, source)
	}
	fill("HIDE", source("DEMO-1"), 200)
	// Mei must not learn from a refusal that there are hidden links.
	mei.want(201, "POST", linkPath, linkBody("Causes", "DEMO-1", "DEMO-2"))
	ada.want(413, "POST", linkPath, linkBody("Causes", "DEMO-1", "DEMO-3"))
	fill("DEMO", source("DEMO-3"), 199)
	mei.want(201, "POST", linkPath, linkBody("Relates", "DEMO-2", "DEMO-3"))
	mei.want(413, "POST", linkPath, linkBody("Causes", "DEMO-2", "DEMO-3"))
	mei.want(201, "POST", linkPath, linkBody("Relates", "DEMO-2", "DEMO-3")) // exists
	mei.want(413, "PUT", issuePath+"/DEMO-2", `{"update":{"issuelinks":[{"add":{"type":{"id":"4"},"outwardIssue":{"key":"DEMO-3"}}}]}}`)
}

// Everyone locks the projects in the same order, so nobody fails.
func TestLinkBothWaysAtOnce(t *testing.T) {
	t.Parallel()
	s, ada, _, _ := newLinkSite(t)
	for range 10 {
		var wg sync.WaitGroup
		start := make(chan struct{})
		for _, ends := range [][2]string{{"DEMO-1", "HIDE-1"}, {"HIDE-1", "DEMO-1"}} {
			wg.Go(func() {
				<-start
				if status, err := ada.send("POST", linkPath, linkBody("Relates", ends[0], ends[1])); err != nil || status != 201 {
					t.Errorf("linking = %d, %v", status, err)
				}
			})
			wg.Go(func() {
				<-start
				body := fmt.Sprintf(`{"update":{"issuelinks":[{"add":{"type":{"name":"Blocks"},"outwardIssue":{"key":%q}}}]}}`, ends[1])
				if status, err := ada.send("PUT", issuePath+"/"+ends[0], body); err != nil || status != 204 {
					t.Errorf("editing = %d, %v", status, err)
				}
			})
		}
		close(start)
		wg.Wait()
		equal(t, "links", linksOn(ada, "DEMO-1"), "blocks HIDE-1, is blocked by HIDE-1, relates to HIDE-1")
		s.exec("DELETE FROM issue_links")
	}
}

func TestLinkTypes(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam := newLinkSite(t)
	names := func(c *client) string {
		got := c.want(200, "GET", linkTypePath, "")
		return got.texts(got.at("issueLinkTypes"), "name")
	}
	equal(t, "at first", names(mei), "Blocks, Causes, Duplicate, Relates")
	equal(t, "without a project", names(noam), "")
	noam.want(404, "GET", linkTypePath+"/1", "")
	equal(t, "one", mei.want(200, "GET", linkTypePath+"/1", "").at("inward"), "is blocked by")
	mei.want(404, "GET", linkTypePath+"/9", "")
	mei.want(403, "GET", linkTypesUse, "")
	const body = `{"name":" Tests ","inward":"is tested by","outward":"tests"}`
	for _, r := range [][3]string{{"POST", linkTypePath, body}, {"PUT", linkTypePath + "/1", body}, {"DELETE", linkTypePath + "/1", ""}} {
		s.anonymous().want(401, r[0], r[1], r[2])
		mei.want(404, r[0], r[1], r[2])
	}
	s.anonymous().want(401, "GET", linkTypePath, "")

	for body, field := range map[string]string{
		`{"inward":"a","outward":"b"}`: "name", `{"name":"x","outward":"b"}`: "inward", `{"name":"x","inward":"a","outward":" "}`: "outward",
		`{"name":"a\nb","inward":"a","outward":"b"}`: "name", `{"name":"x","inward":"` + strings.Repeat("ä", 61) + `","outward":"b"}`: "inward",
	} {
		if ada.want(400, "POST", linkTypePath, body).at("errors", field) == nil {
			t.Errorf("%s: no error for %s", body, field)
		}
	}
	taken := ada.want(404, "POST", linkTypePath, `{"name":"BLOCKS","inward":"a","outward":"b"}`)
	equal(t, "name in use", taken.at("errors", "name") != nil, true)
	made := ada.want(201, "POST", linkTypePath, body)
	id := made.at("id").(string)
	equal(t, "trimmed", made.at("name"), "Tests")
	equal(t, "self", made.at("self"), s.url+linkTypePath+"/"+id)
	changed := ada.want(200, "PUT", linkTypePath+"/"+id, `{"outward":"checks"}`)
	equal(t, "changed", changed.at("outward"), "checks")
	equal(t, "kept", changed.at("name"), "Tests")
	ada.want(404, "PUT", linkTypePath+"/"+id, `{"name":"Causes"}`)
	ada.want(400, "PUT", linkTypePath+"/"+id, `{"name":""}`)
	ada.want(404, "PUT", linkTypePath+"/9", `{"name":"Other"}`)
	ada.want(404, "DELETE", linkTypePath+"/9", "")

	mei.want(201, "POST", linkPath, linkBody("tests", "DEMO-1", "DEMO-2"))
	ada.want(201, "POST", linkPath, linkBody("Tests", "DEMO-1", "HIDE-1"))
	equal(t, "current description", linksOn(mei, "DEMO-1"), "checks DEMO-2")
	use := map[string]any{}
	for _, t := range ada.want(200, "GET", linkTypesUse, "").body.([]any) {
		t := t.(map[string]any)
		use[t["name"].(string)] = t["links"]
	}
	equal(t, "in use", use["Tests"], 2.0)
	equal(t, "not in use", use["Blocks"], 0.0)
	entries := s.count("SELECT count(*) FROM issue_changes")
	ada.want(204, "DELETE", linkTypePath+"/"+id, "")
	equal(t, "links", linksOn(ada, "DEMO-1"), "")
	equal(t, "no more history", s.count("SELECT count(*) FROM issue_changes"), entries)
	mei.want(404, "POST", linkPath, linkBody("Tests", "DEMO-1", "DEMO-2"))
}

// Either the link is there and goes with its kind, or it is refused.
func TestDeleteLinkTypeWhileLinking(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newLinkSite(t)
	for n := range 10 {
		id := ada.want(201, "POST", linkTypePath, fmt.Sprintf(`{"name":"Kind %d","inward":"a","outward":"b"}`, n)).at("id").(string)
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Go(func() {
			<-start
			status, err := mei.send("POST", linkPath, fmt.Sprintf(`{"type":{"id":%q},"inwardIssue":{"key":"DEMO-1"},"outwardIssue":{"key":"DEMO-2"}}`, id))
			if err != nil || status != 201 && status != 404 {
				t.Errorf("linking = %d, %v", status, err)
			}
		})
		wg.Go(func() {
			<-start
			if status, err := ada.send("DELETE", linkTypePath+"/"+id, ""); err != nil || status != 204 {
				t.Errorf("deleting = %d, %v", status, err)
			}
		})
		close(start)
		wg.Wait()
		equal(t, "links", s.count("SELECT count(*) FROM issue_links"), 0)
	}
}

func TestLinkedIssuesInJQL(t *testing.T) {
	t.Parallel()
	_, ada, mei, _ := newLinkSite(t)
	mei.want(201, "POST", linkPath, linkBody("Blocks", "DEMO-1", "DEMO-2"))
	mei.want(201, "POST", linkPath, linkBody("Relates", "DEMO-3", "DEMO-1"))
	ada.want(201, "POST", linkPath, linkBody("Blocks", "HIDE-1", "DEMO-1"))
	ada.want(201, "POST", linkTypePath, `{"name":"Waits","inward":"blocks","outward":"waits \"for\""}`)
	ada.want(201, "POST", linkPath, linkBody("Waits", "DEMO-3", "DEMO-1"))
	check := func(c *client, query, want string) {
		t.Helper()
		got := c.want(200, "POST", searchPath, fmt.Sprintf(`{"jql":%q,"fields":["summary"]}`, query+" ORDER BY key"))
		equal(t, query, got.texts(got.at("issues"), "key"), want)
	}
	check(mei, "issue in linkedIssues(DEMO-1)", "DEMO-2, DEMO-3")
	check(ada, "issue in linkedIssues(DEMO-1)", "DEMO-2, DEMO-3, HIDE-1")
	check(mei, "issue not in linkedIssues(demo-1)", "DEMO-1")
	check(mei, "NOT issue in linkedIssues('DEMO-1')", "DEMO-1")
	check(mei, `issue in linkedIssues(DEMO-2, "IS blocked by")`, "DEMO-1")
	check(mei, "issue in linkedIssues(DEMO-2, causes)", "")
	// Two kinds use this description, each on another side.
	check(mei, "issue in linkedIssues(DEMO-1, blocks)", "DEMO-2, DEMO-3")
	check(mei, `issue in linkedIssues(DEMO-3, "waits \"for\"")`, "DEMO-1")
	check(mei, "issue in linkedIssues(DEMO-1) AND issue = DEMO-3 OR issue in linkedIssues(DEMO-2)", "DEMO-1, DEMO-3")

	message := func(query string) any {
		t.Helper()
		return mei.want(400, "POST", searchPath, searchBody(query)).at("errorMessages", 0)
	}
	equal(t, "hidden key", message("issue in linkedIssues(HIDE-1)"), message("issue in linkedIssues(HIDE-9)"))
	equal(t, "hidden key with a description", message("issue in linkedIssues(HIDE-1, blocks)"), message("issue in linkedIssues(HIDE-9, blocks)"))
	message("issue in linkedIssues(DEMO-1, nothing)")
	parsed := mei.want(200, "POST", parsePath, `{"queries":["issue in linkedIssues(DEMO-1, blocks)"]}`)
	equal(t, "function", parsed.at("queries", 0, "structure", "where", "operand", "function"), "linkedIssues")
	equal(t, "arguments", fmt.Sprint(parsed.at("queries", 0, "structure", "where", "operand", "arguments")), "[DEMO-1 blocks]")
}

func TestLinksInWebhooks(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	for _, summary := range []string{"One", "Two"} {
		h.mei.want(201, "POST", issuePath, newIssueBody(summary))
	}
	h.deliver()
	h.hook("/a", "jira:issue_updated", "")
	h.mei.want(201, "POST", linkPath, linkBody("Blocks", "DEMO-1", "DEMO-2"))
	got := h.deliver()
	equal(t, "events", kinds(got), "jira:issue_updated jira:issue_updated")
	texts := map[any]any{}
	for _, d := range got {
		item := d.at(t, "changelog", "items", 0).(map[string]any)
		if _, sent := item["linked"]; sent {
			t.Error("the event has the ID of the other issue")
		}
		texts[d.at(t, "issue", "key")] = item["toString"]
	}
	equal(t, "source", texts["DEMO-1"], "blocks DEMO-2")
	equal(t, "destination", texts["DEMO-2"], "is blocked by DEMO-1")

	// Gone before it is sent: nothing names the deleted issue.
	h.mei.want(201, "POST", linkPath, linkBody("Causes", "DEMO-1", "DEMO-2"))
	h.ada.want(204, "DELETE", issuePath+"/DEMO-2", "")
	equal(t, "after deleting", kinds(h.after(time.Minute)), "")
	equal(t, "left", h.waiting(), 0)
}

// Whoever could edit issues can link them after the upgrade.
func TestIssueLinksUpgrade(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db, err := pgx.Connect(ctx, storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close(ctx) }()
	files, err := filepath.Glob("../store/migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		upgrade := strings.HasSuffix(file, "_issue_links.sql")
		if upgrade {
			if _, err := db.Exec(ctx, "INSERT INTO permission_grants (scheme_id, permission, holder) VALUES (1, 'EDIT_ISSUES', 'reporter')"); err != nil {
				t.Fatal(err)
			}
		}
		if _, err = db.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
		if !upgrade {
			continue
		}
		const holders = `(SELECT array_agg(ROW(scheme_id, holder, role_id, group_id, account_id, field_id)::text ORDER BY id) FROM permission_grants WHERE permission = `
		var same bool
		if err := db.QueryRow(ctx, "SELECT "+holders+"'EDIT_ISSUES') = "+holders+"'LINK_ISSUES')").Scan(&same); err != nil || !same {
			t.Fatalf("holders are the same: %v, %v", same, err)
		}
		return
	}
	t.Fatal("missing issue links migration")
}
