// Command browser runs one isolated instance for the Jira browser spec.
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/jira"
	"github.com/occupysaas/gidora/internal/jira/jiratest"
	"github.com/occupysaas/gidora/internal/server"
	"github.com/occupysaas/gidora/internal/store"
	"github.com/occupysaas/gidora/web"
)

type transport struct{ site jiratest.Site }

func (t *transport) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	t.site.ServeHTTP(w, r)
	return w.Result(), nil
}

func main() {
	ctx := context.Background()
	input := bufio.NewReader(os.Stdin)
	password, err := input.ReadString('\n')
	if err != nil {
		panic("missing test password")
	}
	address := os.Getenv("GIDORA_DATABASE_URL")
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		panic("missing test database")
	}
	conn, err := pgx.Connect(ctx, address)
	if err != nil {
		panic("cannot open test database")
	}
	defer conn.Close(ctx)
	schema := "jira_" + strings.ToLower(rand.Text())
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		panic("cannot create test schema")
	}
	defer conn.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := store.Open(ctx, u.String())
	if err != nil {
		panic("cannot migrate test schema")
	}
	defer db.Close()
	_, err = auth.AddUser(ctx, db, auth.User{Email: "ada@example.com", DisplayName: "Ada Bello", Administrator: true}, strings.TrimSpace(password))
	if err != nil {
		panic("cannot add administrator")
	}
	runner := &jira.Runner{Transport: &transport{}}
	h, err := server.New(server.Config{App: web.Dist(), DB: db, FileLimit: 1 << 20, Jira: runner})
	if err != nil {
		panic("cannot start test server")
	}
	defer runner.Shutdown(ctx)
	srv := httptest.NewServer(h)
	defer srv.Close()
	fmt.Println(srv.URL)
	_, _ = io.Copy(io.Discard, input)
}
