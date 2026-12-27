package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/store"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

// An existing database gains the property tables with its data unchanged, and
// deleting a thing deletes its properties.
func TestPropertiesMigration(t *testing.T) {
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
		if strings.HasSuffix(name, "_properties.sql") {
			break
		}
		sql, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		run(string(sql))
		run("INSERT INTO schema_migrations (name) VALUES ($1)", filepath.ToSlash(name))
	}
	run("INSERT INTO users (account_id, email, display_name, password_hash) VALUES ('ada', 'ada@example.com', 'Ada Bello', ''), ('bob', 'bob@example.com', 'Bob Stone', '')")
	run("INSERT INTO projects (key, name, lead_account_id) VALUES ('DEMO', 'Demo', 'ada')")
	run("INSERT INTO boards (project_id) SELECT id FROM projects")
	run("INSERT INTO sprints (project_id, name) SELECT id, 'Week 1' FROM projects")
	run(`INSERT INTO issues (project_id, number, type_id, status_id, priority_id, summary, reporter_account_id, rank)
		SELECT id, 1, 1, 1, 3, 'One', 'ada', 1 FROM projects`)
	run("INSERT INTO comments (issue_id, author_account_id, body, created_at) SELECT id, 'ada', '{}', now() FROM issues")
	run("INSERT INTO issue_types (name) VALUES ('Risk')")

	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// Every table is there and starts empty.
	for _, table := range []string{"issue_properties", "comment_properties", "project_properties", "board_properties", "sprint_properties", "user_properties", "issue_type_properties"} {
		var n int
		if err := db.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		if n != 0 {
			t.Errorf("%s has %d rows", table, n)
		}
	}

	// A value can be written once for each thing.
	for _, sql := range []string{
		`INSERT INTO issue_properties (issue_id, key, value, set_by) SELECT id, 'k', '{"a":1}', 'ada' FROM issues`,
		`INSERT INTO comment_properties (comment_id, key, value, set_by) SELECT id, 'k', '{"a":1}', 'ada' FROM comments`,
		`INSERT INTO project_properties (project_id, key, value, set_by) SELECT id, 'k', '{"a":1}', 'ada' FROM projects`,
		`INSERT INTO board_properties (board_id, key, value, set_by) SELECT id, 'k', '{"a":1}', 'ada' FROM boards`,
		`INSERT INTO sprint_properties (sprint_id, key, value, set_by) SELECT id, 'k', '{"a":1}', 'ada' FROM sprints`,
		`INSERT INTO user_properties (account_id, key, value, set_by) VALUES ('bob', 'k', '{"a":1}', 'ada')`,
		`INSERT INTO issue_type_properties (type_id, key, value, set_by) SELECT id, 'k', '{"a":1}', 'ada' FROM issue_types WHERE name = 'Risk'`,
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if _, err := db.Exec(ctx, "INSERT INTO issue_properties (issue_id, key, value, set_by) SELECT id, 'k', '2', 'ada' FROM issues"); err == nil {
		t.Error("a second value for the same key was accepted")
	}

	// Deleting a thing removes its properties, directly or through its parents.
	for _, sql := range []string{"DELETE FROM issues", "DELETE FROM projects", "DELETE FROM users WHERE account_id = 'bob'", "DELETE FROM issue_types WHERE name = 'Risk'"} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for _, table := range []string{"issue_properties", "comment_properties", "project_properties", "board_properties", "sprint_properties", "user_properties", "issue_type_properties"} {
		var n int
		if err := db.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		if n != 0 {
			t.Errorf("%s has %d rows after its things are gone", table, n)
		}
	}
}
