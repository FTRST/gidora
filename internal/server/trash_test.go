package server

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

const (
	projectPath = "/rest/api/3/project"
	trashPath   = projectPath + "/search?status=deleted&orderBy=-deletedDate"
)

func restorePath(id string) string { return "/rest/gidora/1/project/" + id + "/restore" }

// trashed returns the ID of the only project in the trash that had this key.
func (s *site) trashed(key string) (id string) {
	s.t.Helper()
	if err := s.db.QueryRow(s.t.Context(), "SELECT id::text FROM projects WHERE key = $1 AND deleted_at IS NOT NULL", key).Scan(&id); err != nil {
		s.t.Fatal(err)
	}
	return id
}

func TestTrash(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("Kept"))
	addComment(mei, "DEMO-1", "Still here")
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	id := s.trashed("DEMO")

	// Only the list shows it, and only to server administrators.
	list := ada.want(200, "GET", trashPath, "")
	equal(t, "total", list.at("total"), 1.0)
	equal(t, "id", list.at("values", 0, "id"), id)
	equal(t, "deleted", list.at("values", 0, "deleted"), true)
	equal(t, "by", list.at("values", 0, "deletedBy", "accountId"), s.ada)
	if list.at("values", 0, "deletedDate") == nil {
		t.Error("no date")
	}
	equal(t, "live", ada.want(200, "GET", projectPath+"/search", "").at("total"), 0.0)
	equal(t, "both", ada.want(200, "GET", projectPath+"/search?status=live&status=deleted", "").at("total"), 1.0)
	equal(t, "archived", ada.want(200, "GET", projectPath+"/search?status=archived", "").at("total"), 0.0)
	for _, c := range []*client{mei, noam} {
		equal(t, "a member's list", c.want(200, "GET", trashPath, "").at("total"), 0.0)
		for _, name := range []string{id, "DEMO", "1"} {
			c.want(403, "POST", restorePath(name), `{}`)
			c.want(403, "POST", projectPath+"/"+name+"/restore", "")
			c.want(404, "DELETE", projectPath+"/"+name+"?enableUndo=false", "")
		}
	}
	for _, c := range []*client{ada, mei} {
		c.want(404, "GET", projectPath+"/"+id, "")
		c.want(404, "GET", issuePath+"/DEMO-1", "")
	}

	ada.want(404, "POST", restorePath("1"), `{}`)
	ada.want(400, "POST", restorePath(id), `{"key":"no"}`)
	ada.want(400, "POST", restorePath(id), ``)
	got := ada.want(200, "POST", restorePath(id), `{}`)
	equal(t, "key", got.at("key"), "DEMO")
	equal(t, "changes", fmt.Sprint(got.at("lostKeys"), got.at("statuses"), got.at("leftBacklog")), "[] [] 0")
	equal(t, "comments", mei.want(200, "GET", issuePath+"/DEMO-1/comment", "").at("total"), 1.0)
	noam.want(404, "GET", projectPath+"/DEMO", "")
	ada.want(404, "POST", restorePath(id), `{}`) // it's live
	equal(t, "empty trash", ada.want(200, "GET", trashPath, "").at("total"), 0.0)
	equal(t, "next number", mei.want(201, "POST", issuePath, newIssueBody("Next")).at("key"), "DEMO-2")

	// Jira's operation takes the key too.
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	equal(t, "restored", ada.want(200, "POST", projectPath+"/DEMO/restore", "").at("id"), id)

	// Deleting for good takes only the ID, and not without saying so.
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	ada.want(404, "DELETE", projectPath+"/"+id, "")
	ada.want(404, "DELETE", projectPath+"/DEMO?enableUndo=false", "")
	ada.want(204, "DELETE", projectPath+"/"+id+"?enableUndo=false", "")
	ada.want(404, "DELETE", projectPath+"/"+id+"?enableUndo=false", "")
	ada.want(404, "POST", restorePath(id), `{}`)
	var left int
	if err := s.db.QueryRow(t.Context(), "SELECT count(*) FROM issues").Scan(&left); err != nil {
		t.Fatal(err)
	}
	equal(t, "issues left", left, 0)
}

func TestRestoreKeys(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	for _, key := range []string{"FIRST", "SECOND", "DEMO"} {
		ada.want(200, "PUT", projectPath+"/DEMO", `{"key":"`+key+`"}`)
	}
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	id := s.trashed("DEMO")

	// One key is in use, and one is another project's former key.
	ada.want(201, "POST", projectPath, `{"key":"FIRST","name":"Other"}`)
	ada.want(201, "POST", projectPath, `{"key":"DEMO","name":"Another"}`)
	ada.want(200, "PUT", projectPath+"/DEMO", `{"key":"MOVED"}`)

	for path, body := range map[string]string{restorePath(id): `{}`, projectPath + "/" + id + "/restore": ``} {
		refused := ada.want(400, "POST", path, body)
		equal(t, "the field", refused.at("errors", "projectKey"), "Another project uses this key.")
	}
	ada.want(400, "POST", restorePath(id), `{"key":"MOVED"}`)
	got := ada.want(200, "POST", restorePath(id), `{"key":"NEW"}`)
	equal(t, "lost", fmt.Sprint(got.at("lostKeys")), "[DEMO FIRST]")
	equal(t, "number", mei.want(200, "GET", issuePath+"/NEW-1", "").at("key"), "NEW-1")
	equal(t, "free former key", mei.want(200, "GET", issuePath+"/SECOND-1", "").at("key"), "NEW-1")
	mei.want(404, "GET", issuePath+"/DEMO-1", "")
	equal(t, "former key of another", ada.want(200, "GET", projectPath+"/DEMO", "").at("key"), "MOVED")

	// Two projects in the trash with the same key need the ID.
	ada.want(204, "DELETE", projectPath+"/NEW", "")
	ada.want(201, "POST", projectPath, `{"key":"NEW","name":"Twin"}`)
	ada.want(204, "DELETE", projectPath+"/NEW", "")
	ada.want(409, "POST", projectPath+"/NEW/restore", "")
	ada.want(200, "POST", restorePath(id), `{}`)
	ada.want(400, "POST", projectPath+"/NEW/restore", "") // only the twin is left, and the key is taken
	equal(t, "twin", ada.want(200, "POST", restorePath("NEW"), `{"key":"TWIN"}`).at("key"), "TWIN")
}

func TestTrashKeepsChoices(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	field := addField(ada, "select")
	options := fieldPath + "/" + field + "/context/" + strings.TrimPrefix(field, "customfield_") + "/option"
	red := ada.want(200, "POST", options, `{"options":[{"value":"Red"}]}`).at("options", 0, "id").(string)
	mei.want(201, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"One","`+field+`":{"id":"`+red+`"}}}`)
	ada.want(400, "DELETE", options+"/"+red, "")
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	equal(t, "projects with the choice", ada.want(409, "DELETE", options+"/"+red, "").at("errors", "trash"), "DEMO")
	mei.want(403, "DELETE", options+"/"+red, "")
	ada.want(200, "POST", restorePath(s.trashed("DEMO")), `{}`)
	equal(t, "value", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", field, "value"), "Red")
}

// A free key that wasn't wanted any more still leads to the project.
func TestRestoreWithAnotherKey(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	ada.want(200, "POST", restorePath(s.trashed("DEMO")), `{"key":"SHOP"}`)
	equal(t, "old link", ada.want(200, "GET", projectPath+"/DEMO", "").at("key"), "SHOP")
}

func TestRestoreFitsTheWorkflow(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	for _, summary := range []string{"Done", "Waiting", "To do"} {
		mei.want(201, "POST", issuePath, newIssueBody(summary))
	}
	mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveTo("3"))
	mei.want(204, "POST", backlogPath(t, mei), `{"issues":["DEMO-2"]}`)
	id := ada.want(200, "GET", projectFlow, "").at("workflowId").(string)
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	ada.want(200, "POST", flows+"/update", `{"workflows":[{"id":"`+id+`","version":{"versionNumber":1},
 "statuses":[{"statusReference":"1"},{"statusReference":"2"}],
 "transitions":[{"id":"9","name":"Begin","type":"INITIAL","toStatusReference":"2"},{"id":"1","name":"Back","type":"GLOBAL","toStatusReference":"1"}]}]}`)
	refused := ada.want(409, "DELETE", restPath+"/statuses?id=3", "")
	equal(t, "projects with the status", refused.at("errors", "trash"), "DEMO")
	ada.want(204, "PUT", restPath+"/statuses", `{"statuses":[{"id":"1","name":"To Do","statusCategory":"IN_PROGRESS"}]}`)

	got := ada.want(200, "POST", restorePath(s.trashed("DEMO")), `{}`)
	equal(t, "statuses", fmt.Sprint(got.at("statuses")), "[map[from:Done issues:1 to:In Progress]]")
	equal(t, "left the backlog", got.at("leftBacklog"), 1.0)
	equal(t, "status", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "status", "id"), "2")
	equal(t, "place", mei.want(200, "GET", issuePath+"/DEMO-2", "").at("properties", "inBacklog"), false)
	log := mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "")
	equal(t, "history", log.at("values", 1, "items", 0, "toString"), "In Progress")
	equal(t, "author", log.at("values", 1, "author", "accountId"), s.ada)
	equal(t, "untouched", mei.want(200, "GET", issuePath+"/DEMO-3/changelog", "").at("total"), 0.0)
	ada.want(204, "DELETE", restPath+"/statuses?id=3", "") // nothing has it now
}

// What a project in the trash uses stays, so that restoring it never gives
// anyone more access than before.
func TestTrashKeepsSchemes(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	scheme, level := secureDemo(ada, `{"name":"Secret","members":[]},{"name":"Unused","members":[]}`)
	mei.want(201, "POST", issuePath, newIssueBody("Hidden"))
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"security":{"id":"`+level+`"}}}`)
	mei.want(404, "GET", issuePath+"/DEMO-1", "")
	permissions := fmt.Sprintf("%.0f", ada.want(201, "POST", restPath+"/permissionscheme", `{"name":"Strict","permissions":[`+grant("BROWSE_PROJECTS", "projectRole", "2")+`]}`).at("id"))
	ada.want(200, "PUT", projectPath+"/DEMO/permissionscheme", `{"id":`+permissions+`}`)
	flow := ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Shipping",`+graph+`}]}`).at("workflows", 0, "id").(string)
	ada.want(204, "PUT", projectFlow, `{"workflowId":"`+flow+`"}`)
	ada.want(204, "DELETE", projectPath+"/DEMO", "")

	for _, path := range []string{securityPath + "/" + scheme, restPath + "/permissionscheme/" + permissions, restPath + "/workflow/" + flow} {
		equal(t, path, ada.want(409, "DELETE", path, "").at("errors", "trash"), "DEMO")
	}
	levels := func(id string) string {
		return `{"schemeId":` + scheme + `,"version":1,"levels":[{"id":"` + id + `"}]}`
	}
	unused := ada.want(200, "GET", securityPath+"/"+scheme, "").at("levels", 1, "id").(string)
	equal(t, "level", ada.want(409, "PUT", saveSecurity, levels(unused)).at("errors", "trash"), "DEMO")
	ada.want(204, "PUT", saveSecurity, levels(level))

	ada.want(200, "POST", restorePath(s.trashed("DEMO")), `{}`)
	mei.want(200, "GET", projectPath+"/DEMO", "")
	mei.want(404, "GET", issuePath+"/DEMO-1", "")
	mei.want(403, "POST", issuePath, newIssueBody("Read only"))

	// Without the project in the trash, all of them can go.
	ada.want(204, "DELETE", projectPath+"/DEMO?enableUndo=false", "")
	for _, path := range []string{securityPath + "/" + scheme, restPath + "/permissionscheme/" + permissions, restPath + "/workflow/" + flow} {
		ada.want(204, "DELETE", path, "")
	}
}

func TestUnfinishedImportStaysInTrash(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	record := func(state string) {
		s.exec(`INSERT INTO jira_imports (site, jira_id, project_id, state, started_by, workflow_id, permission_scheme_id)
			SELECT 'example.org', '1', id, $1, $2, workflow_id, permission_scheme_id FROM projects WHERE id IN (SELECT visible_projects($2))`, state, s.ada)
	}
	record("done")
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	id := s.trashed("DEMO")
	ada.want(200, "POST", restorePath(id), `{}`)

	record("running")
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	if ada.want(409, "POST", restorePath(id), `{}`).at("errors", "import") == nil {
		t.Error("no reason")
	}
	ada.want(409, "POST", projectPath+"/"+id+"/restore", "")
	mei.want(404, "GET", projectPath+"/"+id, "")
	ada.want(204, "DELETE", projectPath+"/"+id+"?enableUndo=false", "")
}

func TestRestoreAtTheSameTime(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	id := s.trashed("DEMO")
	const tries = 4
	codes := make(chan int, 2*tries)
	for range tries {
		go func() { code, _ := ada.send("POST", restorePath(id), `{}`); codes <- code }()
		go func() {
			code, _ := ada.send("POST", projectPath, `{"key":"DEMO","name":"Rival"}`)
			codes <- code
		}()
	}
	won := 0
	for range 2 * tries {
		switch code := <-codes; code {
		case 200, 201:
			won++
		case 400, 404:
		default:
			t.Errorf("status %d", code)
		}
	}
	equal(t, "projects with the key", won, 1)
}

func TestTrashSearch(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada := s.signIn("ada@example.com")
	for _, key := range []string{"BB", "AA", "CC"} {
		ada.want(201, "POST", projectPath, `{"key":"`+key+`","name":"Shop `+key+`"}`)
	}
	for _, key := range []string{"BB", "AA"} {
		ada.want(204, "DELETE", projectPath+"/"+key, "")
	}
	for query, want := range map[string]string{
		"": "AA BB", "&orderBy=deletedDate": "BB AA", "&orderBy=-deletedDate": "AA BB",
		"&query=bb": "BB", "&query=" + url.QueryEscape("shop cc"): "", "&startAt=1&maxResults=1": "BB",
	} {
		page := ada.want(200, "GET", projectPath+"/search?status=deleted"+query, "")
		var keys []string
		for i := range page.at("values").([]any) {
			keys = append(keys, page.at("values", i, "key").(string))
		}
		equal(t, query, strings.Join(keys, " "), want)
	}
	// Projects from before the server kept who deleted them.
	s.exec("UPDATE projects SET deleted_by = NULL")
	equal(t, "unknown", ada.want(200, "GET", trashPath, "").at("values", 0, "deletedBy"), nil)
}
