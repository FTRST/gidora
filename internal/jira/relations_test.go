package jira

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/jira/jiratest"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

func TestTypesFromJira(t *testing.T) {
	r := report{project: Project{Key: "SHOP"}, types: []metadata.Type{
		{ID: 1, Name: "Task"}, {ID: 2, Name: "Bug"}, {ID: 4, Name: "Epic", Level: 1}, {ID: 5, Name: "Sub-task", Level: -1},
	}}
	for _, tt := range []struct {
		issue        string
		id           int
		same, parent bool
	}{
		{`{"issuetype":{"name":"bug"}}`, 2, true, false},
		{`{"issuetype":{"name":"Idea"}}`, 1, false, false},
		{`{"issuetype":{"name":"Theme","hierarchyLevel":1}}`, 4, false, false},
		{`{"issuetype":{"name":"Bug"},"parent":{"key":"SHOP-2","fields":{"issuetype":{"name":"Theme","hierarchyLevel":1}}}}`, 2, true, true},
		{`{"issuetype":{"name":"Bug"},"parent":{"key":"DEMO-2","fields":{"issuetype":{"name":"Epic"}}}}`, 2, true, false},
		{`{"issuetype":{"name":"Subtask","subtask":true},"parent":{"key":"SHOP-2","fields":{"issuetype":{"name":"Idea"}}}}`, 5, true, true},
		{`{"issuetype":{"name":"Step","subtask":true},"parent":{"key":"SHOP-2","fields":{"issuetype":{"name":"Bug"}}}}`, 5, false, true},
		{`{"issuetype":{"name":"Task","subtask":true},"parent":{"key":"SHOP-2","fields":{"issuetype":{"name":"Bug"}}}}`, 5, false, true},
		{`{"issuetype":{"name":"Sub-task","subtask":true},"parent":{"key":"SHOP-2","fields":{"issuetype":{"name":"Epic"}}}}`, 1, false, false},
		{`{"issuetype":{"name":"Sub-task","subtask":true}}`, 1, false, false},
		{`{"issuetype":{"name":"Sub-task"}}`, 1, false, false},
		{`{"issuetype":{"name":"Plan","hierarchyLevel":2}}`, 1, false, false},
	} {
		var i Issue
		if err := json.Unmarshal([]byte(`{"fields":`+tt.issue+`}`), &i); err != nil {
			t.Fatal(err)
		}
		if got, same, parent := r.place(&i); got.ID != tt.id || same != tt.same || parent != tt.parent {
			t.Errorf("%s: type %d, same %t, parent %t", tt.issue, got.ID, same, parent)
		}
	}
}

// family serves a SHOP project of its own.
func family(fields ...string) http.Handler {
	site := &jiratest.Site{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch path := strings.TrimPrefix(r.URL.Path, "/rest/api/3/"); {
		case path == "search/jql":
			var all []string
			for n, f := range fields {
				id := strconv.Itoa(n + 1)
				all = append(all, `{"id":"`+id+`","key":"SHOP-`+id+`","fields":{"summary":"Coat","created":"2026-12-25T12:00:00Z","updated":"2026-12-25T12:00:00Z","status":{"id":"70","name":"To Do","statusCategory":{"key":"new"}},`+f+`}}`)
			}
			_, _ = io.WriteString(w, `{"isLast":true,"issues":[`+strings.Join(all, ",")+`]}`)
		case path == "changelog/bulkfetch":
			_, _ = io.WriteString(w, `{"issueChangeLogs":[]}`)
		case strings.HasSuffix(path, "/remotelink"):
			_, _ = io.WriteString(w, `[]`)
		default:
			site.ServeHTTP(w, r)
		}
	})
}

func TestImportRelations(t *testing.T) {
	ctx := t.Context()
	db := storetest.New(t)
	if _, err := db.Exec(ctx, `INSERT INTO users(account_id,email,display_name,password_hash,administrator) VALUES('admin','ada@example.com','Ada Bello','',true)`); err != nil {
		t.Fatal(err)
	}
	const (
		task, epic  = `"issuetype":{"name":"Task"}`, `"issuetype":{"name":"Epic","hierarchyLevel":1}`
		subtask     = `"issuetype":{"name":"Subtask","subtask":true}`
		blocks, rel = `"type":{"name":"Blocks","inward":"is blocked by","outward":"blocks"}`, `"type":{"name":"RELATES","inward":"relates to","outward":"relates to"}`
		clones      = `"type":{"name":"Cloners","inward":"is cloned by","outward":"clones"}`
	)
	c := fake(t, family(
		// The parent has a higher number.
		subtask+`,"parent":{"id":"4","key":"SHOP-4","fields":{`+task+`}}`,
		epic+`,"issuelinks":[{`+clones+`,"outwardIssue":{"id":"4","key":"SHOP-4"}}]`,
		`"issuetype":{"name":"Bug"},"parent":{"id":"2","key":"SHOP-2","fields":{`+epic+`}},"issuelinks":[{`+blocks+`,"inwardIssue":{"id":"4","key":"SHOP-4"}},{`+rel+`,"inwardIssue":{"id":"4","key":"SHOP-4"}}]`,
		task+`,"parent":{"id":"900","key":"DEMO-9","fields":{`+epic+`}},"issuelinks":[{`+blocks+`,"outwardIssue":{"id":"3","key":"SHOP-3"}},{`+rel+`,"outwardIssue":{"id":"3","key":"SHOP-3"}},
			{`+clones+`,"inwardIssue":{"id":"2","key":"SHOP-2"}},{`+clones+`,"outwardIssue":{"id":"900","key":"DEMO-9"}}]`,
		// Jira shows this parent, but not its issue.
		subtask+`,"parent":{"id":"99","key":"SHOP-99","fields":{`+task+`}}`,
	))
	var out strings.Builder
	if err := c.Import(ctx, []string{"SHOP"}, "", "", db, &out); err != nil {
		t.Fatal(err)
	}
	// The check, with a database or without, says the same as far as Jira tells.
	for _, db := range []*pgxpool.Pool{nil, db} {
		var check strings.Builder
		if err := c.Check(ctx, []string{"SHOP"}, "", db, &check); err != nil {
			t.Fatal(err)
		}
		text := strings.Join(strings.Fields(check.String()), " ")
		for _, want := range []string{"Links to parent issues 3", "Parents in other projects or at another level 1", "Links between issues 3", "Links to other projects, added once both are imported 1"} {
			if !strings.Contains(text, want) {
				t.Errorf("missing %q in %s", want, check.String())
			}
		}
	}
	var parents, links string
	if err := db.QueryRow(ctx, `SELECT string_agg(concat_ws(' ',i.number,t.name,p.number,nullif(array_to_string(i.labels,'+'),'')),', ' ORDER BY i.number)
 FROM issues i JOIN issue_types t ON t.id=i.type_id LEFT JOIN issues p ON p.id=i.parent_id WHERE i.project_id IN (SELECT visible_projects('admin'))`).Scan(&parents); err != nil {
		t.Fatal(err)
	}
	if want := "1 Sub-task 4, 2 Epic, 3 Bug 2, 4 Task, 5 Task jira-type-subtask"; parents != want {
		t.Errorf("issues %q, want %q", parents, want)
	}
	if err := db.QueryRow(ctx, `SELECT string_agg(concat_ws(' ',a.number,t.outward,b.number),', ' ORDER BY t.name)
 FROM issue_links l JOIN issue_link_types t ON t.id=l.type_id JOIN issues a ON a.id=l.source_id JOIN issues b ON b.id=l.destination_id
 WHERE a.project_id IN (SELECT visible_projects('admin')) AND b.project_id IN (SELECT visible_projects('admin'))`).Scan(&links); err != nil {
		t.Fatal(err)
	}
	if want := "4 blocks 3, 2 clones 4, 4 relates to 3"; links != want {
		t.Errorf("links %q, want %q", links, want)
	}
	text := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{"Links to parent issues 2", "Parents in other projects or at another level 2", "Sub-tasks without a parent changed to another type 1",
		"Links between issues 3", "Links to issues that are not here yet 1", "Link types added 1"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
}

// A link between two projects comes with the second one.
func TestImportLinksLater(t *testing.T) {
	for _, tt := range []struct {
		name, between string
		links         int
	}{
		{"both", "", 1},
		{"made by hand", `INSERT INTO issue_links(type_id,source_id,destination_id) SELECT 3,a.id,b.id FROM issues a,issues b WHERE a.number=1 AND b.number=3 AND a.project_id IN (SELECT visible_projects('admin')) AND b.project_id=a.project_id`, 2},
		{"archived issue", `UPDATE issues SET archived_at=now(),archived_by='admin' WHERE number=1 AND project_id IN (SELECT visible_projects('admin'))`, 0},
		{"archived project", `UPDATE projects SET archived_at=now(),archived_by='admin' WHERE key='SHOP'`, 0},
		{"in the trash", `UPDATE projects SET deleted_at=now() WHERE key='SHOP'`, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			db := storetest.New(t)
			c := fake(t, &jiratest.Site{})
			exec := func(sql string) {
				t.Helper()
				if _, err := db.Exec(ctx, sql); err != nil {
					t.Fatal(err)
				}
			}
			exec(`INSERT INTO users(account_id,email,display_name,password_hash,administrator) VALUES('admin','ada@example.com','Ada Bello','',true)`)
			if err := c.Import(ctx, []string{"SHOP"}, "", "", db, io.Discard); err != nil {
				t.Fatal(err)
			}
			exec(tt.between)
			if err := c.Import(ctx, []string{"DEMO"}, "", "", db, io.Discard); err != nil {
				t.Fatal(err)
			}
			var n int
			var right bool
			if err := db.QueryRow(ctx, `SELECT count(*),coalesce(bool_or(l.type_id=1 AND a.project_id<b.project_id),false)
 FROM issue_links l JOIN issues a ON a.id=l.source_id JOIN issues b ON b.id=l.destination_id
 WHERE a.project_id IN (SELECT visible_projects('admin')) AND b.project_id IN (SELECT visible_projects('admin'))`).Scan(&n, &right); err != nil {
				t.Fatal(err)
			}
			if n != tt.links || right != (tt.links > 0) {
				t.Errorf("%d links, from SHOP to DEMO: %t", n, right)
			}
		})
	}
}

func TestImportWork(t *testing.T) {
	ctx := t.Context()
	db := storetest.New(t)
	if _, err := db.Exec(ctx, `INSERT INTO users(account_id,email,display_name,password_hash,administrator) VALUES('admin','ada@example.com','Ada Bello','',true)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO roles(name,description) VALUES('members','')"); err != nil {
		t.Fatal(err)
	}
	c := fake(t, &jiratest.Site{})
	var out strings.Builder
	if err := c.Import(ctx, []string{"DEMO"}, "", "", db, &out); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := db.QueryRow(ctx, `SELECT (SELECT array_agg(w.seconds ORDER BY w.seconds)='{60,120,5400}' AND count(*) FILTER(WHERE r.name='members' AND w.visibility='role' AND w.seconds=120)=1
 AND bool_or(a.display_name='=Mei Tanaka' AND e.account_id='admin' AND w.started='2026-12-24T07:00:00Z' AND w.updated_at='2026-12-26T12:00:00Z' AND w.body::text LIKE '%Ready%')
 FROM worklogs w JOIN users a ON a.account_id=w.author_account_id JOIN users e ON e.account_id=w.editor LEFT JOIN roles r ON r.id=w.role_id)
 AND EXISTS(SELECT FROM issues WHERE number=1 AND original_estimate=7200 AND remaining_estimate=0 AND project_id IN (SELECT visible_projects('admin')))
 AND (SELECT count(*) FROM issue_votes)=2
 AND (SELECT array_agg(data#>>'{object,title}' ORDER BY id) FROM web_links)='{The plan,Two lines}'
 AND NOT EXISTS(SELECT FROM web_links WHERE data ? 'id' OR data ? 'self' OR data->'object' ? 'icon')`).Scan(&ok); err != nil || !ok {
		t.Errorf("work logs, estimates, votes or web links are wrong: %v", err)
	}
	text := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{"Work logs 3", "Work logs for a role or group with the same name 1", "Votes saved 2", "Web links 2", "Web links adjusted 1", "Unsupported web links 1", "Issues whose web links Jira did not show 1", "Time estimates 1"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
}

func TestWebLinksFromJira(t *testing.T) {
	p := importProject{report: &report{findings: map[string]*finding{}, people: people{}}}
	for raw, want := range map[string]string{
		`{"object":{"url":"https://example.com/a","title":""}}`:                                               "https://example.com/a",
		`{"object":{"url":"https://example.com/a","title":"` + strings.Repeat("א", 300) + `"}}`:               strings.Repeat("א", 255),
		`{"globalId":"` + strings.Repeat("a", 300) + `","object":{"url":"https://example.com","title":"A"}}`:  "A",
		`{"object":{"url":"https://a:b@example.com","title":"A"}}`:                                            "",
		`{"object":{"url":"https://example.com","title":"A","summary":"\u0000"}}`:                             "",
		`{"object":{"url":"https://example.com","title":"A","status":{"icon":{"link":"x"}}}}`:                 "A",
		`{"object":{"url":"https://example.com","title":"A","summary":"` + strings.Repeat("a", 17000) + `"}}`: "",
		`7`: "",
	} {
		var l struct {
			GlobalID *string
			Object   struct{ Title string }
		}
		data := p.webLink("SHOP-1", json.RawMessage(raw))
		if data != "" && json.Unmarshal([]byte(data), &l) != nil || l.Object.Title != want || l.GlobalID != nil {
			t.Errorf("%.80s gives %.80s", raw, data)
		}
	}
}
