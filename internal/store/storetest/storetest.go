// Package storetest gives tests a database of their own.
package storetest

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/store"
)

// URL creates an empty database, dropped when the test ends, and returns its
// address. GIDORA_TEST_DATABASE_URL names a server where databases may be
// created. Without it the test fails, so that CI can't skip these tests.
func URL(t *testing.T) string {
	t.Helper()
	server := os.Getenv("GIDORA_TEST_DATABASE_URL")
	if server == "" {
		t.Fatal("GIDORA_TEST_DATABASE_URL is not set. These tests run in GitHub Actions: see CONTRIBUTING.md.")
	}
	u, err := url.Parse(server)
	if err != nil {
		t.Fatal("GIDORA_TEST_DATABASE_URL is not a URL")
	}
	name := "test_" + strings.ToLower(rand.Text())
	admin := func(sql string) {
		ctx := context.Background() // t.Context() has ended when Cleanup runs
		conn, err := pgx.Connect(ctx, server)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close(ctx) }()
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	admin("CREATE DATABASE " + name)
	t.Cleanup(func() { admin("DROP DATABASE " + name + " WITH (FORCE)") })
	u.Path = "/" + name
	return u.String()
}

// New returns a new, migrated database.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	db, err := store.Open(t.Context(), URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}
