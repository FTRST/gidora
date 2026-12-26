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

func TestCustomRoles(t *testing.T) {
	s, ada, mei, noam, noamID := newIssueSite(t)
	const roles = "/rest/api/3/role"
	const member = "/rest/gidora/1/project/DEMO/member"
	const project = "/rest/api/3/project/DEMO/role/"
	const search = "/rest/api/3/project/search?action="
	const people = "/rest/api/3/user/assignable/search?project=DEMO&accountId="
	const create = `{"name":" Review ","description":"Triage"}`
	mei.want(403, "POST", roles, create)
	ada.want(400, "POST", roles, `{"name":"  "}`)
	role := ada.want(200, "POST", roles, create)
	id := fmt.Sprint(role.at("id"))
	path := roles + "/" + id
	grants := "/rest/gidora/1/role/" + id + "/permissions"
	equal(t, "name", role.at("name"), "Review")
	equal(t, "description", ada.want(200, "GET", path, "").at("description"), "Triage")
	equal(t, "duplicate name", ada.want(409, "PUT", grants, `{"version":1,"name":"member","permissions":["BROWSE_PROJECTS"]}`).at("errors", "name"), "Another role uses this name.")
	ada.want(409, "POST", roles, `{"name":"review"}`)
	noam.want(404, "GET", project+id, "")
	noam.want(404, "POST", project+id, `{"user":["`+noamID+`"]}`)
	mei.want(403, "GET", path, "")
	mei.want(403, "GET", grants, "")
	mei.want(403, "DELETE", path, "")
	ada.want(200, "POST", project+id, `{"user":["`+s.mei+`"]}`)
	mei.want(403, "POST", issuePath, newIssueBody("Denied"))
	equal(t, "count", ada.want(200, "GET", grants, "").at("members"), float64(1))
	for _, keys := range []string{
		`"EDIT_ISSUES"`, `"BROWSE_PROJECTS","UNKNOWN"`, `"BROWSE_PROJECTS","ADMINISTER"`,
		`"BROWSE_PROJECTS","CREATE_PROJECT"`, `"BROWSE_PROJECTS","USER_PICKER"`,
		`"BROWSE_PROJECTS","MODIFY_REPORTER"`, `"BROWSE_PROJECTS","BROWSE_PROJECTS"`,
	} {
		ada.want(400, "PUT", grants, `{"version":1,"permissions":[`+keys+`]}`)
	}
	const update = `{"version":1,"permissions":["BROWSE_PROJECTS","CREATE_ISSUES","ASSIGNABLE_USER"],"default":true}`
	mei.want(403, "PUT", grants, update)
	ada.want(200, "PUT", grants, update)
	ada.want(409, "PUT", grants, update)
	mei.want(201, "POST", issuePath, newIssueBody("Allowed"))
	me := mei.want(200, "GET", minePath+"?projectKey=DEMO", "")
	equal(t, "create grant", me.at("permissions", "CREATE_ISSUES", "havePermission"), true)
	equal(t, "edit grant", me.at("permissions", "EDIT_ISSUES", "havePermission"), false)
	ada.want(204, "PUT", issuePath+"/DEMO-1/assignee", `{"accountId":"`+s.mei+`"}`)
	mei.want(403, "PUT", issuePath+"/DEMO-1/assignee", `{"accountId":null}`)
	mei.want(403, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Denied"}}`)
	equal(t, "create", mei.want(200, "GET", search+"create", "").at("total"), float64(1))
	equal(t, "edit", mei.want(200, "GET", search+"edit", "").at("total"), float64(0))
	equal(t, "assignable", ada.want(200, "GET", people+s.mei, "").at(0, "accountId"), s.mei)
	ada.want(204, "PUT", member+"/"+s.ada, "")
	ada.want(204, "PUT", member+"/"+noamID, "")
	equal(t, "default", noam.want(200, "GET", member+"?mine=true", "").at(0, "role"), "Review")
	ada.want(409, "DELETE", path+"?swap=3", "")
	ada.want(200, "PUT", "/rest/gidora/1/role/3/permissions", `{"version":1,"permissions":["BROWSE_PROJECTS"],"default":true}`)
	got := ada.want(200, "POST", path, `{"name":"Reviewers"}`)
	equal(t, "preserved", got.at("description"), "Triage")
	ada.want(409, "DELETE", path, "")
	ada.want(400, "DELETE", path+"?swap="+id, "")
	ada.want(204, "DELETE", path+"?swap=3", "")
	ada.want(404, "GET", path, "")
	equal(t, "swap", len(ada.want(200, "GET", project+"3", "").at("actors").([]any)), 2)
	equal(t, "revoked", len(ada.want(200, "GET", people+s.mei, "").body.([]any)), 0)
	mei.want(403, "POST", issuePath, newIssueBody("Denied"))
}

func TestProtectedRole(t *testing.T) {
	s, ada, mei, _, _ := newIssueSite(t)
	const role = "/rest/api/3/role/1"
	ada.want(409, "DELETE", role+"?swap=2", "")
	ada.want(409, "DELETE", "/rest/api/3/role/2", "")
	ada.want(400, "PUT", "/rest/gidora/1/role/1/permissions", `{"version":1,"permissions":["BROWSE_PROJECTS"]}`)
	ada.want(200, "PUT", role, `{"name":"Lead"}`)
	ada.want(400, "PUT", "/rest/gidora/1/project/DEMO/member/"+s.ada+"?role=Member", "")
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"leadAccountId":"`+s.mei+`"}`)
	equal(t, "promoted", mei.want(200, "GET", "/rest/gidora/1/project/DEMO/member?mine=true", "").at(0, "role"), "Lead")
	mei.want(403, "POST", role, `{"name":"Other"}`)
}

func TestIndependentCommentGrants(t *testing.T) {
	_, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	const path = issuePath + "/DEMO-1/comment"
	mine := path + "/" + addComment(mei, "DEMO-1", "Mine")
	theirs := path + "/" + addComment(ada, "DEMO-1", "Theirs")
	const grants = "/rest/gidora/1/role/2/permissions"
	ada.want(200, "PUT", grants, `{"version":1,"permissions":["BROWSE_PROJECTS","DELETE_ALL_COMMENTS"]}`)
	mei.want(403, "POST", path, commentBody("Denied"))
	mei.want(204, "DELETE", mine, "")
	mei.want(204, "DELETE", theirs, "")
}

func TestRoleEditors(t *testing.T) {
	_, ada, _, _, _ := newIssueSite(t)
	const path = "/rest/gidora/1/role/3/permissions"
	const body = `{"version":1,"permissions":["BROWSE_PROJECTS","ADD_COMMENTS"]}`
	results := make(chan int, 2)
	for range 2 {
		go func() {
			status, err := ada.send("PUT", path, body)
			if err != nil {
				t.Error(err)
			}
			results <- status
		}()
	}
	a, b := <-results, <-results
	if min(a, b) != 200 || max(a, b) != 409 {
		t.Fatalf("saves returned %d and %d", a, b)
	}
	equal(t, "version", ada.want(200, "GET", path, "").at("version"), float64(2))
}

func TestRoleUpgrade(t *testing.T) {
	ctx := t.Context()
	db, err := pgx.Connect(ctx, storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	run := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob("../store/migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(file, "_custom_roles.sql") {
			run(string(sql))
			continue
		}
		run(`INSERT INTO users (account_id,email,display_name,password_hash,administrator) VALUES
	('ada','ada@example.com','Ada Bello','',true), ('mei','mei@example.com','Mei Tanaka','',false),
	('noam','noam@example.com','Noam Levy','',false);
	INSERT INTO projects (key,name,lead_account_id) VALUES ('DEMO','Demo','ada');
	INSERT INTO project_members (project_id,account_id,role)
	SELECT p.id,u.account_id,CASE u.account_id WHEN 'ada' THEN 'Administrator' WHEN 'mei' THEN 'Member' ELSE 'Viewer' END
	FROM projects p CROSS JOIN users u WHERE p.id IN (SELECT visible_projects('ada'));
	INSERT INTO issues (project_id,number,type_id,status_id,priority_id,summary,reporter_account_id,rank)
	SELECT p.id,1,1,st.id,3,'Old','ada',1 FROM projects p CROSS JOIN
	(SELECT id FROM statuses ORDER BY position LIMIT 1) st WHERE p.id IN (SELECT visible_projects('ada'))`)
		run(string(sql))
		var got string
		err = db.QueryRow(ctx, `SELECT string_agg(concat(m.account_id, m.role_id), ',' ORDER BY m.account_id)
	FROM project_members m JOIN issues i USING(project_id)
	WHERE i.summary='Old' AND m.project_id IN (SELECT visible_projects($1))`, "ada").Scan(&got)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "upgraded memberships", got, "ada1,mei2,noam3")
		return
	}
	t.Fatal("missing custom roles migration")
}

func TestRoleReplacementAndReset(t *testing.T) {
	s, ada, mei, _, _ := newIssueSite(t)
	const roles = "/rest/api/3/role/"
	const grants = "/rest/gidora/1/role/2/permissions"
	const member = "/rest/gidora/1/project/DEMO/member"
	ada.want(400, "PUT", grants, `{"permissions":["BROWSE_PROJECTS"]}`)
	ada.want(400, "PUT", grants, `{"version":1,"permissions":["BROWSE_PROJECTS"],"default":false}`)
	ada.want(200, "PUT", roles+"2", `{"name":"Team"}`)
	ada.want(409, "PUT", grants, `{"version":1,"permissions":["BROWSE_PROJECTS"]}`)
	ada.want(200, "POST", "/rest/api/3/role", `{"name":"Member"}`)
	ada.want(204, "PUT", member+"/"+s.mei, "")
	equal(t, "unchanged membership", mei.want(200, "GET", member+"?mine=true", "").at(0, "role"), "Team")
	ada.want(200, "PUT", "/rest/gidora/1/role/3/permissions", `{"version":1,"default":true,"permissions":["BROWSE_PROJECTS"]}`)
	ada.want(404, "DELETE", roles+"2?swap=999", "")
	ada.want(400, "DELETE", roles+"2?swap=1&swap=3", "")
	ada.want(204, "DELETE", roles+"2?swap=3", "")
	mei.want(403, "POST", issuePath, newIssueBody("Read only"))
	if _, err := s.db.Exec(t.Context(), "TRUNCATE users RESTART IDENTITY CASCADE"); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := s.db.QueryRow(t.Context(), "SELECT name FROM roles WHERE id = default_role()").Scan(&name); err != nil {
		t.Fatal(err)
	}
	equal(t, "default after demo reset", name, "Viewer")
}

func TestRoleSwapDuringAddition(t *testing.T) {
	_, ada, _, noam, id := newIssueSite(t)
	added := make(chan int, 1)
	go func() {
		status, err := ada.send("POST", "/rest/api/3/project/DEMO/role/3", `{"user":["`+id+`"]}`)
		if err != nil {
			t.Error(err)
		}
		added <- status
	}()
	ada.want(204, "DELETE", "/rest/api/3/role/3?swap=2", "")
	const mine = "/rest/gidora/1/project/DEMO/member?mine=true"
	switch status := <-added; status {
	case 200:
		equal(t, "replacement", noam.want(200, "GET", mine, "").at(0, "role"), "Member")
	case 404:
		noam.want(404, "GET", mine, "")
	default:
		t.Fatalf("adding a member returned %d", status)
	}
}

func TestRoleInTrashedProject(t *testing.T) {
	s, ada, _, _, _ := newIssueSite(t)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+s.mei+"?role=Viewer", "")
	ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	got := ada.want(200, "GET", "/rest/gidora/1/role/3/permissions", "")
	equal(t, "live memberships", got.at("members"), float64(0))
	ada.want(204, "DELETE", "/rest/api/3/role/3", "")
}
