package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
)

const (
	archivePath   = issuePath + "/archive"
	unarchivePath = issuePath + "/unarchive"
	archivedPath  = "/rest/gidora/1/project/DEMO/archived-issues"
	demoPath      = projectPath + "/DEMO"
)

func named(keys ...string) string { return `{"issueIdsOrKeys":["` + strings.Join(keys, `","`) + `"]}` }

func (c *client) archive(keys ...string) reply {
	c.site.t.Helper()
	return c.want(200, "PUT", archivePath, named(keys...))
}

func (c *client) unarchive(keys ...string) reply {
	c.site.t.Helper()
	return c.want(200, "PUT", unarchivePath, named(keys...))
}

// whole is all that the API says about an issue, and its history.
func whole(c *client, key string) string {
	c.site.t.Helper()
	data, err := json.Marshal([]any{c.want(200, "GET", issuePath+"/"+key, "").body, c.want(200, "GET", issuePath+"/"+key+"/changelog", "").body,
		c.want(200, "GET", issuePath+"/"+key+"/comment", "").body, c.want(200, "GET", issuePath+"/"+key+"/worklog", "").body,
		c.want(200, "GET", issuePath+"/"+key+"/remotelink", "").body})
	if err != nil {
		c.site.t.Fatal(err)
	}
	return string(data)
}

func TestArchiveIssue(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	mei.issues(3)
	mei.want(403, "PUT", archivePath, named("DEMO-1"))
	noam.want(400, "PUT", archivePath, named("DEMO-1"))
	got := ada.archive("demo-1", "DEMO-99", "DEMO-1")
	equal(t, "updated", got.at("numberOfIssuesUpdated"), 1.0)
	equal(t, "missing", got.at("errors", "issuesNotFound", "count"), 1.0)
	equal(t, "its name", got.at("errors", "issuesNotFound", "issueIdsOrKeys", 0), "DEMO-99")
	equal(t, "again", ada.archive("DEMO-1").at("numberOfIssuesUpdated"), 0.0)

	// The page stays, and says what happened.
	for c, may := range map[*client]bool{ada: true, mei: false} {
		page := c.want(200, "GET", issuePath+"/DEMO-1", "")
		equal(t, "by", page.at("properties", "archive", "by", "accountId"), s.ada)
		equal(t, "may bring back", page.at("properties", "archive", "canRestore"), may)
		equal(t, "whole project", page.at("properties", "archive", "project"), false)
		equal(t, "listed", page.at("properties", "listed"), false)
	}
	equal(t, "live", mei.want(200, "GET", issuePath+"/DEMO-2", "").at("properties", "archive"), nil)
	noam.want(404, "GET", issuePath+"/DEMO-1", "")
	log := mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "")
	equal(t, "history", log.at("values", 0, "items", 0, "field"), "archived")
	list := mei.want(200, "GET", archivedPath+"?query=card%201", "")
	equal(t, "list", list.texts(list.at("values"), "key"), "DEMO-1")
	equal(t, "may bring back", list.at("canRestore"), false)
	equal(t, "no match", mei.want(200, "GET", archivedPath+"?query=card%202", "").at("total"), 0.0)
	noam.want(404, "GET", archivedPath, "")

	mei.want(403, "PUT", unarchivePath, named("DEMO-1"))
	noam.want(400, "PUT", unarchivePath, named("DEMO-1"))
	equal(t, "back", ada.unarchive("DEMO-1").at("numberOfIssuesUpdated"), 1.0)
	equal(t, "at the end", mei.planner().keys(mei.planner().cards)+", "+mei.planner().keys(mei.planner().backlog), "DEMO-2, DEMO-3, DEMO-1")
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Changed"}}`)
	equal(t, "empty list", ada.want(200, "GET", archivedPath, "").at("total"), 0.0)

	ada.want(400, "PUT", archivePath, `{"issueIdsOrKeys":[]}`)
	ada.want(400, "PUT", archivePath, `{}`)
	ada.want(400, "PUT", archivePath, named("DEMO-98", "DEMO-99"))
	ada.want(412, "PUT", archivePath, named(strings.Split(strings.Repeat("DEMO-1,", 1000)+"DEMO-2", ",")...))
	equal(t, "nothing done", ada.want(200, "GET", archivedPath, "").at("total"), 0.0)
}

func TestArchiveFamilies(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newFamily(t)
	ada.want(400, "PUT", archivePath, named("DEMO-3")) // alone
	got := ada.archive("DEMO-3", "DEMO-5")
	equal(t, "sub-task", got.at("errors", "issueIsSubtask", "issueIdsOrKeys", 0), "DEMO-3")
	equal(t, "with its parent", ada.archive("DEMO-3", "DEMO-2").at("numberOfIssuesUpdated"), 3.0)
	page := ada.want(200, "GET", issuePath+"/DEMO-3", "")
	equal(t, "comes back with it", page.at("properties", "archive", "withParent"), true)
	equal(t, "not alone", page.at("properties", "archive", "canRestore"), false)
	ada.want(400, "PUT", unarchivePath, named("DEMO-4"))
	equal(t, "family", familyOf(mei, "DEMO-2"), "DEMO-1: DEMO-3, DEMO-4")
	mei.want(400, "PUT", issuePath+"/DEMO-1", `{"fields":{"parent":{"key":"DEMO-2"}}}`)
	mei.want(400, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Sub-task"},"summary":"New"`+under("DEMO-2")+`}}`)
	equal(t, "all back", ada.unarchive("DEMO-2").at("numberOfIssuesUpdated"), 3.0)

	// The children of an epic stay, and keep it.
	equal(t, "epic", ada.archive("DEMO-1").at("numberOfIssuesUpdated"), 1.0)
	equal(t, "keeps it", familyOf(mei, "DEMO-2"), "DEMO-1: DEMO-3, DEMO-4")
	equal(t, "found by it", mei.found("parent = DEMO-1"), "DEMO-2")
	p := mei.planner()
	equal(t, "epics", mei.want(200, "GET", p.board+"/epic", "").at("total"), 0.0)
	mei.want(409, "POST", epicPath+"/DEMO-1/issue", `{"issues":["DEMO-2"]}`)

	// A hidden sub-task goes along, and nobody hears of it.
	_, level := secureDemo(ada, `{"name":"Secret","members":[]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-3", `{"fields":{"security":{"id":"`+level+`"}}}`)
	ada.want(200, "PUT", demoPath, `{"leadAccountId":"`+s.mei+`"}`)
	mei.want(404, "GET", issuePath+"/DEMO-3", "")
	equal(t, "without the hidden one", mei.archive("DEMO-2").at("numberOfIssuesUpdated"), 2.0)
	equal(t, "the hidden one", ada.want(200, "GET", issuePath+"/DEMO-3", "").at("properties", "archive", "withParent"), true)
	mei.want(400, "PUT", archivePath, named("DEMO-3"))
}

func TestArchiveFromSprint(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	ada.issues(3)
	p := ada.planner()
	id := p.create("Week 1")
	p.add(id, "DEMO-1", "DEMO-2")
	p.start(id)
	ada.archive("DEMO-1")
	equal(t, "sprint", p.keys(inSprint(id)), "DEMO-2")
	log := ada.want(200, "GET", issuePath+"/DEMO-1/changelog", "")
	entry := log.at("values", len(log.at("values").([]any))-1, "items")
	equal(t, "one entry", log.texts(entry, "field"), "archived, sprint")
	ada.want(409, "POST", sprintPath+"/"+id+"/issue", `{"issues":["DEMO-1"]}`)
	ada.want(409, "PUT", rankPath, `{"issues":["DEMO-2"],"rankAfterIssue":"DEMO-1"}`)
	ada.want(409, "PUT", rankPath, `{"issues":["DEMO-1"],"rankAfterIssue":"DEMO-2"}`)
	ada.unarchive("DEMO-1")
	equal(t, "sprint", p.keys(inSprint(id)), "DEMO-2")
	equal(t, "backlog", p.keys(p.backlog), "DEMO-3, DEMO-1")
}

// writes are requests that change DEMO-1, with DEMO-2 for the other end.
func writes(s *site, ada *client) map[string][3]string {
	one := issuePath + "/DEMO-1"
	comment := addComment(ada, "DEMO-1", "Kept")
	work := ada.want(201, "POST", one+"/worklog", `{"timeSpentSeconds":60}`).at("id").(string)
	web := fmt.Sprint(ada.want(201, "POST", one+"/remotelink", `{"object":{"url":"https://example.com","title":"Kept"}}`).at("id"))
	file := ada.want(200, "POST", filesPath, form("a.txt", "text/plain", "a")).at(0, "id").(string)
	ada.want(201, "POST", linkPath, linkBody("Blocks", "DEMO-1", "DEMO-2"))
	link := ada.want(200, "GET", one, "").at("fields", "issuelinks", 0, "id").(string)
	move := ada.want(200, "GET", one+"/transitions", "").at("transitions", 0, "id").(string)
	board := fmt.Sprint(ada.planner().id)
	return map[string][3]string{
		"edit":            {"PUT", one, `{"fields":{"summary":"No"}}`},
		"assign":          {"PUT", one + "/assignee", `{"accountId":"` + s.ada + `"}`},
		"move":            {"POST", one + "/transitions", `{"transition":{"id":"` + move + `"}}`},
		"delete":          {"DELETE", one, ""},
		"comment":         {"POST", one + "/comment", commentBody("No")},
		"edit comment":    {"PUT", one + "/comment/" + comment, commentBody("No")},
		"delete comment":  {"DELETE", one + "/comment/" + comment, ""},
		"work":            {"POST", one + "/worklog", `{"timeSpentSeconds":60}`},
		"edit work":       {"PUT", one + "/worklog/" + work, `{"timeSpentSeconds":120}`},
		"delete work":     {"DELETE", one + "/worklog/" + work, ""},
		"file":            {"POST", filesPath, form("b.txt", "text/plain", "b")},
		"delete file":     {"DELETE", filePath + file, ""},
		"web link":        {"POST", one + "/remotelink", `{"object":{"url":"https://example.org","title":"No"}}`},
		"edit web link":   {"PUT", one + "/remotelink/" + web, `{"object":{"url":"https://example.org","title":"No"}}`},
		"delete web link": {"DELETE", one + "/remotelink/" + web, ""},
		"link":            {"POST", linkPath, linkBody("Relates", "DEMO-1", "DEMO-2")},
		"link to it":      {"POST", linkPath, linkBody("Relates", "DEMO-2", "DEMO-1")},
		"delete link":     {"DELETE", linkPath + "/" + link, ""},
		"vote":            {"POST", one + "/votes", ""},
		"watch":           {"POST", one + "/watchers", `"` + s.mei + `"`},
		"stop watching":   {"DELETE", one + "/watchers?accountId=" + s.ada, ""},
		"rank":            {"PUT", rankPath, `{"issues":["DEMO-1"],"rankAfterIssue":"DEMO-2"}`},
		"backlog":         {"POST", "/rest/agile/1.0/backlog/" + board + "/issue", `{"issues":["DEMO-1"]}`},
		"board":           {"POST", boardPath + "/" + board + "/issue", `{"issues":["DEMO-1"]}`},
	}
}

func TestArchivedIssueIsReadOnly(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	ada.issues(2)
	requests := writes(s, ada)
	ada.archive("DEMO-1")
	before := whole(ada, "DEMO-1")
	for name, r := range requests {
		got := ada.want(409, r[0], r[1], r[2])
		if text := fmt.Sprint(got.body); !strings.Contains(text, "archived") {
			t.Errorf("%s: %s", name, text)
		}
	}
	// Links on a form name the other issue.
	ada.want(409, "PUT", issuePath+"/DEMO-2", `{"update":{"issuelinks":[{"add":{"type":{"name":"Relates"},"outwardIssue":{"key":"DEMO-1"}}}]}}`)
	ada.want(201, "POST", bulkPath+"issues/fields", `{"selectedIssueIdsOrKeys":["DEMO-1"],"selectedActions":["labels"],"editedFieldsInput":{"labelsFields":[{"fieldId":"labels","bulkEditMultiSelectFieldOption":"ADD","labels":[{"name":"no"}]}]}}`)
	bulkStep(t, s)
	equal(t, "bulk", ada.want(200, "GET", bulkJobs, "").at(0, "failures", 0, "reason"), "archived")
	equal(t, "unchanged", whole(ada, "DEMO-1"), before)

	// What the app asks before it shows a button.
	mine := ada.want(200, "GET", minePath+"?issueKey=DEMO-1&permissions=BROWSE_PROJECTS,EDIT_ISSUES,ADD_COMMENTS", "")
	equal(t, "browse", mine.at("permissions", "BROWSE_PROJECTS", "havePermission"), true)
	equal(t, "edit", mine.at("permissions", "EDIT_ISSUES", "havePermission"), false)
	id := ada.want(200, "GET", issuePath+"/DEMO-1", "").at("id").(string)
	check := ada.want(200, "POST", permissionsPath+"/check", `{"projectPermissions":[{"permissions":["EDIT_ISSUES","BROWSE_PROJECTS"],"issues":[`+id+`]}]}`)
	equal(t, "checked", check.texts(check.at("projectPermissions"), "permission"), "BROWSE_PROJECTS")
}

func TestArchivedInDatabase(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	ada.issues(2)
	part := newComponent(ada, "DEMO", "Shop", "")
	version := newVersion(ada, "DEMO", "1.0", "")
	writes(s, ada)
	statements := map[string]string{
		"issue":          "UPDATE issues SET summary = 'No' WHERE number = 1",
		"delete":         "DELETE FROM issues WHERE number = 1",
		"comment":        "UPDATE comments SET edited_at = now()",
		"delete comment": "DELETE FROM comments",
		"work":           "UPDATE worklogs SET seconds = 1",
		"file":           "DELETE FROM attachments",
		"web link":       "DELETE FROM web_links",
		"link":           "DELETE FROM issue_links",
		"watcher":        "DELETE FROM issue_watchers WHERE issue_id = (SELECT id FROM issues WHERE number = 1)",
		"vote":           "INSERT INTO issue_votes (issue_id, account_id) SELECT id, '" + s.mei + "' FROM issues WHERE number = 1",
		"resolution":     "INSERT INTO issue_resolutions (issue_id, resolution_id) SELECT i.id, (SELECT min(id) FROM resolutions) FROM issues i WHERE number = 1",
		"component":      "INSERT INTO issue_components (issue_id, component_id) SELECT id, " + part + " FROM issues WHERE number = 1",
		"version":        "INSERT INTO issue_versions (issue_id, version_id, fixes) SELECT id, " + version + ", true FROM issues WHERE number = 1",
	}
	try := func(sql string, upkeep bool) error {
		return pgx.BeginFunc(t.Context(), s.db, func(tx pgx.Tx) error {
			if upkeep {
				if err := access.Upkeep(t.Context(), tx); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(t.Context(), sql); err != nil {
				return err
			}
			return errUndo
		})
	}
	refused := func() {
		t.Helper()
		for name, sql := range statements {
			var pg *pgconn.PgError
			if err := try(sql, false); !errors.As(err, &pg) || pg.Code != "GA001" {
				t.Errorf("%s: %v", name, err)
			}
			if err := try(sql, true); !errors.Is(err, errUndo) {
				t.Errorf("upkeep of %s: %v", name, err)
			}
		}
	}
	for name, sql := range statements {
		if err := try(sql, false); !errors.Is(err, errUndo) {
			t.Errorf("%s before: %v", name, err)
		}
	}
	ada.archive("DEMO-1")
	refused()
	if err := try("DELETE FROM projects", false); !errors.Is(err, errUndo) {
		t.Errorf("deleting the project: %v", err)
	}
	ada.unarchive("DEMO-1")
	ada.want(204, "POST", demoPath+"/archive", "")
	refused()
	if err := try("DELETE FROM projects", false); !errors.Is(err, errUndo) {
		t.Errorf("deleting the archived project: %v", err)
	}
}

var errUndo = errors.New("undo")

func TestArchivedIssuesAreNotListed(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	part, version := newComponent(ada, "DEMO", "Shop", ""), newVersion(ada, "DEMO", "1.0", "")
	newTask(ada, "DEMO", "Task", in("Shop")+having("fixVersions", "1.0")+`,"labels":["rare"]`)
	newTask(ada, "DEMO", "Task", in("Shop")+having("fixVersions", "1.0")+`,"labels":["common"]`)
	numbers := func(cards string, n float64) {
		t.Helper()
		p := mei.planner()
		equal(t, "search", mei.found("project = DEMO"), cards)
		equal(t, "count", mei.want(200, "POST", countPath, searchBody("project = DEMO")).at("count"), n)
		// What comes back is last there.
		both := strings.Split(strings.Trim(p.keys(p.cards)+", "+p.keys(p.backlog), ", "), ", ")
		slices.Sort(both)
		equal(t, "board and backlog", strings.Join(both, ", "), cards)
		equal(t, "component", mei.want(200, "GET", componentPath+"/"+part+"/relatedIssueCounts", "").at("issueCount"), n)
		equal(t, "version", mei.want(200, "GET", versionPath+"/"+version+"/relatedIssueCounts", "").at("issuesFixedCount"), n)
		equal(t, "statuses", mei.want(200, "POST", countsPath, `{"jql":"project = DEMO","field":"status","maxResults":5}`).at("total"), n)
		equal(t, "issues to choose", len(mei.suggested("key", "DEMO-")), int(n))
		equal(t, "labels to choose", len(mei.suggested("labels", "rare")), int(n)-1)
		equal(t, "labels", mei.want(200, "GET", restPath+"/label", "").at("total"), n)
	}
	numbers("DEMO-1, DEMO-2", 2)
	ada.archive("DEMO-1")
	numbers("DEMO-2", 1)
	equal(t, "a query that names it", mei.found("key = DEMO-1"), "")
	equal(t, "past", s.count("SELECT count(*) FROM issue_changes c JOIN issues i ON i.id = c.issue_id WHERE i.number = 1"), 1)
	mei.want(200, "GET", s.lastDays(historyPath, 2), "")
	ada.unarchive("DEMO-1")
	numbers("DEMO-1, DEMO-2", 2)
	mei.want(400, "POST", searchPath, `{"jql":"project = DEMO","includeArchivedProjects":true}`)
}

func TestUpkeepReachesArchivedIssues(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	shop, office := newComponent(ada, "DEMO", "Shop", ""), newComponent(ada, "DEMO", "Office", "")
	first, second := newVersion(ada, "DEMO", "1.0", ""), newVersion(ada, "DEMO", "2.0", "")
	newTask(ada, "DEMO", "Bug", in("Shop")+having("versions", "1.0"))
	resolution := addResolution(ada, "Obsolete")
	id := ada.want(200, "GET", issuePath+"/DEMO-1", "").at("id").(string)
	ada.site.exec("INSERT INTO issue_resolutions (issue_id, resolution_id) VALUES (" + id + ", " + resolution + ")")
	ada.archive("DEMO-1")
	ada.want(204, "DELETE", componentPath+"/"+shop+"?moveIssuesTo="+office, "")
	ada.want(204, "PUT", versionPath+"/"+first+"/mergeto/"+second, "")
	with := ada.want(200, "GET", resolutionPath+"/search", "").at("values", 0, "id").(string)
	status, err := ada.send("DELETE", resolutionPath+"/"+resolution+"?replaceWith="+with, "")
	if err != nil || status >= 400 {
		t.Errorf("deleting the resolution: %d %v", status, err)
	}
	fields := ada.want(200, "GET", issuePath+"/DEMO-1", "")
	equal(t, "component", fields.texts(fields.at("fields", "components"), "name"), "Office")
	equal(t, "version", fields.texts(fields.at("fields", "versions"), "name"), "2.0")
	equal(t, "resolution", fields.at("fields", "resolution", "id"), with)
}

func TestArchiveByQuery(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam := newFamily(t)
	const query = `{"jql":"project = DEMO AND key != DEMO-5"}`
	for _, body := range []string{`{}`, `{"jql":""}`, `{"jql":"nonsense"}`, `{"jql":"key = DEMO-5 AND summary ~ nothing"}`} {
		ada.want(400, "POST", archivePath, body)
	}
	noam.want(400, "POST", archivePath, query)
	address := ada.want(202, "POST", archivePath, query).body.(string)
	_, task, _ := strings.Cut(address, "/rest/")
	ada.want(412, "POST", archivePath, query)
	for range 4 {
		bulkStep(t, s)
	}
	got := ada.want(200, "GET", "/rest/"+task, "")
	equal(t, "status", got.at("status"), "COMPLETE")
	equal(t, "done", got.at("result", "done"), 4.0) // the sub-tasks with their parent
	equal(t, "rest", ada.found("project = DEMO"), "DEMO-5")

	// Whoever may not do it hears that for each issue.
	mei.want(202, "POST", archivePath, `{"jql":"key = DEMO-5"}`)
	bulkStep(t, s)
	equal(t, "reason", mei.want(200, "GET", bulkJobs, "").at(0, "failures", 0, "reason"), "permission")

	ada.unarchive("DEMO-2")
	ada.want(201, "POST", bulkJobs+"/archive", `{"selectedIssueIdsOrKeys":["DEMO-3","DEMO-5"]}`)
	bulkStep(t, s)
	bulkStep(t, s)
	equal(t, "alone", ada.want(200, "GET", bulkJobs, "").at(0, "failures", 0, "reason"), "withParent")
	equal(t, "chosen", ada.found("project = DEMO"), "DEMO-2, DEMO-3, DEMO-4")
}

func TestArchiveProject(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	mei.issues(2)
	p := ada.planner()
	sprint := p.create("Week 1")
	p.add(sprint, "DEMO-2")
	requests := writes(s, ada)
	ada.archive("DEMO-2")
	mei.want(403, "POST", demoPath+"/archive", "")
	noam.want(404, "POST", demoPath+"/archive", "")
	ada.want(204, "POST", demoPath+"/archive", "")
	ada.want(204, "POST", demoPath+"/archive", "")

	page := mei.want(200, "GET", demoPath, "")
	equal(t, "archived", page.at("archived"), true)
	equal(t, "by", page.at("archivedBy", "accountId"), s.ada)
	equal(t, "may bring back", page.at("properties", "canRestore"), false)
	equal(t, "admin may", ada.want(200, "GET", demoPath, "").at("properties", "canRestore"), true)
	equal(t, "live projects", mei.want(200, "GET", projectPath+"/search", "").at("total"), 0.0)
	equal(t, "archived projects", mei.want(200, "GET", projectPath+"/search?status=archived", "").at("total"), 1.0)
	equal(t, "outsiders", noam.want(200, "GET", projectPath+"/search?status=archived", "").at("total"), 0.0)
	equal(t, "version 2", len(mei.want(200, "GET", "/rest/api/2/project", "").body.([]any)), 0)
	equal(t, "boards", mei.want(200, "GET", boardPath, "").at("total"), 0.0)
	equal(t, "its boards", mei.want(200, "GET", boardPath+"?projectKeyOrId=DEMO", "").at("total"), 1.0)
	equal(t, "search", mei.found("project = DEMO"), "")
	equal(t, "names", len(mei.suggested("project", "Demo")), 0)
	equal(t, "board and backlog", p.keys(p.cards)+p.keys(p.backlog), "DEMO-1")
	issue := mei.want(200, "GET", issuePath+"/DEMO-1", "")
	equal(t, "of the project", issue.at("properties", "archive", "project"), true)
	equal(t, "create", mei.want(200, "GET", minePath+"?permissions=CREATE_ISSUES", "").at("permissions", "CREATE_ISSUES", "havePermission"), false)

	before := whole(ada, "DEMO-1")
	requests["create"] = [3]string{"POST", issuePath, newIssueBody("No")}
	requests["rename"] = [3]string{"PUT", demoPath, `{"name":"No"}`}
	requests["member"] = [3]string{"PUT", "/rest/gidora/1/project/DEMO/member/" + noamID, ""}
	requests["component"] = [3]string{"POST", componentPath, `{"project":"DEMO","name":"No"}`}
	requests["version"] = [3]string{"POST", versionPath, `{"projectId":` + page.at("id").(string) + `,"name":"No"}`}
	requests["sprint"] = [3]string{"POST", sprintPath, fmt.Sprintf(`{"name":"No","originBoardId":%v}`, p.id)}
	requests["start sprint"] = [3]string{"POST", sprintPath + "/" + sprint, `{"state":"active",` + fortnight + `}`}
	requests["add a board"] = [3]string{"POST", ownBoards, `{"name":"No","jql":""}`}
	requests["rule"] = [3]string{"POST", rulePath, ruleBody("changed", "", ruleComment("No"))}
	flow := ada.want(200, "GET", "/rest/gidora/1/project/DEMO/workflow", "")
	requests["workflow"] = [3]string{"PUT", "/rest/gidora/1/project/DEMO/workflow", fmt.Sprintf(`{"workflowId":%q}`, fmt.Sprint(flow.at("workflowId")))}
	for name, r := range requests {
		if status, err := ada.send(r[0], r[1], r[2]); name != "file" && (err != nil || status != 409) {
			t.Errorf("%s: %d %v", name, status, err)
		}
	}
	ada.want(409, "POST", filesPath, form("b.txt", "text/plain", "b"))
	equal(t, "unchanged", whole(ada, "DEMO-1"), before)
	ada.want(400, "PUT", unarchivePath, named("DEMO-2"))

	// In the trash and back it is still archived.
	id := page.at("id").(string)
	ada.want(204, "DELETE", demoPath, "")
	equal(t, "only in the trash", ada.want(200, "GET", projectPath+"/search?status=archived", "").at("total"), 0.0)
	ada.want(200, "POST", projectPath+"/"+id+"/restore", "")
	equal(t, "still archived", ada.want(200, "GET", demoPath, "").at("archived"), true)
	mei.want(403, "POST", demoPath+"/restore", "")
	noam.want(403, "POST", demoPath+"/restore", "")
	equal(t, "back", ada.want(200, "POST", demoPath+"/restore", "").at("archived"), nil)
	equal(t, "its issues", mei.found("project = DEMO"), "DEMO-1")
	equal(t, "archived before", ada.unarchive("DEMO-2").at("numberOfIssuesUpdated"), 1.0)
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Changed"}}`)
}

func TestArchiveAndRules(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	key, other := r.issue("One"), r.issue("Two")
	id := r.rule(r.mei, "changed", "", labelled("seen"))
	r.mei.want(204, "PUT", issuePath+"/"+key, `{"fields":{"summary":"Changed"}}`)
	r.mei.archive(key) // before the rule had its turn
	r.run()
	equal(t, "labels", r.labels(key), "[]")
	equal(t, "log", r.total(r.mei, id), 0.0)
	equal(t, "still on", r.mei.want(200, "GET", rulePath+"/"+id, "").at("active"), true)

	r.mei.want(204, "PUT", issuePath+"/"+other, `{"fields":{"summary":"Changed"}}`)
	r.mei.want(204, "POST", demoPath+"/archive", "")
	equal(t, "waiting", r.count("SELECT count(*) FROM automation_events"), 0)
	r.run()
	equal(t, "still on", r.mei.want(200, "GET", rulePath+"/"+id, "").at("active"), true)
	r.mei.want(200, "POST", demoPath+"/restore", "") // administers only the project
	r.mei.want(204, "PUT", issuePath+"/"+other, `{"fields":{"summary":"Again"}}`)
	r.run()
	equal(t, "runs again", r.labels(other), "[seen]")
}

func TestArchiveWebhooks(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.mei.issues(1)
	h.hook("/a", "jira:issue_updated project_archived project_restored_archived", `,"jql":"project = DEMO"`)
	h.ada.archive("DEMO-1")
	got := h.deliver()
	equal(t, "how many", len(got), 1)
	equal(t, "change", got[0].body["changelog"].(map[string]any)["items"].([]any)[0].(map[string]any)["field"], "archived")
	h.ada.want(204, "POST", demoPath+"/archive", "")
	equal(t, "project", h.deliver()[0].body["webhookEvent"], "project_archived")
	h.ada.want(200, "POST", demoPath+"/restore", "")
	equal(t, "back", h.deliver()[0].body["webhookEvent"], "project_restored_archived")
}

// Each list says whether archived issues belong in it. Searches and counts get that from
// compile and Filter.
func TestListsLeaveOutArchivedIssues(t *testing.T) {
	t.Parallel()
	statement := regexp.MustCompile("(?s)(?:FROM|JOIN) issues i\\b.*?\n\n")
	for _, name := range []string{"search/search", "search/counts", "boards/columns", "boards/estimates", "components/components", "versions/versions", "issues/estimates", "issues/lists"} {
		data, err := os.ReadFile("../" + name + ".go")
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range statement.FindAllString(string(data)+"\n\n", -1) {
			if !strings.Contains(part, "access.InProject(") && !strings.Contains(part, "access.Listed(") && !strings.Contains(part, "+filter") {
				t.Errorf("%s doesn't say whether archived issues belong in this list: %s", name, part)
			}
		}
	}
}
