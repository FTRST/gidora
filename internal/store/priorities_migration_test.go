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

func TestA10PrioritiesMigration(t *testing.T) {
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
		if strings.HasSuffix(name, "_priorities.sql") {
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
	run(`INSERT INTO issue_changes (issue_id, author_account_id, created_at, items)
		SELECT max(id), 'ada', '2026-01-02', '[{"field":"priority","from":"3","fromString":"Medium","to":"2","toString":"High"}]'::jsonb FROM issues`)

	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tc := range []struct{ sql, want string }{
		{"SELECT string_agg(concat(key, ':', id, ':', name, ':', colour), ',' ORDER BY key DESC) FROM (SELECT DISTINCT p.key, pr.id, pr.name, pr.colour FROM projects p JOIN issues i ON i.project_id = p.id JOIN priorities pr ON pr.id = i.priority_id) x",
			"LIVE:3:Medium:#b54708,GONE:3:Medium:#b54708"},
		{"SELECT count(*)::text FROM issues WHERE updated_at <> '2026-01-01'", "0"},
		{"SELECT string_agg(DISTINCT priority_scheme_id::text, ',') FROM projects", "1"},
		{"SELECT string_agg(pr.id::text, ',' ORDER BY pr.position) FROM priority_scheme_items i JOIN priorities pr ON pr.id = i.priority_id WHERE i.scheme_id = 1", "1,2,3,4,5"},
		{"SELECT coalesce(default_priority_id::text, '') FROM priority_schemes WHERE id = 1", "3"},
		{"SELECT (items->0->>'field') || ':' || (items->0->>'fromString') || '>' || (items->0->>'toString') FROM issue_changes", "priority:Medium>High"},
		{"INSERT INTO priorities (name, colour, position) VALUES ('Risk', '#000', 99) RETURNING id::text", "10000"},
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
		"INSERT INTO priorities (name, colour, position) VALUES ('MEDIUM', '#000', 99)",
		"UPDATE issues SET priority_id = 99",
		"UPDATE priority_schemes SET default_priority_id = 10000",
	} {
		if _, err := db.Exec(ctx, sql); err == nil {
			t.Errorf("%s was accepted", sql)
		}
	}
}
