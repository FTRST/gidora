package demo

import (
	"embed"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/server"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

const password = "correct horse battery"

func signIn(t *testing.T, db *pgxpool.Pool, email, password string) (*client, error) {
	t.Helper()
	site, err := server.New(server.Config{App: embed.FS{}, DB: db})
	if err != nil {
		t.Fatal(err)
	}
	c := &client{site: site}
	return c, c.send(t.Context(), "POST", "/rest/gidora/1/session", object{"email": email, "password": password}, nil)
}

func count(t *testing.T, db *pgxpool.Pool, from string) (n int) {
	t.Helper()
	if err := db.QueryRow(t.Context(), "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestLoad(t *testing.T) {
	t.Parallel()
	db := storetest.New(t)
	if err := Load(t.Context(), db, password, false); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, "users"); n != len(people) {
		t.Errorf("%d accounts, want %d", n, len(people))
	}
	for _, p := range projects {
		lead, err := signIn(t, db, p.lead, password)
		if err != nil {
			t.Fatal(err)
		}
		var first struct {
			Fields struct {
				Summary string
				Status  struct {
					StatusCategory struct{ Key metadata.Category }
				}
			}
		}
		if err := lead.send(t.Context(), "GET", "/rest/api/3/issue/"+p.key+"-1", nil, &first); err != nil {
			t.Fatal(err)
		}
		if first.Fields.Summary != p.issues[0].summary || first.Fields.Status.StatusCategory.Key != p.issues[0].status {
			t.Errorf("%s-1 = %+v", p.key, first.Fields)
		}
	}
	for from, want := range map[string]int{"issue_links": 8, "components": 5, "issue_components": 7, "versions": 3, "issue_versions": 7, "comments": 8, "issues WHERE in_backlog": 6, "issues WHERE parent_id IS NOT NULL": 4} {
		if n := count(t, db, from); n != want {
			t.Errorf("%d %s, want %d", n, from, want)
		}
	}
	// Projects stay private in the demo too.
	outsider, err := signIn(t, db, greta, password)
	if err != nil {
		t.Fatal(err)
	}
	if err := outsider.send(t.Context(), "GET", "/rest/api/3/project/CAFE", nil, nil); err == nil {
		t.Error("someone who isn't a member can see a project")
	}

	if err := Load(t.Context(), db, password, false); !errors.Is(err, ErrLoaded) {
		t.Errorf("loading twice = %v, want %v", err, ErrLoaded)
	}
}

func TestReset(t *testing.T) {
	t.Parallel()
	db := storetest.New(t)
	if err := Load(t.Context(), db, password, false); err != nil {
		t.Fatal(err)
	}
	issues := count(t, db, "issues")
	admin, err := signIn(t, db, ada, password)
	if err != nil {
		t.Fatal(err)
	}
	if err := admin.send(t.Context(), "POST", "/rest/api/3/project", object{"key": "MORE", "name": "More"}, nil); err != nil {
		t.Fatal(err)
	}

	const other = "another long password"
	if err := Load(t.Context(), db, other, true); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, "projects"); n != len(projects) {
		t.Errorf("%d projects after a reset, want %d", n, len(projects))
	}
	if n := count(t, db, "issues"); n != issues {
		t.Errorf("%d issues after a reset, want %d", n, issues)
	}
	if _, err := signIn(t, db, ada, password); err == nil {
		t.Error("the old password still works")
	}
	if _, err := signIn(t, db, ada, other); err != nil {
		t.Error(err)
	}

	if _, err := auth.AddUser(t.Context(), db, auth.User{Email: "you@example.com", DisplayName: "You"}, password); err != nil {
		t.Fatal(err)
	}
	if err := Load(t.Context(), db, password, true); !errors.Is(err, ErrOthers) {
		t.Errorf("reset with another account = %v, want %v", err, ErrOthers)
	}
	if n := count(t, db, "issues"); n != issues {
		t.Errorf("%d issues after a refused reset, want %d", n, issues)
	}
}

func TestRealDataIsSafe(t *testing.T) {
	t.Parallel()
	db := storetest.New(t)
	// Also with an address that the demo uses.
	if _, err := auth.AddUser(t.Context(), db, auth.User{Email: ada, DisplayName: "Ada"}, password); err != nil {
		t.Fatal(err)
	}
	if err := Load(t.Context(), db, password, false); !errors.Is(err, ErrNotEmpty) {
		t.Errorf("load = %v, want %v", err, ErrNotEmpty)
	}
	if err := Load(t.Context(), db, password, true); !errors.Is(err, ErrNotDemo) {
		t.Errorf("reset = %v, want %v", err, ErrNotDemo)
	}
	if n := count(t, db, "users"); n != 1 {
		t.Errorf("%d accounts, want 1", n)
	}
	if n := count(t, db, "pg_tables WHERE tablename = 'demo_accounts'"); n != 0 {
		t.Error("a refused demo left its table behind")
	}
}

func TestResetRepairsAFailedLoad(t *testing.T) {
	t.Parallel()
	db := storetest.New(t)
	// The accounts need at least 12 characters, so this stops after the check.
	if err := Load(t.Context(), db, "short", false); err == nil {
		t.Fatal("a short password was accepted")
	}
	if err := Load(t.Context(), db, password, true); err != nil {
		t.Error(err)
	}
}

// Deleted types don't come back with a reset.
func TestLoadWithoutEpics(t *testing.T) {
	t.Parallel()
	db := storetest.New(t)
	if _, err := db.Exec(t.Context(), "DELETE FROM issue_type_scheme_items WHERE type_id IN (SELECT id FROM issue_types WHERE level <> 0)"); err != nil {
		t.Fatal(err)
	}
	if err := Load(t.Context(), db, password, false); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, "issues i JOIN issue_types t ON t.id = i.type_id WHERE t.level <> 0"); n != 0 {
		t.Errorf("%d epics and sub-tasks, want 0", n)
	}
}

func TestLoadWithOtherStatusNames(t *testing.T) {
	t.Parallel()
	db := storetest.New(t)
	if _, err := db.Exec(t.Context(), "UPDATE statuses SET name = 'Shipped' WHERE name = 'Done'"); err != nil {
		t.Fatal(err)
	}
	if err := Load(t.Context(), db, password, false); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, "issues i JOIN statuses s ON s.id = i.status_id WHERE s.name = 'Shipped'"); n == 0 {
		t.Error("no issue is done")
	}
}
