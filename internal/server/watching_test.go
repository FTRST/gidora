package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

const (
	watchedIssue = issuePath + "/DEMO-1"
	watchersPath = watchedIssue + "/watchers"
	autoPath     = "/rest/gidora/1/auto-watch"
)

func TestWatching(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Watch"))
	member := "/rest/gidora/1/project/DEMO/member/" + s.mei
	updated := ada.want(200, "GET", watchedIssue, "").at("fields", "updated")
	s.anonymous().want(401, "GET", watchersPath, "")
	noam.want(404, "GET", watchersPath, "")
	noam.want(404, "POST", watchersPath, `"`+noamID+`"`)
	noam.want(404, "DELETE", watchersPath+"?accountId="+noamID, "")
	mei.want(403, "POST", watchersPath, `"`+s.ada+`"`)
	ada.want(400, "POST", watchersPath, `"`+noamID+`"`)
	ada.want(400, "POST", watchersPath, `{}`)
	ada.want(400, "POST", watchersPath, `""`)
	ada.want(400, "DELETE", watchersPath, "")
	ada.want(204, "PUT", member+"?role=Viewer", "")
	mei.want(403, "DELETE", watchersPath+"?accountId="+s.ada, "")
	for range 2 {
		mei.want(204, "POST", watchersPath, `"`+s.mei+`"`)
	}
	got := mei.want(200, "GET", watchersPath, "")
	equal(t, "names", got.texts(got.at("watchers"), "displayName"), "Ada Bello, Mei Tanaka")
	equal(t, "private email", got.at("watchers", 0, "emailAddress"), nil)
	equal(t, "count", got.at("watchCount"), float64(2))
	equal(t, "watching", got.at("isWatching"), true)
	ada.want(204, "DELETE", member, "")
	equal(t, "lost access", ada.want(200, "GET", watchedIssue+"?fields=watches", "").at("fields", "watches", "watchCount"), float64(1))
	equal(t, "lost access in JQL", ada.want(200, "POST", countPath, searchBody(`watcher = "Mei Tanaka"`)).at("count"), float64(0))
	ada.want(204, "PUT", member+"?role=Viewer", "")
	equal(t, "back", mei.want(200, "GET", watchersPath, "").at("isWatching"), true)
	mei.want(204, "DELETE", watchersPath+"?accountId="+s.mei, "")
	ada.want(204, "POST", watchersPath, `"`+s.mei+`"`)
	ada.want(204, "DELETE", watchersPath+"?accountId="+s.mei, "")
	equal(t, "removed", mei.want(200, "GET", watchersPath, "").at("isWatching"), false)
	equal(t, "updated", ada.want(200, "GET", watchedIssue, "").at("fields", "updated"), updated)
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"key":"SHOP","name":"Shop floor"}`)
	ada.want(204, "POST", watchersPath, `"`+s.mei+`"`)
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"active":false}`)
	equal(t, "inactive", ada.want(200, "GET", watchersPath, "").at("watchCount"), float64(1))
	ada.want(400, "POST", watchersPath, `"`+s.mei+`"`)
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"active":true}`)
	equal(t, "active again", ada.want(200, "GET", issuePath+"/SHOP-1/watchers", "").at("watchCount"), float64(2))
	equal(t, "history", ada.want(200, "GET", watchedIssue+"/changelog", "").at("total"), float64(0))
}

func TestAutomaticWatching(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	comment := commentBody("Hello")
	equal(t, "default", mei.want(200, "GET", autoPath, "").body, true)
	mei.want(400, "PUT", autoPath, "null")
	mei.want(204, "PUT", autoPath, "false")
	equal(t, "saved", mei.want(200, "GET", autoPath, "").body, false)
	mei.want(201, "POST", issuePath, newIssueBody("Quiet"))
	watching := func(want bool) {
		t.Helper()
		equal(t, "watching", mei.want(200, "GET", watchedIssue, "").at("fields", "watches", "isWatching"), want)
	}
	mei.want(201, "POST", watchedIssue+"/comment", comment)
	watching(false)
	mei.want(204, "PUT", autoPath, "true")
	watching(false)
	mei.want(201, "POST", watchedIssue+"/comment", comment)
	watching(true)
	mei.want(204, "DELETE", watchersPath+"?accountId="+s.mei, "")
	mei.want(201, "POST", watchedIssue+"/comment", comment)
	ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":"`+s.mei+`"}`)
	watching(false)
	ada.want(204, "POST", watchersPath, `"`+s.mei+`"`)
	watching(true)
	ada.want(201, "POST", issuePath, newIssueBody("Assign"))
	ada.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"assignee":{"accountId":"`+s.mei+`"}}}`)
	equal(t, "both", mei.want(200, "GET", issuePath+"/DEMO-2/watchers", "").at("watchCount"), float64(2))
}

func TestWatcherSearch(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Two"))
	mei.want(204, "POST", watchersPath, `"`+s.mei+`"`)
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	ada.want(204, "PUT", autoPath, "false")
	ada.want(201, "POST", issuePath, newIssueBody("None"))
	for q, n := range map[string]int{
		"watcher = currentUser()":                1,
		"watcher != currentUser()":               1,
		`watcher in ("Ada Bello",currentUser())`: 2,
		`watcher NOT IN ("Mei Tanaka")`:          1,
		"watcher IS EMPTY":                       1,
		"watcher IS NOT EMPTY":                   2,
	} {
		equal(t, q, mei.want(200, "POST", countPath, searchBody(q)).at("count"), float64(n))
	}
	mei.want(400, "POST", countPath, searchBody(`watcher = "Noam Levy"`))
	mei.want(400, "POST", countPath, searchBody("watcher > currentUser()"))
	equal(t, "hidden", noam.want(200, "POST", countPath, searchBody("watcher IS EMPTY")).at("count"), float64(0))
	got := mei.want(200, "POST", searchPath, `{"jql":"watcher = currentUser()","fields":["watches"]}`)
	equal(t, "search count", got.at("issues", 0, "fields", "watches", "watchCount"), float64(2))
}

func TestWatcherUpgrade(t *testing.T) {
	t.Parallel()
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
	for _, name := range files {
		sql, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(name, "_watchers.sql") {
			run(string(sql))
			continue
		}
		run(`INSERT INTO users (account_id, email, display_name, password_hash, administrator) VALUES
			('ada','ada@example.com','Ada Bello','',true), ('mei','mei@example.com','Mei Tanaka','',false);
			INSERT INTO projects (key, name, lead_account_id) VALUES ('DEMO','Demo','ada');
			INSERT INTO project_members (project_id, account_id)
			SELECT p.id, u.account_id FROM projects p CROSS JOIN users u WHERE p.id IN (SELECT visible_projects('ada'));
			INSERT INTO issues (project_id, number, type_id, status_id, priority_id, summary, reporter_account_id, assignee_account_id, rank)
			SELECT p.id, n, 1, st.id, 3, 'Old', 'ada', assignee, n
			FROM projects p CROSS JOIN (SELECT id FROM statuses ORDER BY position LIMIT 1) st
			CROSS JOIN (VALUES (1,'ada'),(2,'mei'),(3,NULL)) v(n,assignee)
			WHERE p.id IN (SELECT visible_projects('ada'))`)
		run(string(sql))
		var got string
		err = db.QueryRow(ctx, `SELECT string_agg(array_to_string(watcher_ids(id,project_id),','), ' ' ORDER BY number)
			FROM issues WHERE project_id IN (SELECT visible_projects($1))`, "ada").Scan(&got)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "upgraded watches", got, "ada ada,mei ada")
		return
	}
	t.Fatal("missing watchers migration")
}
