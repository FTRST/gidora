package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

const (
	schemesPath   = "/rest/api/3/permissionscheme"
	defaultScheme = schemesPath + "/1"
	demoScheme    = "/rest/api/3/project/DEMO/permissionscheme"
	demoAccess    = "/rest/gidora/1/project/DEMO/access?accountId="
)

// grant is the JSON of a grant. value is empty for the lead, reporter and assignee.
func grant(permission, holder, value string) string {
	if value != "" {
		value = `,"value":"` + value + `"`
	}
	return `{"permission":"` + permission + `","holder":{"type":"` + holder + `"` + value + `}}`
}

// give adds a grant to the default scheme and returns its address.
func give(ada *client, permission, holder, value string) string {
	ada.site.t.Helper()
	return defaultScheme + "/permission/" + fmt.Sprint(int64(ada.want(201, "POST", defaultScheme+"/permission", grant(permission, holder, value)).at("id").(float64)))
}

// allow makes the default scheme grant the role exactly these permissions.
func allow(ada *client, role string, permissions ...string) {
	t := ada.site.t
	t.Helper()
	scheme := ada.want(200, "GET", defaultScheme+"?expand=permissions", "")
	var grants []string
	for _, g := range scheme.at("permissions").([]any) {
		holder := g.(map[string]any)["holder"].(map[string]any)
		if holder["type"] == "projectRole" && holder["value"] == role {
			continue
		}
		data, err := json.Marshal(g)
		if err != nil {
			t.Fatal(err)
		}
		grants = append(grants, string(data))
	}
	for _, p := range permissions {
		grants = append(grants, grant(p, "projectRole", role))
	}
	ada.want(200, "PUT", defaultScheme, fmt.Sprintf(`{"name":"Default","version":%v,"permissions":[%s]}`, scheme.at("version"), strings.Join(grants, ",")))
}

// wantPermission checks that what is reported for an issue agrees everywhere.
func wantPermission(t *testing.T, c *client, issue, id, permission string, granted bool) {
	t.Helper()
	mine := c.want(200, "GET", minePath+"?permissions="+permission+"&issueKey="+issue, "")
	equal(t, issue+" "+permission, mine.at("permissions", permission, "havePermission"), granted)
	bulk := c.want(200, "POST", permissionsPath+"/check", `{"projectPermissions":[{"permissions":["`+permission+`"],"issues":[`+id+`]}]}`)
	equal(t, issue+" "+permission+" in bulk", len(bulk.at("projectPermissions").([]any)) == 1, granted)
}

func TestSchemes(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	list := ada.want(200, "GET", schemesPath, "")
	equal(t, "schemes", list.texts(list.at("permissionSchemes"), "name"), "Default")
	equal(t, "projects", list.at("permissionSchemes", 0, "projects"), 1.0)
	equal(t, "without expand", list.at("permissionSchemes", 0, "permissions"), nil)

	made := ada.want(201, "POST", schemesPath+"?expand=all", `{"name":" Open ","description":"For all","permissions":[`+grant("BROWSE_PROJECTS", "user", s.mei)+`]}`)
	equal(t, "name", made.at("name"), "Open")
	// The Administrator role gets everything, 14 permissions so far or more.
	total := len(made.at("permissions").([]any))
	if total < 15 {
		t.Errorf("%d grants, want the Administrator role to have all permissions", total)
	}
	path := schemesPath + "/" + fmt.Sprint(int64(made.at("id").(float64)))
	mine := made.at("permissions", 0, "id")
	equal(t, "holder", made.at("permissions", 0, "holder", "value"), s.mei)

	// What isn't sent stays. A version is only checked if it's sent.
	changed := ada.want(200, "PUT", path+"?expand=permissions", `{"name":"Open"}`)
	equal(t, "description", changed.at("description"), "For all")
	equal(t, "grants", len(changed.at("permissions").([]any)), total)
	equal(t, "grant ID", changed.at("permissions", 0, "id"), mine)
	equal(t, "version", changed.at("version"), 2.0)
	ada.want(409, "PUT", path, `{"name":"Open","version":1}`)
	equal(t, "taken", ada.want(409, "PUT", path, `{"name":"default"}`).at("errors", "name"), "Another permission scheme uses this name.")
	ada.want(400, "PUT", path, `{"name":" "}`)
	empty := ada.want(200, "PUT", path+"?expand=permissions", `{"name":"Open","permissions":[]}`)
	equal(t, "only the lead's role", len(empty.at("permissions").([]any)), total-1)

	// Single grants.
	made = ada.want(201, "POST", path+"/permission", grant("EDIT_ISSUES", "reporter", ""))
	one := path + "/permission/" + fmt.Sprint(int64(made.at("id").(float64)))
	equal(t, "permission", ada.want(200, "GET", one, "").at("permission"), "EDIT_ISSUES")
	equal(t, "no value", ada.want(200, "GET", one, "").at("holder", "value"), nil)
	ada.want(400, "POST", path+"/permission", grant("EDIT_ISSUES", "reporter", ""))
	equal(t, "counted", ada.want(200, "GET", path, "").at("version"), 4.0)
	ada.want(204, "DELETE", one, "")
	ada.want(400, "DELETE", one, "")
	ada.want(404, "GET", one, "")
	lead := fmt.Sprint(int64(ada.want(200, "GET", path+"/permission", "").at("permissions", 0, "id").(float64)))
	ada.want(400, "DELETE", path+"/permission/"+lead, "")
	ada.want(200, "GET", path+"/permission/"+lead, "")

	// Use and deletion.
	ada.want(409, "DELETE", defaultScheme, "")
	ada.want(404, "PUT", demoScheme, `{"id":999}`)
	equal(t, "assigned", ada.want(200, "PUT", demoScheme, `{"id":`+strings.TrimPrefix(path, schemesPath+"/")+`}`).at("name"), "Open")
	mei.want(404, "GET", "/rest/api/3/project/DEMO", "")
	ada.want(409, "DELETE", path, "")
	ada.want(200, "PUT", demoScheme, `{"id":1}`)
	mei.want(200, "GET", "/rest/api/3/project/DEMO", "")
	ada.want(204, "DELETE", path, "")
	ada.want(404, "GET", path, "")
	ada.want(404, "DELETE", path, "")
}

func TestRefusedGrants(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	ada.want(201, "POST", groupPath, `{"name":"Support"}`)
	for _, bad := range []string{
		grant("UNKNOWN", "projectRole", "2"),
		grant("ADMINISTER", "projectRole", "2"),
		grant("MODIFY_REPORTER", "projectRole", "2"),
		grant("BROWSE_PROJECTS", "anyone", ""),
		grant("BROWSE_PROJECTS", "applicationRole", ""),
		grant("BROWSE_PROJECTS", "userCustomField", "customfield_10001"),
		grant("BROWSE_PROJECTS", "", ""),
		grant("BROWSE_PROJECTS", "projectRole", ""),
		grant("BROWSE_PROJECTS", "projectRole", "999"),
		grant("BROWSE_PROJECTS", "group", "Support"),
		grant("BROWSE_PROJECTS", "user", "nobody"),
		grant("BROWSE_PROJECTS", "projectLead", s.ada),
		grant("BROWSE_PROJECTS", "reporter", ""),
		grant("CREATE_ISSUES", "assignee", ""),
		grant("SCHEDULE_ISSUES", "reporter", ""),
		grant("ASSIGNABLE_USER", "reporter", ""),
		grant("ADMINISTER_PROJECTS", "assignee", ""),
		`{"permission":"BROWSE_PROJECTS"}`,
		`{"holder":{"type":"projectLead"}}`,
		`{"permission":"BROWSE_PROJECTS","holder":{"type":"projectRole","parameter":"2","value":"3"}}`,
	} {
		ada.want(400, "POST", defaultScheme+"/permission", bad)
		ada.want(400, "PUT", defaultScheme, `{"name":"Default","permissions":[`+bad+`]}`)
	}
	twice := grant("EDIT_ISSUES", "reporter", "")
	ada.want(400, "PUT", defaultScheme, `{"name":"Default","permissions":[`+twice+`,`+twice+`]}`)
	equal(t, "unchanged", ada.want(200, "GET", defaultScheme, "").at("version"), 1.0)
	named := ada.want(201, "POST", defaultScheme+"/permission", `{"permission":"BROWSE_PROJECTS","holder":{"type":"group","parameter":"Support"}}`)
	equal(t, "group by name", named.at("holder", "parameter"), "Support")
}

// Seeing a project means having BROWSE_PROJECTS, however it comes.
func TestSeeingByGrant(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	const issue = issuePath + "/DEMO-1"
	const assignable = "/rest/api/3/user/assignable/search?project=DEMO"
	const viewers = "/rest/api/3/user/viewissue/search?issueKey=DEMO-1"
	sees := func(status int) {
		t.Helper()
		noam.want(status, "GET", issue, "")
		noam.want(status, "GET", "/rest/api/3/project/DEMO", "")
		noam.want(status, "GET", minePath+"?projectKey=DEMO", "")
		want := 0
		if status == 200 {
			want = 1
		}
		equal(t, "search", len(noam.want(200, "GET", restPath+"/search/jql?jql=order%20by%20key", "").at("issues").([]any)), want)
		equal(t, "viewer", strings.Contains(fmt.Sprint(ada.want(200, "GET", viewers, "").body), noamID), status == 200)
	}
	sees(404)

	person := give(ada, "BROWSE_PROJECTS", "user", noamID)
	sees(200)
	noam.want(403, "POST", issue+"/comment", commentBody("No"))
	ada.want(204, "DELETE", person, "")
	sees(404)

	group := ada.want(201, "POST", groupPath, `{"name":"Readers"}`).at("groupId").(string)
	give(ada, "BROWSE_PROJECTS", "group", group)
	give(ada, "ADD_COMMENTS", "group", group)
	sees(404)
	ada.want(201, "POST", groupUsers+group, `{"accountId":"`+noamID+`"}`)
	sees(200)
	noam.want(201, "POST", issue+"/comment", commentBody("Yes"))
	ada.want(200, "DELETE", groupPath+"?groupId="+group, "")
	sees(404)
	equal(t, "grants of the group", strings.Contains(fmt.Sprint(ada.want(200, "GET", defaultScheme+"/permission", "").body), group), false)

	// Other permissions don't count without it.
	give(ada, "ASSIGNABLE_USER", "user", noamID)
	give(ada, "EDIT_ISSUES", "user", noamID)
	sees(404)
	noam.want(404, "PUT", issue, `{"fields":{"summary":"No"}}`)
	equal(t, "assignable", strings.Contains(fmt.Sprint(ada.want(200, "GET", assignable, "").body), noamID), false)
	ada.want(400, "PUT", issue+"/assignee", `{"accountId":"`+noamID+`"}`)

	// A role that doesn't allow browsing doesn't show the project.
	allow(ada, "2", "EDIT_ISSUES", "ADD_COMMENTS")
	mei.want(404, "GET", issue, "")
	mei.want(404, "PUT", issue, `{"fields":{"summary":"No"}}`)
	mei.want(404, "GET", demoMembers, "")
	allow(ada, "2", "BROWSE_PROJECTS")
	mei.want(200, "GET", issue, "")
	_ = s
}

func TestLeadGrant(t *testing.T) {
	t.Parallel()
	s, ada, _, noam, noamID := newIssueSite(t)
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"leadAccountId":"`+noamID+`"}`)
	give(ada, "EDIT_ISSUES", "projectLead", "")
	equal(t, "reasons", reasons(ada.want(200, "GET", demoAccess+noamID, ""), "EDIT_ISSUES"), "projectRole Administrator, projectLead")
	noam.want(200, "GET", demoScheme, "")
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"leadAccountId":"`+s.ada+`"}`)
	equal(t, "former lead", reasons(ada.want(200, "GET", demoAccess+noamID, ""), "EDIT_ISSUES"), "projectRole Administrator")
}

// Reporter and assignee count for their issue as it is before a change.
func TestReporterAndAssignee(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	first := mei.want(201, "POST", issuePath, newIssueBody("Mine")).at("id").(string)
	second := ada.want(201, "POST", issuePath, newIssueBody("Theirs")).at("id").(string)
	const mine, theirs = issuePath + "/DEMO-1", issuePath + "/DEMO-2"
	allow(ada, "2", "BROWSE_PROJECTS", "ASSIGNABLE_USER")
	const edit = `{"fields":{"summary":"Changed"}}`
	mei.want(403, "PUT", mine, edit)
	wantPermission(t, mei, "DEMO-1", first, "EDIT_ISSUES", false)

	give(ada, "EDIT_ISSUES", "reporter", "")
	mei.want(204, "PUT", mine, edit)
	mei.want(403, "PUT", theirs, edit)
	wantPermission(t, mei, "DEMO-1", first, "EDIT_ISSUES", true)
	wantPermission(t, mei, "DEMO-2", second, "EDIT_ISSUES", false)
	project := mei.want(200, "GET", minePath+"?permissions=EDIT_ISSUES&projectKey=DEMO", "")
	equal(t, "without an issue", project.at("permissions", "EDIT_ISSUES", "havePermission"), false)

	// Nobody can assign an issue to themselves to get the assignee's permissions.
	give(ada, "ASSIGN_ISSUES", "assignee", "")
	give(ada, "TRANSITION_ISSUES", "assignee", "")
	assign := `{"accountId":"` + s.mei + `"}`
	mei.want(403, "PUT", theirs+"/assignee", assign)
	equal(t, "no moves", len(mei.want(200, "GET", theirs+"/transitions", "").at("transitions").([]any)), 0)
	mei.want(403, "POST", theirs+"/transitions", moveTo("3"))
	ada.want(204, "PUT", theirs+"/assignee", assign)
	wantPermission(t, mei, "DEMO-2", second, "TRANSITION_ISSUES", true)
	moves := mei.want(200, "GET", theirs+"/transitions", "").at("transitions").([]any)
	if len(moves) == 0 {
		t.Fatal("the assignee has no moves")
	}
	mei.want(204, "POST", theirs+"/transitions", moveTo(moves[0].(map[string]any)["id"].(string)))
	// Giving the issue away is allowed, because it was theirs. Then it's over.
	mei.want(204, "PUT", theirs+"/assignee", `{"accountId":null}`)
	mei.want(403, "PUT", theirs+"/assignee", assign)
	wantPermission(t, mei, "DEMO-2", second, "ASSIGN_ISSUES", false)

	// Comments, watchers and deletion.
	mei.want(403, "POST", mine+"/comment", commentBody("No"))
	give(ada, "ADD_COMMENTS", "reporter", "")
	give(ada, "DELETE_ALL_COMMENTS", "reporter", "")
	give(ada, "MANAGE_WATCHERS", "reporter", "")
	give(ada, "DELETE_ISSUES", "reporter", "")
	mei.want(201, "POST", mine+"/comment", commentBody("Yes"))
	mei.want(403, "POST", theirs+"/comment", commentBody("No"))
	mei.want(204, "DELETE", mine+"/comment/"+addComment(ada, "DEMO-1", "Theirs"), "")
	mei.want(403, "DELETE", theirs+"/comment/"+addComment(ada, "DEMO-2", "Theirs"), "")
	mei.want(204, "POST", mine+"/watchers", `"`+s.ada+`"`)
	mei.want(403, "POST", theirs+"/watchers", `"`+s.ada+`"`)
	mei.want(403, "DELETE", theirs, "")
	mei.want(204, "DELETE", mine, "")
}

func TestSchemePrivacy(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	other := ada.want(201, "POST", schemesPath, `{"name":"Secret"}`)
	secret := schemesPath + "/" + fmt.Sprint(int64(other.at("id").(float64)))
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"HIDE","name":"Hidden"}`)

	// Members who don't manage the project, and people outside.
	for _, path := range []string{defaultScheme, defaultScheme + "/permission", secret} {
		mei.want(404, "GET", path, "")
		noam.want(404, "GET", path, "")
	}
	equal(t, "none", len(mei.want(200, "GET", schemesPath, "").at("permissionSchemes").([]any)), 0)
	mei.want(403, "GET", demoScheme, "")
	noam.want(404, "GET", demoScheme, "")
	mei.want(403, "GET", demoAccess+s.mei, "")
	noam.want(404, "GET", demoAccess+noamID, "")
	s.anonymous().want(401, "GET", schemesPath, "")

	// Someone who manages the project sees its scheme and nothing else.
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Administrator", "")
	seen := mei.want(200, "GET", schemesPath, "")
	equal(t, "own scheme", seen.texts(seen.at("permissionSchemes"), "name"), "Default")
	equal(t, "without the hidden project", seen.at("permissionSchemes", 0, "projects"), 1.0)
	mei.want(200, "GET", demoScheme+"?expand=permissions", "")
	mei.want(404, "GET", secret, "")
	for _, change := range [][2]string{
		{"POST", schemesPath}, {"PUT", defaultScheme}, {"DELETE", secret},
		{"POST", defaultScheme + "/permission"}, {"DELETE", defaultScheme + "/permission/1"}, {"PUT", demoScheme},
	} {
		mei.want(403, change[0], change[1], `{"name":"Mine","id":1}`)
	}

	// The reasons are about people they can see, in this project.
	mei.want(404, "GET", demoAccess+noamID, "")
	mei.want(404, "GET", "/rest/gidora/1/project/HIDE/access?accountId="+s.mei, "")
	mei.want(400, "GET", demoAccess, "")
	ada.want(200, "GET", demoAccess+noamID, "")
}

// reasons lists why the answer says that someone has the permission.
func reasons(access reply, permission string) string {
	access.t.Helper()
	var out []string
	for _, p := range access.at("permissions").([]any) {
		if p := p.(map[string]any); p["permission"] == permission {
			for _, r := range p["reasons"].([]any) {
				reason := r.(map[string]any)
				text := reason["type"].(string)
				for _, key := range []string{"role", "group"} {
					if name, ok := reason[key]; ok {
						text += " " + name.(string)
					}
				}
				out = append(out, text)
			}
		}
	}
	return strings.Join(out, ", ")
}

func TestAccessReasons(t *testing.T) {
	t.Parallel()
	s, ada, _, _, noamID := newIssueSite(t)
	equal(t, "outside", len(ada.want(200, "GET", demoAccess+noamID, "").at("permissions").([]any)), 0)
	group := ada.want(201, "POST", groupPath, `{"name":"Support"}`).at("groupId").(string)
	ada.want(201, "POST", groupUsers+group, `{"accountId":"`+noamID+`"}`)
	ada.want(200, "POST", demoRoles+"/2", `{"groupId":["`+group+`"]}`)
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Member", "")
	give(ada, "EDIT_ISSUES", "group", group)
	give(ada, "EDIT_ISSUES", "user", noamID)
	give(ada, "EDIT_ISSUES", "assignee", "")
	give(ada, "DELETE_ALL_COMMENTS", "reporter", "")
	got := ada.want(200, "GET", demoAccess+noamID, "")
	equal(t, "edit", reasons(got, "EDIT_ISSUES"), "projectRole Member, projectRole Member Support, group Support, user, assignee")
	equal(t, "comments", reasons(got, "DELETE_ALL_COMMENTS"), "reporter")
	equal(t, "administer", reasons(got, "ADMINISTER_PROJECTS"), "")
	equal(t, "server administrator", reasons(ada.want(200, "GET", demoAccess+s.ada, ""), "MODIFY_REPORTER"), "administrator")

	s.deactivate(noamID)
	equal(t, "inactive", len(ada.want(200, "GET", demoAccess+noamID, "").at("permissions").([]any)), 0)
}

func TestDeletedHolders(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	role := fmt.Sprint(ada.want(200, "POST", restPath+"/role", `{"name":"Editor"}`).at("id"))
	allow(ada, role, "BROWSE_PROJECTS", "EDIT_ISSUES")
	allow(ada, "3", "BROWSE_PROJECTS")
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Editor", "")
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Yes"}}`)

	// The replacement gets the people, not the permissions.
	ada.want(204, "DELETE", restPath+"/role/"+role+"?swap=3", "")
	mei.want(200, "GET", issuePath+"/DEMO-1", "")
	mei.want(403, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"No"}}`)

	// A scheme with a deactivated person can still be saved.
	give(ada, "EDIT_ISSUES", "user", s.mei)
	s.deactivate(s.mei)
	allow(ada, "3", "BROWSE_PROJECTS", "ADD_COMMENTS")
	ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	equal(t, "unused in the trash", ada.want(200, "GET", defaultScheme, "").at("projects"), 0.0)
}

// A change that waits for a scheme uses the permissions after it.
func TestSchemeChangeDuringEdit(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	tx, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), "SELECT FROM permission_schemes WHERE id = 1 FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), "DELETE FROM permission_grants WHERE role_id = 2 AND permission = 'EDIT_ISSUES'"); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		status, err := mei.send("PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Late"}}`)
		if err != nil {
			t.Error(err)
		}
		done <- status
	}()
	for waiting := false; !waiting; {
		if err := s.db.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	equal(t, "edit", <-done, 403)
	equal(t, "summary", ada.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "summary"), "One")
}

func TestSchemeEditors(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	results := make(chan int, 2)
	for range 2 {
		go func() {
			status, err := ada.send("PUT", defaultScheme, `{"name":"Default","version":1}`)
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
}

// Everybody can do exactly what they could before the upgrade.
func TestSchemeUpgrade(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db, err := pgx.Connect(ctx, storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close(ctx) }()
	run := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	read := func(sql string) (got string) {
		t.Helper()
		if err := db.QueryRow(ctx, sql).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	files, err := filepath.Glob("../store/migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	const people = `SELECT string_agg(account_id || p.key, ',' ORDER BY account_id, p.key) FROM users u, projects p `
	const sees = people + `WHERE p.id IN (SELECT visible_projects(u.account_id))`
	const assignable = people + `WHERE u.account_id IN (SELECT assignable_users(p.id, 'ada'))`
	const knows = `SELECT string_agg(u.account_id || v.account_id, ',' ORDER BY u.account_id, v.account_id)
		FROM users u, users v WHERE v.account_id IN (SELECT visible_users(u.account_id))`
	const holds = `SELECT string_agg(DISTINCT concat_ws(' ', r.project_id, r.account_id, g.permission), ',')
		FROM project_roles r JOIN `
	for _, file := range files {
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(file, "_permission_schemes.sql") {
			run(string(sql))
			continue
		}
		run(`INSERT INTO users (account_id, email, display_name, password_hash, administrator, active) VALUES
				('ada','ada@example.com','Ada Bello','',true,true), ('mei','mei@example.com','Mei Tanaka','',false,true),
				('noam','noam@example.com','Noam Levy','',false,true), ('old','old@example.com','Former','',false,false);
			INSERT INTO projects (key, name, lead_account_id) VALUES ('ONE','One','ada'), ('TWO','Two','mei'), ('BIN','Bin','mei');
			UPDATE projects SET deleted_at = now() WHERE key = 'BIN';
			INSERT INTO roles (id, name) VALUES (50, 'Helper');
			INSERT INTO role_permissions VALUES (50, 'BROWSE_PROJECTS'), (50, 'MANAGE_WATCHERS'), (50, 'ASSIGNABLE_USER'), (3, 'ADD_COMMENTS');
			INSERT INTO project_members (project_id, account_id, role_id) SELECT id, lead_account_id, 1 FROM projects;
			INSERT INTO project_members (project_id, account_id, role_id) SELECT id, 'old', 2 FROM projects WHERE key = 'ONE';
			INSERT INTO project_members (project_id, account_id, role_id) SELECT id, 'mei', 3 FROM projects WHERE key = 'ONE';
			INSERT INTO groups (id, name) VALUES ('00000000-0000-4000-8000-000000000050', 'Helpers');
			INSERT INTO group_members VALUES ('00000000-0000-4000-8000-000000000050', 'noam');
			INSERT INTO project_groups SELECT id, '00000000-0000-4000-8000-000000000050', 50 FROM projects WHERE key = 'TWO'`)
		questions := map[string]string{"seen": sees, "assignable": assignable, "known": knows}
		before := map[string]string{"held": read(holds + "role_permissions g USING (role_id)")}
		for name, sql := range questions {
			before[name] = read(sql)
		}
		run(string(sql))
		for name, sql := range questions {
			equal(t, name, read(sql), before[name])
		}
		held := read(`SELECT string_agg(DISTINCT concat_ws(' ', project_id, account_id, permission), ',') FROM project_permissions`)
		equal(t, "held", held, before["held"])
		equal(t, "old table", read("SELECT coalesce(to_regclass('role_permissions')::text, 'gone')"), "gone")
		return
	}
	t.Fatal("missing permission schemes migration")
}
