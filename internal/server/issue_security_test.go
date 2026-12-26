package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

const securityPath = "/rest/api/3/issuesecurityschemes"
const saveSecurity = "/rest/gidora/1/security"
const securityProject = "/rest/api/3/project/DEMO/securitylevel"

func secureDemo(c *client, levels string) (string, string) {
	c.site.t.Helper()
	id := c.want(201, "POST", securityPath, `{"name":"Private","levels":[`+levels+`]}`).at("id").(string)
	c.want(204, "PUT", saveSecurity, `{"project":"DEMO","schemeId":`+id+`,"previous":0,"version":0}`)
	return id, c.want(200, "GET", securityPath+"/"+id, "").at("levels", 0, "id").(string)
}

func TestIssueSecurity(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	smtp, emails := withMail(s)
	id, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+noamID+`"}]}`)
	const one = issuePath + "/DEMO-1"
	issue := mei.want(201, "POST", issuePath, newIssueBody("Hidden")).at("id").(string)
	comment := addComment(ada, "DEMO-1", "Private")
	event := mei.want(200, "GET", inbox, "").at("values", 0, "id").(string)
	file := ada.want(200, "POST", filesPath, form("a.txt", "text/plain", "a")).at(0, "id").(string)
	set := `{"fields":{"security":{"id":"` + level + `"},"labels":["secret"]}}`
	mei.want(403, "PUT", one, set)
	ada.want(204, "PUT", one, set)
	ada.want(204, "PUT", one, `{"fields":{"reporter":{"accountId":"`+noamID+`"}}}`)
	noam.want(404, "GET", one, "")
	noam.want(404, "GET", securityProject, "")
	mei.want(403, "POST", securityPath, `{"name":"Mine"}`)
	mei.want(404, "GET", securityPath+"/"+id, "")
	ada.want(409, "DELETE", securityPath+"/"+id, "")
	ada.want(400, "PUT", one+"/assignee", `{"accountId":"`+s.mei+`"}`)
	check := func(visible bool) {
		want, bad, n := 404, 400, 0
		if visible {
			want, bad, n = 200, 200, 1
		}
		for _, path := range []string{
			one, issuePath + "/" + issue, one + "/editmeta", one + "/comment/" + comment,
			one + "/comment", one + "/changelog", one + "/watchers", one + "/transitions",
			filePath + file, minePath + "?issueKey=DEMO-1", "/rest/api/3/securitylevel/" + level,
			"/rest/api/3/user/assignable/search?issueKey=DEMO-1",
			"/rest/api/3/user/viewissue/search?issueKey=DEMO-1",
		} {
			mei.want(want, "GET", path, "")
		}
		for _, q := range []string{`reporter = "Noam Levy"`, "key=DEMO-1", "level=Secret", "level in (" + level + ")", "level != Secret", "level not in (Secret)"} {
			mei.want(bad, "POST", searchPath, searchBody(q))
		}
		res, data := mei.download(file, "")
		equal(t, "content", res.StatusCode, want)
		if visible {
			equal(t, "bytes", data, "a")
		}
		unread(mei, n)
		equal(t, "inbox", len(mei.want(200, "GET", inbox, "").at("values").([]any)), n)
		equal(t, "watchers", ada.want(200, "GET", watchersPath, "").at("watchCount"), float64(1+n))
		for _, path := range []string{"/rest/api/3/user/assignable/search", "/rest/api/3/user/viewissue/search"} {
			people := ada.want(200, "GET", path+"?issueKey=DEMO-1&accountId="+s.mei, "")
			equal(t, path, len(people.at().([]any)), n)
		}
		board := mei.planner()
		for path, key := range map[string]string{board.cards: "issues", searchPath + "?jql=project%3DDEMO": "issues", "/rest/api/3/label": "values", securityProject: "levels"} {
			equal(t, path, len(mei.want(200, "GET", path, "").at(key).([]any)), n)
		}
		equal(t, "count", mei.want(200, "POST", "/rest/api/3/search/approximate-count", `{"jql":"project=DEMO"}`).at("count"), float64(n))
		equal(t, "bulk", len(mei.want(200, "POST", permissionsPath+"/check", `{"projectPermissions":[{"permissions":["BROWSE_PROJECTS"],"issues":[`+issue+`]}]}`).at("projectPermissions").([]any)), n)
	}
	check(false)
	for field, value := range map[string]string{"level": "Secret", "reporter": `"Noam Levy"`, "key": "DEMO-1"} {
		hidden := mei.want(400, "POST", searchPath, searchBody(field+" = "+value))
		absent := mei.want(400, "POST", searchPath, searchBody(field+" = missing"))
		equal(t, field, hidden.at("errorMessages", 0), absent.at("errorMessages", 0))
	}
	equal(t, "queued email after revocation", deliver(s, emails, smtp), 0)
	mei.want(404, "PUT", inbox+"/"+event, `{"read":true}`)
	mei.want(404, "POST", inbox+"/read", `{"through":"`+event+`"}`)
	mei.want(404, "POST", one+"/comment", commentBody("Denied"))
	mei.want(404, "POST", filesPath, form("b.txt", "text/plain", "b"))
	mei.want(404, "DELETE", filePath+file, "")
	addComment(ada, "DEMO-1", "Still private")
	mei.want(404, "PUT", one, `{"fields":{"summary":"mine"}}`)
	mei.want(404, "DELETE", one, "")
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"leadAccountId":"`+s.mei+`"}`)
	check(false)
	body := `{"schemeId":` + id + `,"version":1,"levels":[{"id":"` + level + `","name":"Secret","members":[{"type":"projectLead"}]}]}`
	ada.want(204, "PUT", saveSecurity, body)
	ada.want(409, "PUT", saveSecurity, body)
	check(true)
	equal(t, "notification level", mei.want(200, "GET", inbox, "").at("values", 0, "securityLevel"), "Secret")
	addComment(ada, "DEMO-1", "Visible")
	equal(t, "email after gaining access", deliver(s, emails, smtp), 1)
	mei.want(204, "PUT", one, `{"fields":{"security":null}}`)
	mei.want(400, "PUT", one, `{"fields":{"security":{"id":"9999"}}}`)
	equal(t, "empty", ada.want(200, "POST", "/rest/api/3/search/approximate-count", `{"jql":"level is empty"}`).at("count"), 1.0)
}

func TestSecurityDefaultAndLoss(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	id, level := secureDemo(ada, `{"name":"Assigned","isDefault":true,"members":[{"type":"assignee"}]}`)
	ada.want(409, "PUT", saveSecurity, `{"version":1,"schemeId":`+id+`,"levels":[]}`)
	meta := ada.want(200, "GET", issuePath+"/createmeta/DEMO/issuetypes/1", "")
	fields := meta.at("fields").([]any)
	equal(t, "default metadata", meta.at("fields", len(fields)-1, "defaultValue", "id"), level)
	mei.want(400, "POST", issuePath, newIssueBody("No access"))
	mei.want(201, "POST", issuePath, strings.Replace(newIssueBody("Mine"), `"summary"`, `"assignee":{"accountId":"`+s.mei+`"},"summary"`, 1))
	const one = issuePath + "/DEMO-1"
	equal(t, "default", mei.want(200, "GET", one, "").at("fields", "security", "id"), level)
	mei.want(204, "PUT", one+"?returnIssue=true", `{"fields":{"assignee":{"accountId":"`+s.ada+`"}}}`)
	mei.want(404, "GET", one, "")
	ada.want(200, "GET", one, "")
	change := fmt.Sprintf(`{"project":"DEMO","previous":%s,"schemeId":0,"version":1`, id)
	ada.want(409, "PUT", saveSecurity, change+"}")
	ada.want(204, "PUT", saveSecurity, change+`,"mapping":{"`+level+`":"none"}}`)
	mei.want(200, "GET", one, "")
	ada.want(204, "DELETE", securityPath+"/"+id, "")
}

func TestSecurityInSprint(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	_, level := secureDemo(ada, `{"name":"Private"}`)
	ada.issues(3)
	ada.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"security":{"id":"`+level+`"}}}`)
	p := ada.planner()
	sprint := p.create("Week")
	p.add(sprint, "DEMO-1", "DEMO-2", "DEMO-3")
	p.start(sprint)
	for _, anchor := range []string{"DEMO-2", "DEMO-1"} {
		status := 204
		if anchor == "DEMO-2" {
			status = 404
		}
		mei.want(status, "PUT", "/rest/agile/1.0/issue/rank", `{"issues":["DEMO-3"],"rankAfterIssue":"`+anchor+`"}`)
	}
	own := "/rest/gidora/1/sprint/" + sprint
	equal(t, "visible", mei.want(200, "GET", own+"/counts", "").at("unfinished"), 2.0)
	mei.want(204, "POST", own+"/complete", `{"finished":0,"unfinished":2}`)
	equal(t, "visible backlog", len(mei.want(200, "GET", p.backlog, "").at("issues").([]any)), 2)
	equal(t, "all", len(ada.want(200, "GET", p.backlog, "").at("issues").([]any)), 3)
}

func TestSecurityMembers(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	group := ada.want(201, "POST", groupPath, `{"name":"Support"}`).at("groupId").(string)
	ada.want(201, "POST", groupUsers+group, person(s.mei))
	give(ada, "SET_ISSUE_SECURITY", "user", s.mei)
	mei.want(201, "POST", issuePath, newIssueBody("Mine"))
	mei.want(204, "PUT", watchedIssue+"/assignee", person(s.mei))
	id, level := secureDemo(ada, `{"name":"Private"},{"name":"Open","members":[{"type":"reporter"}]}`)
	set := `{"fields":{"security":{"id":"` + level + `"}}}`
	equal(t, "no private choice", mei.want(200, "GET", watchedIssue+"/editmeta", "").at("fields", "security", "allowedValues", 0, "name"), "Open")
	mei.want(400, "PUT", watchedIssue, set)
	other := ada.want(200, "GET", securityPath+"/"+id, "").at("levels", 1, "id").(string)
	for n, holder := range []string{
		`{"type":"user","value":"` + s.mei + `"}`, `{"type":"projectRole","value":"2"}`,
		`{"type":"reporter"}`, `{"type":"assignee"}`, `{"type":"group","value":"` + group + `"}`,
	} {
		ada.want(204, "PUT", saveSecurity, fmt.Sprintf(`{"schemeId":%s,"version":%d,"levels":[{"id":"%s","members":[%s]},{"id":"%s"}]}`, id, n+1, level, holder, other))
		if n == 0 {
			mei.want(204, "PUT", watchedIssue, set)
		}
		equal(t, holder, mei.want(200, "GET", watchedIssue, "").at("fields", "security", "id"), level)
	}
	ada.want(200, "DELETE", groupPath+"?groupId="+group, "")
	mei.want(404, "GET", watchedIssue, "")
	version := ada.want(200, "GET", securityPath+"/"+id, "").at("version")
	remove := fmt.Sprintf(`{"schemeId":%s,"version":%v,"levels":[{"id":"%s"}]`, id, version, other)
	ada.want(409, "PUT", saveSecurity, remove+"}")
	ada.want(400, "PUT", saveSecurity, remove+`,"mapping":{"`+level+`":"`+level+`"}}`)
	mei.want(404, "GET", watchedIssue, "")
	ada.want(204, "PUT", saveSecurity, remove+`,"mapping":{"`+level+`":"`+other+`"}}`)
	equal(t, "mapped", mei.want(200, "GET", watchedIssue, "").at("fields", "security", "id"), other)
}

func TestSecurityRevokedDuringEdit(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	_, level := secureDemo(ada, `{"name":"Mine","isDefault":true,"members":[{"type":"reporter"}]}`)
	mei.want(201, "POST", issuePath, newIssueBody("Mine"))
	ctx := t.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, "SELECT FROM security_schemes FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "DELETE FROM security_members WHERE level_id::text=$1", level); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		status, err := mei.send("PUT", watchedIssue, `{"fields":{"summary":"Late"}}`)
		if err != nil {
			t.Error(err)
		}
		done <- status
	}()
	for waiting := false; !waiting; {
		select {
		case code := <-done:
			t.Fatalf("edit did not wait, got %d", code)
		default:
		}
		if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock')`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	equal(t, "revoked", <-done, 404)
	equal(t, "unchanged", ada.want(200, "GET", watchedIssue, "").at("fields", "summary"), "Mine")
}

func TestIssueSecurityUpgrade(t *testing.T) {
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
		upgrade := strings.HasSuffix(file, "_issue_security.sql")
		if upgrade {
			_, err = db.Exec(ctx, `INSERT INTO users (account_id,email,display_name,password_hash,administrator) VALUES ('ada','ada@example.com','Ada Bello','',true);
			INSERT INTO projects (key,name,lead_account_id) VALUES ('ONE','One','ada');
			INSERT INTO issues (project_id,number,type_id,status_id,priority_id,summary,reporter_account_id,rank)
			SELECT p.id,1,1,st.id,3,'Old','ada',1 FROM projects p CROSS JOIN (SELECT id FROM statuses ORDER BY position LIMIT 1) st
			WHERE p.id IN (SELECT visible_projects('ada'))`)
			if err != nil {
				t.Fatal(err)
			}
		}
		if _, err = db.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
		if upgrade {
			var open bool
			err = db.QueryRow(ctx, `SELECT i.level_id IS NULL AND p.security_scheme_id IS NULL AND
				(SELECT array_agg(role_id) FROM permission_grants WHERE permission='SET_ISSUE_SECURITY') = ARRAY[1::bigint]
				FROM issues i JOIN projects p ON i.project_id=p.id WHERE p.id IN (SELECT visible_projects('ada'))`).Scan(&open)
			if err != nil || !open {
				t.Fatalf("upgrade %v, %v", open, err)
			}
			return
		}
	}
	t.Fatal("missing issue security migration")
}

func TestSecuritySwitch(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	old, level := secureDemo(ada, `{"name":"Private","isDefault":true}`)
	ada.issues(1)
	next := ada.want(201, "POST", securityPath, `{"name":"Team","levels":[{"name":"Team","members":[{"type":"projectRole","parameter":"2"}]}]}`).at("id").(string)
	target := ada.want(200, "GET", securityPath+"/"+next, "").at("levels", 0, "id").(string)
	move := fmt.Sprintf(`{"project":"DEMO","previous":%s,"schemeId":%s,"version":1,"mapping":{"%s":"%s"}`, old, next, level, target)
	ada.want(409, "PUT", saveSecurity, move+`,"targetVersion":2}`)
	mei.want(404, "GET", watchedIssue, "")
	ada.want(204, "PUT", saveSecurity, move+`,"targetVersion":1}`)
	ada.want(409, "PUT", saveSecurity, move+"}")
	equal(t, "new level", mei.want(200, "GET", watchedIssue, "").at("fields", "security", "id"), target)
	equal(t, "history", ada.want(200, "GET", watchedIssue+"/changelog", "").at("values", 0, "items", 0, "field"), "security")
}
