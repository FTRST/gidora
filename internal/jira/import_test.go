package jira

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/jira/jiratest"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

func TestImportResume(t *testing.T) {
	ctx := t.Context()
	db := storetest.New(t)
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	snapshot := func() string {
		t.Helper()
		var result string
		err := db.QueryRow(ctx, `SELECT jsonb_build_array(
 (SELECT jsonb_agg(ARRAY[email,display_name,active::text,administrator::text,password_hash] ORDER BY email) FROM users),
 (SELECT jsonb_agg(ARRAY[p.key,p.last_issue_number::text,j.state,j.last_number::text] ORDER BY p.key)
 FROM projects p JOIN jira_imports j ON j.project_id=p.id WHERE p.id IN (SELECT visible_projects('admin'))),
 (SELECT jsonb_agg(ARRAY[p.key,u.email,m.role_id::text] ORDER BY p.key,u.email)
 FROM project_members m JOIN projects p ON p.id=m.project_id JOIN users u USING(account_id) WHERE p.id IN (SELECT visible_projects('admin'))),
 (SELECT jsonb_agg(jsonb_build_array(i.number,i.rank,i.summary,i.description,i.labels,i.created_at,i.updated_at,s.name,i.level_id IS NOT NULL,o.data,
 (SELECT jsonb_agg(jsonb_build_array(a.filename,a.mime_type,a.size,a.created_at,u.email,
 (SELECT jsonb_agg(data ORDER BY number) FROM attachment_pieces WHERE attachment_id=a.id)) ORDER BY a.id)
 FROM attachments a JOIN users u ON u.account_id=a.author_account_id WHERE a.issue_id=i.id),
 (SELECT jsonb_agg(ARRAY[u.email,w.watching::text] ORDER BY u.email) FROM issue_watchers w JOIN users u USING(account_id) WHERE w.issue_id=i.id),
 (SELECT jsonb_agg(body ORDER BY id) FROM comments WHERE issue_id=i.id),
 (SELECT jsonb_agg(ARRAY[u.email,w.seconds::text,w.started::text,w.updated_at::text,w.body::text] ORDER BY w.id) FROM worklogs w JOIN users u ON u.account_id=w.author_account_id WHERE w.issue_id=i.id),
 (SELECT jsonb_agg(u.email ORDER BY u.email) FROM issue_votes v JOIN users u USING(account_id) WHERE v.issue_id=i.id),
 (SELECT jsonb_agg(data ORDER BY id) FROM web_links WHERE issue_id=i.id),
 i.original_estimate,i.remaining_estimate,i.type_id,
 (SELECT jsonb_agg(items ORDER BY id) FROM issue_changes WHERE issue_id=i.id)) ORDER BY i.number)
 FROM issues i JOIN statuses s ON s.id=i.status_id JOIN jira_originals o ON o.issue_id=i.id WHERE i.project_id IN (SELECT visible_projects('admin'))),
 (SELECT fields FROM screens WHERE id=1),
 (SELECT jsonb_agg(f ORDER BY id) FROM custom_fields f),
 (SELECT jsonb_agg(o ORDER BY id) FROM custom_options o),
 (SELECT jsonb_agg(v ORDER BY v.issue_id,v.field_id,v.position) FROM custom_values v JOIN issues i ON i.id=v.issue_id WHERE i.project_id IN (SELECT visible_projects('admin'))),
 (SELECT jsonb_agg(s ORDER BY id) FROM sprints s WHERE project_id IN (SELECT visible_projects('admin'))),
 (SELECT jsonb_agg(jsonb_build_array(i.number,i.sprint_id,i.in_backlog,m.sprint_id,m.finished) ORDER BY i.number,m.sprint_id)
 FROM issues i LEFT JOIN sprint_issues m ON m.issue_id=i.id WHERE i.project_id IN (SELECT visible_projects('admin'))),
 (SELECT jsonb_agg(ARRAY[kind,jira_id] ORDER BY kind,jira_id) FROM jira_ids))::text`).Scan(&result)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	var want string
	var requests int
	for fail := 0; fail <= requests; fail++ {
		// Truncating custom_fields would also truncate all permission grants.
		exec(`TRUNCATE users,custom_options,jira_ids RESTART IDENTITY CASCADE;
 DELETE FROM custom_fields;
 ALTER TABLE custom_fields ALTER COLUMN id RESTART;
 UPDATE screens SET fields=(SELECT jsonb_agg(e ORDER BY n) FROM jsonb_array_elements(fields) WITH ORDINALITY a(e,n) WHERE e->>'key' NOT LIKE 'customfield%');
 DELETE FROM workflow_schemes WHERE workflow_id IN (SELECT id FROM workflows WHERE name<>'Default');
 DELETE FROM workflows WHERE name<>'Default';
 DELETE FROM security_schemes;
 INSERT INTO users(account_id,email,display_name,password_hash,administrator) VALUES ('admin','ADA@example.com','Ada','unchanged',true)`)
		run, cancel := context.WithCancel(ctx)
		site := &jiratest.Site{}
		c := fake(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if int(site.Requests.Load())+1 == fail {
				cancel()
			}
			site.ServeHTTP(w, r)
		}))
		importShop := func(ctx context.Context) error { return c.Import(ctx, []string{"SHOP"}, "", "", db, io.Discard) }
		err := importShop(run)
		cancel()
		if fail == 0 {
			if err != nil {
				t.Fatal(err)
			}
			requests = int(site.Requests.Load())
			want = snapshot()
			if !strings.Contains(want, "unchanged") || !strings.Contains(want, "Shipped") || !strings.Contains(want, "12345.6789012345") || !strings.Contains(want, "Current") ||
				!strings.Contains(want, "notes.txt") || !strings.Contains(want, "watchers") || !strings.Contains(want, "The plan") || !strings.Contains(want, "5400") {
				t.Fatal("missing data")
			}
		} else {
			if err == nil {
				t.Fatalf("request %d succeeded", fail)
			}
			if err := importShop(ctx); err != nil {
				t.Fatalf("resume %d: %v", fail, err)
			}
			if snapshot() != want {
				t.Fatalf("different rows after request %d", fail)
			}
		}
		if err := importShop(ctx); err != nil || snapshot() != want {
			t.Fatalf("repeat %d: %v", fail, err)
		}
	}
}

func TestImportProjects(t *testing.T) {
	ctx := t.Context()
	db := storetest.New(t)
	c := fake(t, &jiratest.Site{})
	keys := []string{"SHOP", "DEMO"}
	run := func(admin string) error { return c.Import(ctx, keys, "", admin, db, io.Discard) }
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"X", "LONGERTHANTEN", "BAD_KEY"} {
		if c.Check(ctx, []string{key}, "", nil, io.Discard) == nil || c.Import(ctx, []string{key}, "", "", db, io.Discard) == nil {
			t.Fatal("accepted key")
		}
	}
	exec(`INSERT INTO users(account_id,email,display_name,password_hash,administrator) VALUES
 ('admin','ada@example.com','Ada','',true),('other','mei@example.com','Mei','',true);
 INSERT INTO projects(key,name,lead_account_id) VALUES ('DEMO','Demo','admin')`)
	if err := run(""); err == nil || !strings.Contains(err.Error(), "-admin") {
		t.Fatal(err)
	}
	admin := "ADA@example.com"
	if run(admin) == nil {
		t.Fatal("took key")
	}
	exec(`UPDATE projects SET key='OLD'; INSERT INTO former_project_keys SELECT 'DEMO',id FROM projects`)
	if run(admin) == nil {
		t.Fatal("took former key")
	}
	if used, err := KeyTaken(ctx, db, "admin", "SHOP"); err != nil || used {
		t.Fatal("partial write")
	}
	exec("DELETE FROM projects")
	exec(`INSERT INTO custom_fields(name,kind) VALUES ('Size','textfield'),('SHADE','select'),('Styles','multiselect');
 INSERT INTO field_contexts(id,field_id,all_projects) SELECT id,id,name<>'Styles' FROM custom_fields;
 INSERT INTO custom_options(field_id,context_id,value,disabled,position) SELECT id,id,'BLUE',true,1 FROM custom_fields WHERE name='SHADE'`)
	if err := run(admin); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM users)=4 AND (SELECT count(*) FROM statuses)=4 AND
 (SELECT count(*) FROM custom_fields)=6 AND EXISTS(SELECT FROM custom_fields WHERE name='Styles 2') AND EXISTS(SELECT FROM custom_fields WHERE name='Size 2' AND kind='float')
 AND (SELECT count(*) FROM custom_options)=4 AND EXISTS(SELECT FROM custom_options WHERE value='BLUE' AND disabled)
 AND (SELECT count(*) FROM sprints WHERE project_id IN (SELECT visible_projects('admin')))=7
 AND EXISTS(SELECT FROM issues i JOIN sprints s ON s.id=i.sprint_id WHERE i.project_id IN (SELECT visible_projects('admin')) AND s.name='Next' AND s.state='future')
 AND (SELECT count(*) FROM sprint_issues m JOIN issues i ON i.id=m.issue_id WHERE i.project_id IN (SELECT visible_projects('admin')) AND m.finished)=2
 AND (SELECT count(*) FROM custom_values v JOIN issues i ON i.id=v.issue_id JOIN custom_options o ON o.id=v.option_id
 WHERE i.project_id IN (SELECT visible_projects('admin')) AND o.disabled)=2
 AND (SELECT count(*) FROM jira_originals)=4 AND (SELECT count(*) FROM jira_imports WHERE state='done')=2`).Scan(&ok); err != nil || !ok {
		t.Fatalf("sharing: %v", err)
	}
	exec("UPDATE projects SET deleted_at=now()")
	if err := run(admin); err != nil {
		t.Fatal(err)
	}
	exec("DELETE FROM projects")
	if err := run(admin); err != nil {
		t.Fatal(err)
	}
	exec("DELETE FROM schema_migrations")
	if err := run(admin); err == nil || !strings.Contains(err.Error(), "schema") {
		t.Fatal(err)
	}
}

func TestImportPeople(t *testing.T) {
	ctx := t.Context()
	db := storetest.New(t)
	if _, err := db.Exec(ctx, `INSERT INTO users(account_id,email,display_name,password_hash,active,administrator) VALUES
 ('admin','noam@example.com','Noam Levy','',true,true),
 ('existing','ada@example.com','Ada','unchanged',false,true)`); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "people.csv")
	if err := os.WriteFile(file, []byte("account ID,name,email,active in Jira\nmei,'=Mei Tanaka,mei@example.com,false\nnoam,Noam Levy,MEI@example.com,true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c := fake(t, &jiratest.Site{})
	run := func() error { return c.Import(ctx, []string{"SHOP"}, file, "", db, io.Discard) }
	lock, err := pgx.ConnectConfig(ctx, db.Config().ConnConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close(ctx)
	if _, err := lock.Exec(ctx, "SELECT pg_advisory_lock(712404,hashtext($1))", c.site); err != nil {
		t.Fatal(err)
	}
	if err := run(); err == nil || !strings.Contains(err.Error(), "lock") {
		t.Fatal("concurrent import allowed")
	}
	if _, err := lock.Exec(ctx, "SELECT pg_advisory_unlock_all()"); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	var ok bool
	err = db.QueryRow(ctx, `SELECT (SELECT count(*) FROM users)=3
 AND EXISTS(SELECT FROM users WHERE account_id='existing' AND display_name='Ada' AND password_hash='unchanged' AND administrator AND NOT active)
 AND EXISTS(SELECT FROM projects p JOIN project_members m ON m.project_id=p.id JOIN users u ON u.account_id=m.account_id
 WHERE p.id IN (SELECT visible_projects('admin')) AND p.lead_account_id='admin'
 AND u.display_name='=Mei Tanaka' AND NOT u.active AND m.role_id=default_role())
 AND (SELECT count(DISTINCT local_id) FROM jira_ids WHERE kind='person' AND jira_id IN ('mei','noam'))=1`).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("account matching: %v", err)
	}
}

func TestImportDocument(t *testing.T) {
	p := importProject{accounts: map[string]string{"ada": "local"}}
	deep := strings.Repeat(`{"type":"quote","content":[`, 55) + `{"type":"text","text":"inside"}` + strings.Repeat("]}", 55)
	for _, raw := range []string{`"inside"`, `{"type":"doc","version":1,"content":[` + deep + `]}`, `{"type":"doc","version":1,"content":[{"type":"text","text":"inside` + strings.Repeat("א", 33000) + `"}]}`} {
		data := p.documentText(json.RawMessage(raw), false)
		if issues.CheckDocument(data) != "" || !strings.Contains(string(data), "inside") || !strings.Contains(string(data), "original") {
			t.Fatal("missing or invalid fallback")
		}
	}
}

func TestImportPictures(t *testing.T) {
	p := importProject{accounts: map[string]string{}}
	picture := `{"type":"mediaSingle","content":[{"type":"media","attrs":{"type":"file","id":"10000","alt":"The button"}}]}`
	raw := json.RawMessage(`{"type":"doc","version":1,"content":[` + picture + `,` + strings.Replace(picture, "10000", "aaaa-bbbb", 1) + `]}`)
	data := string(p.documentText(raw, false))
	// 10000 could be the ID of a file here.
	for _, want := range []string{`"jira-10000"`, `"aaaa-bbbb"`, "The button"} {
		if !strings.Contains(data, want) {
			t.Errorf("no %s in %s", want, data)
		}
	}
	if data := string(p.documentText(json.RawMessage(strings.Replace(string(raw), `"version":1`, `"version":2`, 1)), false)); !strings.Contains(data, "The button") {
		t.Errorf("a plain text without the description: %s", data)
	}
	r := report{findings: map[string]*finding{}, people: people{}}
	r.document("SHOP-1", raw)
	if f := r.findings["Pictures in texts shown by description only"]; f == nil || f.count != 2 || f.section != changes {
		t.Errorf("counted %+v", f)
	}
}

func TestImportRefusesLostRestriction(t *testing.T) {
	ctx := t.Context()
	db := storetest.New(t)
	if _, err := db.Exec(ctx, `INSERT INTO users(account_id,email,display_name,password_hash,administrator)
 VALUES('admin','ada@example.com','Ada Bello','',true)`); err != nil {
		t.Fatal(err)
	}
	first, cancel := context.WithCancel(ctx)
	defer cancel()
	site := &jiratest.Site{}
	c := fake(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("nextPageToken") == "last" {
			cancel()
		}
		site.ServeHTTP(w, r)
	}))
	run := func(ctx context.Context) error { return c.Import(ctx, []string{"SHOP"}, "", "", db, io.Discard) }
	if run(first) == nil || first.Err() == nil {
		t.Fatal("did not interrupt after the first page")
	}
	tag, err := db.Exec(ctx, `UPDATE issues SET level_id=NULL WHERE level_id IS NOT NULL AND project_id IN (SELECT visible_projects('admin'))`)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("clear restriction: %v", err)
	}
	if err := run(ctx); !errors.Is(err, changed) {
		t.Fatalf("published with a missing restriction: %v", err)
	}
	var hidden bool
	err = db.QueryRow(ctx, `SELECT state='running' AND NOT EXISTS(SELECT FROM project_members WHERE project_id=j.project_id)
 FROM jira_imports j WHERE j.project_id IN (SELECT visible_projects('admin'))`).Scan(&hidden)
	if err != nil || !hidden {
		t.Fatalf("premature publication: %v", err)
	}
}

func TestImportFieldLimits(t *testing.T) {
	r := report{findings: map[string]*finding{}, people: people{}}
	for _, tt := range []struct{ kind, raw, want string }{
		{"float", "1.23456789012345e-2", "0.0123456789012345"},
		{"float", "1234567890123456", ""},
		{"float", "1e-400", ""},
		{"datepicker", `"2026-02-29"`, ""},
		{"datepicker", `"2028-02-29"`, "2028-02-29"},
		{"datetime", `"2026-12-25T12:00:00.123+0530"`, "2026-12-25T06:30:00.123+0000"},
		{"datetime", `"2026-12-25T12:00:00"`, ""},
		{"textfield", `"` + strings.Repeat("א", 256) + `"`, strings.Repeat("א", 255)},
		{"multiuserpicker", `[{"accountId":"-1"}]`, ""},
		{"multiselect", `[{"value":"  "},{"value":" Blue "}]`, "Blue"},
	} {
		got := r.fieldValues("SHOP-1", fields.Field{Kind: tt.kind}, json.RawMessage(tt.raw))
		if strings.Join(got, ",") != tt.want {
			t.Errorf("%s: %v", tt.kind, got)
		}
	}
	if r.findings["Invalid custom field values"].count != 6 || r.findings["Short text values shortened"].count != 1 {
		t.Error("missing field warnings")
	}
}

// A comment that Jira limits comes over only with a role or group of the same name.
func TestImportLimitedComments(t *testing.T) {
	ctx := t.Context()
	db := storetest.New(t)
	if _, err := db.Exec(ctx, `INSERT INTO users(account_id,email,display_name,password_hash,administrator)
 VALUES('admin','ada@example.com','Ada Bello','',true)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO roles(name,description) VALUES('MEMBERS','')"); err != nil {
		t.Fatal(err)
	}
	c := fake(t, &jiratest.Site{})
	var out strings.Builder
	if err := c.Import(ctx, []string{"SHOP"}, "", "", db, &out); err != nil {
		t.Fatal(err)
	}
	var open, limited, others int
	if err := db.QueryRow(ctx, `SELECT count(*) FILTER(WHERE c.visibility IS NULL),count(*) FILTER(WHERE r.name='MEMBERS' AND c.visibility='role'),
 count(*) FILTER(WHERE c.visibility IS NOT NULL AND r.id IS NULL) FROM comments c LEFT JOIN roles r ON r.id=c.role_id`).Scan(&open, &limited, &others); err != nil {
		t.Fatal(err)
	}
	if open != 1 || limited != 1 || others != 0 {
		t.Errorf("%d open, %d limited and %d other comments", open, limited, others)
	}
	if text := out.String(); !strings.Contains(text, "role or group with the same name") || strings.Contains(text, "Restricted comments") {
		t.Errorf("wrong report: %s", text)
	}
}
