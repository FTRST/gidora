package store_test

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/store"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

func TestServersCanStartTogether(t *testing.T) {
	t.Parallel()
	url := storetest.URL(t)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			db, err := store.Open(t.Context(), url)
			if err != nil {
				t.Error(err)
				return
			}
			db.Close()
		})
	}
	wg.Wait()
}

func TestOpenRefusesNewerDatabase(t *testing.T) {
	t.Parallel()
	url := storetest.URL(t)
	db, err := store.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(t.Context(), "INSERT INTO schema_migrations (name) VALUES ('migrations/9999_later.sql')"); err != nil {
		t.Fatal(err)
	}
	again, err := store.Open(t.Context(), url)
	if err == nil {
		again.Close()
		t.Fatal("opened a database from a newer version")
	}
	if !strings.Contains(err.Error(), "newer Gidora") {
		t.Errorf("error = %v, want it to mention a newer Gidora", err)
	}
}

func TestStatusesMigration(t *testing.T) {
	t.Parallel()
	ctx, url := t.Context(), storetest.URL(t)
	old, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close(ctx)
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := old.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// A database as 0.1.0 left it.
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil || len(files) < 11 {
		t.Fatalf("migrations = %v, %v", files, err)
	}
	run("CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())")
	for _, name := range files[:11] {
		sql, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		run(string(sql))
		run("INSERT INTO schema_migrations (name) VALUES ($1)", filepath.ToSlash(name))
	}
	run("INSERT INTO users (account_id, email, display_name, password_hash) VALUES ('ada', 'ada@example.com', 'Ada Bello', '')")
	run("INSERT INTO projects (key, name, lead_account_id) VALUES ('DEMO', 'Demo', 'ada')")
	run(`INSERT INTO issues (project_id, number, type_id, status_id, priority_id, summary, reporter_account_id, rank, in_backlog)
		SELECT p.id, n, 1, status, 3, 'One', 'ada', n, backlog
		FROM projects p, (VALUES (1, 1, false), (2, 1, true), (3, 2, false), (4, 3, false)) v (n, status, backlog)`)

	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tc := range []struct{ sql, want string }{
		{"SELECT string_agg(concat(status_id, in_backlog), ',' ORDER BY number) FROM issues", "1f,1t,2f,3f"},
		{"SELECT string_agg(concat_ws(':', id, name, category), ',' ORDER BY position) FROM statuses", "1:To Do:new,2:In Progress:indeterminate,3:Done:done"},
		{"INSERT INTO statuses (name, category, position) VALUES ('Ready', 'new', 4) RETURNING id::text", "10000"},
	} {
		var got string
		if err := db.QueryRow(ctx, tc.sql).Scan(&got); err != nil {
			t.Fatalf("%s: %v", tc.sql, err)
		}
		if got != tc.want {
			t.Errorf("%s = %q, want %q", tc.sql, got, tc.want)
		}
	}
	for _, sql := range []string{
		"INSERT INTO statuses (name, category, position) VALUES ('to do', 'new', 9)",
		"DELETE FROM statuses WHERE id = 1",
		"UPDATE issues SET status_id = 99",
	} {
		if _, err := db.Exec(ctx, sql); err == nil {
			t.Errorf("%s was accepted", sql)
		}
	}
}

func TestTrashMigration(t *testing.T) {
	t.Parallel()
	ctx, url := t.Context(), storetest.URL(t)
	old, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close(ctx)
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := old.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	run("CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())")
	for _, name := range files {
		if filepath.Base(name) >= "0037" {
			break
		}
		sql, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		run(string(sql))
		run("INSERT INTO schema_migrations (name) VALUES ($1)", filepath.ToSlash(name))
	}
	run("INSERT INTO users (account_id, email, display_name, password_hash) VALUES ('ada', 'ada@example.com', 'Ada Bello', '')")
	run(`INSERT INTO projects (key, name, lead_account_id, deleted_at) VALUES
		('LIVE', 'Live', 'ada', NULL), ('GONE', 'Gone', 'ada', now()), ('HALF', 'Half', 'ada', now())`)
	// The lead of an import becomes a member only when it finishes.
	run("INSERT INTO project_members (project_id, account_id, role_id) SELECT id, 'ada', 1 FROM projects WHERE key = 'GONE'")

	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var got string
	if err := db.QueryRow(ctx, "SELECT string_agg(key, ',') FROM projects WHERE import_unfinished").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "HALF" {
		t.Errorf("unfinished = %q", got)
	}
}

// Finished issues keep the resolution that people see, and no issue changes.
func TestResolutionsMigration(t *testing.T) {
	t.Parallel()
	ctx, url := t.Context(), storetest.URL(t)
	old, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close(ctx)
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := old.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	run("CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())")
	for _, name := range files {
		if strings.HasSuffix(name, "_resolutions.sql") {
			break
		}
		sql, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		run(string(sql))
		run("INSERT INTO schema_migrations (name) VALUES ($1)", filepath.ToSlash(name))
	}
	run("INSERT INTO users (account_id, email, display_name, password_hash) VALUES ('ada', 'ada@example.com', 'Ada Bello', '')")
	run("INSERT INTO statuses (id, name, category, position) VALUES (9, 'Shipped', 'done', 4)")
	run("INSERT INTO projects (key, name, lead_account_id, deleted_at) VALUES ('LIVE', 'Live', 'ada', NULL), ('GONE', 'Gone', 'ada', now())")
	run(`INSERT INTO issues (project_id, number, type_id, status_id, priority_id, summary, reporter_account_id, rank, updated_at)
		SELECT p.id, n, 1, status, 3, 'One', 'ada', n, '2026-01-01' FROM projects p, (VALUES (1, 1), (2, 2), (3, 3), (4, 9)) v (n, status)`)

	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tc := range []struct{ sql, want string }{
		{`SELECT string_agg(concat(p.key, i.number, r.name), ',' ORDER BY p.key DESC, i.number) FROM issues i JOIN projects p ON p.id = i.project_id
			JOIN issue_resolutions x ON x.issue_id = i.id JOIN resolutions r ON r.id = x.resolution_id`, "LIVE3Done,LIVE4Done,GONE3Done,GONE4Done"},
		{"SELECT count(*)::text FROM issues WHERE updated_at <> '2026-01-01'", "0"},
		{"SELECT count(*)::text FROM issue_changes", "0"},
		{"SELECT concat_ws(':', id, name, is_default) FROM resolutions", "1:Done:t"},
		{"INSERT INTO resolutions (name, position) VALUES ('Duplicate', 2) RETURNING id::text", "10000"},
	} {
		var got string
		if err := db.QueryRow(ctx, tc.sql).Scan(&got); err != nil {
			t.Fatalf("%s: %v", tc.sql, err)
		}
		if got != tc.want {
			t.Errorf("%s = %q, want %q", tc.sql, got, tc.want)
		}
	}
}

// What projects offer stays as it is, and new ones get epics and sub-tasks.
func TestEpicsMigration(t *testing.T) {
	t.Parallel()
	ctx, url := t.Context(), storetest.URL(t)
	old, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close(ctx)
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := old.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	run("CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())")
	for _, name := range files {
		if strings.HasSuffix(name, "_epics_subtasks.sql") {
			break
		}
		sql, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		run(string(sql))
		run("INSERT INTO schema_migrations (name) VALUES ($1)", filepath.ToSlash(name))
	}
	run("INSERT INTO users (account_id, email, display_name, password_hash) VALUES ('ada', 'ada@example.com', 'Ada Bello', '')")
	run("INSERT INTO issue_types (name) VALUES ('EPIC'), ('epic 2')")
	run("INSERT INTO issue_type_schemes (id, name) VALUES (50, 'Few'), (51, 'without epics and sub-tasks')")
	run("INSERT INTO issue_type_scheme_items (scheme_id, type_id, position) VALUES (50, 2, 1), (51, 2, 1)")
	run("UPDATE issue_type_scheme_items SET position = 9 WHERE scheme_id = 1 AND type_id = 1")
	run("UPDATE issue_type_schemes SET default_type_id = 2 WHERE id = 1")
	run(`INSERT INTO projects (key, name, lead_account_id, issue_type_scheme_id, deleted_at)
		VALUES ('LIVE', 'Live', 'ada', 1, NULL), ('GONE', 'Gone', 'ada', 1, now()), ('FEW', 'Few', 'ada', 50, NULL)`)

	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const types = "SELECT string_agg(type_id::text, ',' ORDER BY position) FROM issue_type_scheme_items i JOIN projects p ON p.issue_type_scheme_id = i.scheme_id WHERE p.key = "
	for _, tc := range []struct{ sql, want string }{
		{types + "'LIVE'", "2,3,1"},
		{types + "'GONE'", "2,3,1"},
		{types + "'FEW'", "2"},
		{"SELECT concat_ws(':', s.name, s.default_type_id) FROM issue_type_schemes s JOIN projects p ON p.issue_type_scheme_id = s.id WHERE p.key = 'LIVE'", "Without epics and sub-tasks 2:2"},
		{"SELECT string_agg(type_id::text, ',' ORDER BY position) FROM issue_type_scheme_items WHERE scheme_id = 1", "2,3,1,4,5"},
		{"SELECT string_agg(concat_ws(':', id, name, level), ',' ORDER BY id) FROM issue_types WHERE id IN (3, 4, 5)", "3:Story:0,4:Epic 3:1,5:Sub-task:-1"},
	} {
		var got string
		if err := db.QueryRow(ctx, tc.sql).Scan(&got); err != nil {
			t.Fatalf("%s: %v", tc.sql, err)
		}
		if got != tc.want {
			t.Errorf("%s = %q, want %q", tc.sql, got, tc.want)
		}
	}
}

// The default screen gets the components after the labels, wherever they are now, and
// then the versions after the components.
// Other screens and the version that open pages know stay as they are.
func TestComponentsMigration(t *testing.T) {
	t.Parallel()
	for fields, want := range map[string]string{
		`[{"key":"labels","create":false},{"key":"duedate"}]`: "labels,components,versions,fixVersions,duedate",
		`[{"key":"duedate"},{"key":"labels"}]`:                "duedate,labels,components,versions,fixVersions",
		`[{"key":"priority"},{"key":"duedate"}]`:              "priority,duedate,components,versions,fixVersions",
		`[]`:                                                  "components,versions,fixVersions",
	} {
		ctx, url := t.Context(), storetest.URL(t)
		old, err := pgx.Connect(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		run := func(sql string, args ...any) {
			t.Helper()
			if _, err := old.Exec(ctx, sql, args...); err != nil {
				t.Fatal(err)
			}
		}
		files, err := filepath.Glob("migrations/*.sql")
		if err != nil {
			t.Fatal(err)
		}
		run("CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())")
		for _, name := range files {
			if strings.HasSuffix(name, "_components.sql") {
				break
			}
			sql, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			run(string(sql))
			run("INSERT INTO schema_migrations (name) VALUES ($1)", filepath.ToSlash(name))
		}
		run("UPDATE screens SET fields = $1 WHERE id = 1", fields)
		run("INSERT INTO screens (name, fields) VALUES ('Short', $1)", fields)
		run("INSERT INTO users (account_id, email, display_name, password_hash) VALUES ('ada', 'ada@example.com', 'Ada Bello', '')")
		run("INSERT INTO projects (key, name, lead_account_id, deleted_at) VALUES ('LIVE', 'Live', 'ada', NULL), ('GONE', 'Gone', 'ada', now())")
		run("INSERT INTO screen_assignments SELECT id, '', 2 FROM projects WHERE key='LIVE'")
		run("INSERT INTO screen_assignments SELECT id, '2', 1 FROM projects WHERE key='LIVE'")
		if err := old.Close(ctx); err != nil {
			t.Fatal(err)
		}
		db, err := store.Open(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		const keys = "SELECT coalesce(string_agg(item->>'key', ',' ORDER BY place), '') FROM screens s, jsonb_array_elements(s.fields) WITH ORDINALITY AS f(item, place) WHERE s.name = "
		for _, tc := range []struct{ sql, want string }{
			{keys + "'Default'", want + ",timetracking"}, // from a later migration
			{"SELECT string_agg(concat(p.key, s.mappings->>'default',s.mappings->>'2'),',' ORDER BY p.key) FROM projects p JOIN type_screen_schemes s ON s.id=p.type_screen_scheme_id", "GONE1,LIVE21"},
			{"SELECT count(*)::text FROM screens WHERE jsonb_array_length(tabs)=1", "2"},
			{keys + "'Short'", strings.Trim(strings.ReplaceAll(","+want+",", ",components,versions,fixVersions,", ","), ",")},
			{"SELECT version::text FROM screen_revision", "1"},
			{"SELECT count(*)::text FROM components", "0"},
		} {
			var got string
			if err := db.QueryRow(ctx, tc.sql).Scan(&got); err != nil {
				t.Fatalf("%s: %v", tc.sql, err)
			}
			if got != tc.want {
				t.Errorf("%s = %q, want %q", tc.sql, got, tc.want)
			}
		}
	}
}

// Existing issues, contexts and screens keep their types, and no issue changes.
func TestIssueTypesMigration(t *testing.T) {
	t.Parallel()
	ctx, url := t.Context(), storetest.URL(t)
	old, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close(ctx)
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := old.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	run("CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())")
	for _, name := range files {
		if strings.HasSuffix(name, "_issue_types.sql") {
			break
		}
		sql, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		run(string(sql))
		run("INSERT INTO schema_migrations (name) VALUES ($1)", filepath.ToSlash(name))
	}
	run("INSERT INTO users (account_id, email, display_name, password_hash) VALUES ('ada', 'ada@example.com', 'Ada Bello', '')")
	run("INSERT INTO projects (key, name, lead_account_id, deleted_at) VALUES ('LIVE', 'Live', 'ada', NULL), ('GONE', 'Gone', 'ada', now())")
	run(`INSERT INTO issues (project_id, number, type_id, status_id, priority_id, summary, reporter_account_id, rank, updated_at)
		SELECT p.id, n, n, 1, 3, 'One', 'ada', n, '2026-01-01' FROM projects p, generate_series(1, 3) n`)
	run("INSERT INTO screen_assignments (project_id, type_id, screen_id) SELECT id, '2', 1 FROM projects")
	run("INSERT INTO custom_fields (name, kind) VALUES ('Size', 'textfield')")
	run("INSERT INTO field_contexts (field_id, all_projects, type_ids) SELECT id, true, '{3}' FROM custom_fields")

	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tc := range []struct{ sql, want string }{
		{"SELECT string_agg(concat(p.key, t.name), ',' ORDER BY p.key DESC, t.id) FROM issues i JOIN projects p ON p.id = i.project_id JOIN issue_types t ON t.id = i.type_id",
			"LIVETask,LIVEBug,LIVEStory,GONETask,GONEBug,GONEStory"},
		{"SELECT count(*)::text FROM issues WHERE updated_at <> '2026-01-01'", "0"},
		{"SELECT string_agg(DISTINCT issue_type_scheme_id::text, ',') FROM projects", "10000"},
		{"SELECT string_agg(type_id::text, ',' ORDER BY position) FROM issue_type_scheme_items WHERE scheme_id = 10000", "1,2,3"},
		{"SELECT count(*)::text FROM projects p JOIN type_screen_schemes s ON s.id=p.type_screen_scheme_id WHERE s.mappings->>'2'='1'", "2"},
		{"SELECT type_ids::text FROM field_contexts", "{3}"},
		{"INSERT INTO issue_types (name) VALUES ('Risk') RETURNING id::text", "10000"},
	} {
		var got string
		if err := db.QueryRow(ctx, tc.sql).Scan(&got); err != nil {
			t.Fatalf("%s: %v", tc.sql, err)
		}
		if got != tc.want {
			t.Errorf("%s = %q, want %q", tc.sql, got, tc.want)
		}
	}
	for _, sql := range []string{
		"INSERT INTO issue_types (name) VALUES ('TASK')",
		"DELETE FROM issue_types WHERE id = 1",
		"UPDATE issues SET type_id = 99",
		"UPDATE issue_type_schemes SET default_type_id = 10000",
	} {
		if _, err := db.Exec(ctx, sql); err == nil {
			t.Errorf("%s was accepted", sql)
		}
	}
}

// Comments that exist stay open, and deleting a role or group closes a comment.
func TestPrivateCommentsMigration(t *testing.T) {
	t.Parallel()
	ctx, url := t.Context(), storetest.URL(t)
	old, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close(ctx)
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := old.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	run("CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())")
	for _, name := range files {
		if strings.HasSuffix(name, "_private_comments.sql") {
			break
		}
		sql, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		run(string(sql))
		run("INSERT INTO schema_migrations (name) VALUES ($1)", filepath.ToSlash(name))
	}
	run("INSERT INTO users (account_id, email, display_name, password_hash) VALUES ('ada', 'ada@example.com', 'Ada Bello', '')")
	run("INSERT INTO projects (key, name, lead_account_id) VALUES ('DEMO', 'Demo', 'ada')")
	run(`INSERT INTO issues (project_id, number, type_id, status_id, priority_id, summary, reporter_account_id, rank)
		SELECT id, 1, 1, 1, 3, 'One', 'ada', 1 FROM projects`)
	run("INSERT INTO comments (issue_id, author_account_id, body, created_at) SELECT id, 'ada', '{}', now() FROM issues")

	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tc := range []struct{ sql, want string }{
		{"SELECT concat(visibility, role_id, group_id) FROM comments", ""},
		{"INSERT INTO roles (name, description) VALUES ('Quiet', '') RETURNING name", "Quiet"},
		{"INSERT INTO groups (name) VALUES ('Team') RETURNING name", "Team"},
		{`INSERT INTO comments (issue_id, author_account_id, body, created_at, visibility, role_id)
			SELECT i.id, 'ada', '{}', now(), 'role', r.id FROM issues i, roles r WHERE r.name = 'Quiet' RETURNING visibility`, "role"},
		{`INSERT INTO comments (issue_id, author_account_id, body, created_at, visibility, group_id)
			SELECT i.id, 'ada', '{}', now(), 'group', g.id FROM issues i, groups g WHERE g.name = 'Team' RETURNING visibility`, "group"},
		{"DELETE FROM roles WHERE name = 'Quiet' RETURNING name", "Quiet"},
		{"DELETE FROM groups WHERE name = 'Team' RETURNING name", "Team"},
		{"SELECT string_agg(concat(visibility, role_id, group_id), ',' ORDER BY id) FROM comments", ",role,group"},
	} {
		var got string
		if err := db.QueryRow(ctx, tc.sql).Scan(&got); err != nil {
			t.Fatalf("%s: %v", tc.sql, err)
		}
		if got != tc.want {
			t.Errorf("%s = %q, want %q", tc.sql, got, tc.want)
		}
	}
	// A role without its type would be open to everyone.
	if _, err := db.Exec(ctx, "UPDATE comments SET visibility = NULL, role_id = 1"); err == nil {
		t.Error("stored a role on an open comment")
	}
}

func TestSeveralProvidersMigration(t *testing.T) {
	t.Parallel()
	ctx, url := t.Context(), storetest.URL(t)
	old, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close(ctx)
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := old.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	run("CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())")
	for _, name := range files {
		if strings.HasSuffix(name, "_several_providers.sql") {
			break
		}
		sql, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		run(string(sql))
		run("INSERT INTO schema_migrations (name) VALUES ($1)", filepath.ToSlash(name))
	}
	run("INSERT INTO users (account_id, email, display_name, password_hash) VALUES ('ada', 'ada@example.com', 'Ada Bello', '')")
	run("INSERT INTO oidc_links VALUES ('https://one.example.org', '1', 'ada')")
	run("INSERT INTO oidc_attempts VALUES ('one', now() + interval '1 minute')")
	run("UPDATE sign_in_settings SET account_domains = '{example.org,example.com,example.org}'")

	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tc := range []struct{ sql, want string }{
		{"SELECT string_agg(domain || ' ' || provider, ',' ORDER BY domain) FROM account_domains", "example.com main,example.org main"},
		{"SELECT groups_provider FROM sign_in_settings", "main"},
		{"SELECT count(*)::text FROM oidc_attempts WHERE session_hash IS NULL", "1"},
		{"INSERT INTO oidc_links VALUES ('https://two.example.org', '1', 'ada') RETURNING account_id", "ada"},
		{"SELECT count(*)::text FROM oidc_links", "2"},
	} {
		var got string
		if err := db.QueryRow(ctx, tc.sql).Scan(&got); err != nil {
			t.Fatalf("%s: %v", tc.sql, err)
		}
		if got != tc.want {
			t.Errorf("%s = %q, want %q", tc.sql, got, tc.want)
		}
	}
	if _, err := db.Exec(ctx, "INSERT INTO oidc_links VALUES ('https://one.example.org', '2', 'ada')"); err == nil {
		t.Error("an account got two links to one provider")
	}
}

func TestBoardsMigration(t *testing.T) {
	t.Parallel()
	ctx, url := t.Context(), storetest.URL(t)
	old, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close(ctx)
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := old.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	run("CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())")
	for _, name := range files {
		if strings.HasSuffix(name, "_several_boards.sql") {
			break
		}
		sql, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		run(string(sql))
		run("INSERT INTO schema_migrations (name) VALUES ($1)", filepath.ToSlash(name))
	}
	run("INSERT INTO users (account_id, email, display_name, password_hash) VALUES ('ada', 'ada@example.com', 'Ada Bello', '')")
	run(`INSERT INTO projects (key, name, lead_account_id, deleted_at, board_columns) VALUES
		('LIVE', 'Live', 'ada', NULL, '[{"name":"Work","statuses":["1"]}]'), ('BIN', 'Bin', 'ada', now(), NULL), ('GONE', 'Gone', 'ada', NULL, NULL)`)
	run("INSERT INTO sprints (project_id, name) SELECT id, 'Week 1' FROM projects WHERE key = 'LIVE'")
	run("DELETE FROM projects WHERE key = 'GONE'") // its board had the number 3

	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tc := range []struct{ sql, want string }{
		{"SELECT string_agg(concat_ws(' ', b.id, p.key, b.name, b.columns->0->>'name'), ',' ORDER BY b.id) FROM boards b JOIN projects p ON p.id = b.project_id", "1 LIVE Work,2 BIN"},
		{"SELECT count(*)::text FROM sprints WHERE board_id IS NULL", "1"},
		{"INSERT INTO projects (key, name, lead_account_id) VALUES ('NEW', 'New', 'ada') RETURNING key", "NEW"},
		{"SELECT b.id::text FROM boards b JOIN projects p ON p.id = b.project_id WHERE p.key = 'NEW'", "4"},
	} {
		var got string
		if err := db.QueryRow(ctx, tc.sql).Scan(&got); err != nil {
			t.Fatalf("%s: %v", tc.sql, err)
		}
		if got != tc.want {
			t.Errorf("%s = %q, want %q", tc.sql, got, tc.want)
		}
	}
}

func TestCompilingQueriesIsOff(t *testing.T) {
	t.Parallel()
	for set, want := range map[string]string{"": "off", "on": "on"} {
		address, err := url.Parse(storetest.URL(t))
		if err != nil {
			t.Fatal(err)
		}
		if set != "" {
			q := address.Query()
			q.Set("jit", set)
			address.RawQuery = q.Encode()
		}
		db, err := store.Open(t.Context(), address.String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		var got string
		if err := db.QueryRow(t.Context(), "SHOW jit").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("jit %q in the address: got %s, want %s", set, got, want)
		}
	}
}

// Stars move to a table of their own, and nothing is shared at first.
func TestSharedFiltersMigration(t *testing.T) {
	t.Parallel()
	ctx, url := t.Context(), storetest.URL(t)
	old, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close(ctx)
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := old.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	run("CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())")
	for _, name := range files {
		if strings.HasSuffix(name, "_shared_filters.sql") {
			break
		}
		sql, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		run(string(sql))
		run("INSERT INTO schema_migrations (name) VALUES ($1)", filepath.ToSlash(name))
	}
	run(`INSERT INTO users (account_id, email, display_name, password_hash, administrator) VALUES
		('ada', 'ada@example.com', 'Ada Bello', '', true), ('mei', 'mei@example.com', 'Mei Tanaka', '', false)`)
	run("INSERT INTO filters (owner, name, favourite) VALUES ('ada', 'One', true), ('ada', 'Two', false), ('mei', 'Three', true)")

	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tc := range []struct{ sql, want string }{
		{"SELECT string_agg(f.name || ' ' || v.account_id, ',' ORDER BY f.id) FROM filter_favourites v JOIN filters f ON f.id = v.filter_id", "One ada,Three mei"},
		{"SELECT count(*)::text FROM visible_filters('ada')", "2"},
		{"SELECT count(*)::text FROM visible_filters('mei')", "1"},
		{"SELECT count(*)::text FROM users WHERE share_filters", "0"},
	} {
		var got string
		if err := db.QueryRow(ctx, tc.sql).Scan(&got); err != nil {
			t.Fatalf("%s: %v", tc.sql, err)
		}
		if got != tc.want {
			t.Errorf("%s = %q, want %q", tc.sql, got, tc.want)
		}
	}
}
