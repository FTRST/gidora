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

func TestReportHistoryMigration(t *testing.T) {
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
		if strings.HasSuffix(name, "_report_history.sql") {
			break
		}
		sql, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		run(string(sql))
		run("INSERT INTO schema_migrations (name) VALUES ($1)", filepath.ToSlash(name))
	}
	run("INSERT INTO statuses (id, name, category, position) VALUES (9, 'Shipped', 'done', 4)")

	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	run("INSERT INTO statuses (id, name, category, position) VALUES (10, 'Later', 'new', 5)")
	run("UPDATE statuses SET category = 'new' WHERE id = 9")
	run("UPDATE statuses SET category = category, name = 'Sent' WHERE id = 9")
	run("DELETE FROM statuses WHERE id = 9")
	for id, want := range map[int]string{1: "new always", 9: "done always, new since", 10: "new always"} {
		var got string
		if err := db.QueryRow(ctx, `SELECT string_agg(category || CASE since WHEN '-infinity' THEN ' always' ELSE ' since' END, ', ' ORDER BY since)
			FROM status_categories WHERE status_id = $1`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("status %d: %s, want %s", id, got, want)
		}
	}
}
