package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/store"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

func TestLowercaseEmails(t *testing.T) {
	t.Parallel()
	s, _, mei, outsider, _ := newIssueSite(t)
	ada := s.signIn("ADA@EXAMPLE.COM")
	const body = `{"emailAddress":"NEW@Example.com","products":[]}`
	mei.want(403, "POST", userPath, body)
	got := ada.want(201, "POST", userPath, body)
	equal(t, "saved address", got.at("emailAddress"), "new@example.com")
	ada.want(400, "POST", userPath, `{"emailAddress":"new@example.com","products":[]}`)
	ada.want(400, "POST", userPath, `{"emailAddress":"a\u0000b@example.com","products":[]}`)
	equal(t, "hidden address", mei.names("/user/search?query=ADA%40EXAMPLE"), "")
	outsider.want(404, "GET", userPath+"?accountId="+s.mei, "")
}

func checkScimEmails(t *testing.T, s *site) {
	s.serve(fakeProvider(t, ""))
	s.ada = s.addUser("Admin@Example.com", "Ada Bello", true)
	admin := s.signIn("ADMIN@EXAMPLE.COM")
	main := s.bearer(admin.scimToken("main", false))
	got := main.want(201, "POST", scimUsers, `{"userName":"NEW@Example.com"}`)
	equal(t, "login", got.at("userName"), "new@example.com")
	equal(t, "fallback", got.at("emails", 0, "value"), "new@example.com")
	id := got.at("id").(string)
	path := scimUsers + "/" + id
	admin.want(200, "POST", peoplePath+"/"+id+"/link", "")
	const hasLink = "SELECT (reset_hash IS NOT NULL)::text FROM users WHERE account_id=$1"
	main.want(200, "PATCH", path, patch(`{"op":"replace","path":"userName","value":"New@EXAMPLE.COM"}`))
	equal(t, "case change keeps link", s.one(hasLink, id), "true")
	got = main.want(200, "PATCH", path, patch(
		`{"op":"replace","path":"emails[value eq \"NEW@example.com\"].value","value":"First@Example.com"}`))
	equal(t, "address change invalidates link", s.one(hasLink, id), "false")
	equal(t, "match fallback", got.at("emails", 0, "value"), "first@example.com")
	got = main.want(200, "PATCH", path, patch(
		`{"op":"replace","path":"userName","value":"Mixed"}`,
		`{"op":"replace","path":"emails","value":[{"value":"One@Example.com"}]}`,
		`{"op":"replace","path":"emails[value eq \"ONE@example.com\"].value","value":"Two@Example.com"}`))
	equal(t, "identifier", got.at("userName"), "Mixed")
	equal(t, "address", got.at("emails", 0, "value"), "two@example.com")
	equal(t, "match", main.want(200, "GET", filtered(scimUsers, `emails.value eq "TWO@example.com"`), "").at("totalResults"), 1.0)
	equal(t, "private address", s.one(`SELECT count(*)::text FROM audit_entries WHERE changes::text LIKE '%@%'`), "0")
	equal(t, "recorded change", s.one(`SELECT count(*)::text FROM audit_entries
		WHERE object_type='users' AND object_id=$1 AND changes @> '[{"fieldName":"email"}]'`, id), "2")
}

func TestLowercaseEmailMigration(t *testing.T) {
	for _, base := range []string{"text", "citext"} {
		t.Run(base, func(t *testing.T) {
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
			if base == "citext" {
				var available bool
				if err := old.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pg_available_extensions WHERE name='citext')").Scan(&available); err != nil {
					t.Fatal(err)
				}
				if !available {
					if os.Getenv("GITHUB_ACTIONS") == "true" {
						t.Fatal("CI needs citext")
					}
					t.Skip("citext unavailable")
				}
				run("CREATE SCHEMA extras; CREATE EXTENSION citext SCHEMA extras")
			}
			files, err := filepath.Glob("../store/migrations/*.sql")
			if err != nil {
				t.Fatal(err)
			}
			run("CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())")
			for _, name := range files {
				if strings.HasSuffix(name, "_lowercase_emails.sql") {
					break
				}
				sql, err := os.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				run(string(sql))
				run("INSERT INTO schema_migrations (name) VALUES ($1)", "migrations/"+filepath.Base(name))
			}
			run(`INSERT INTO users(account_id,email,display_name,password_hash) VALUES ('ada','Ada@Example.com','Ada Bello','');
				INSERT INTO scim_users(account_id,provider,user_name) VALUES ('ada','main','ADA@example.com');
				INSERT INTO jira_run(id,owner,site,email,started_by,step,importing,projects,people)
				VALUES ('run',1,'','ADA@Example.com','ada','checked',false,'[]','{"A":{"EmailAddress":"MEI@example.com","DisplayName":"Mei"}}');
				CREATE TABLE demo_accounts(email text PRIMARY KEY);
				INSERT INTO demo_accounts VALUES ('ADA@example.com'),('ada@example.com')`)
			if base == "text" {
				run(`DROP INDEX users_email;
					INSERT INTO users(account_id,email,display_name,password_hash) VALUES ('other','ada@example.com','Other','')`)
				if db, err := store.Open(ctx, url); err == nil {
					db.Close()
					t.Fatal("merged accounts")
				} else if !strings.Contains(err.Error(), "users") || strings.Contains(err.Error(), "@") {
					t.Fatal("expected a collision naming only the table")
				}
				run("DELETE FROM users WHERE account_id='other'; CREATE UNIQUE INDEX users_email ON users(lower(email))")
			}
			db, err := store.Open(ctx, url)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(db.Close)
			s := site{t: t, db: db}
			equal(t, "base", s.one("SELECT b.typname FROM pg_type d JOIN pg_type b ON b.oid=d.typbasetype WHERE d.oid='email_address'::regtype"), base)
			equal(t, "account", s.one("SELECT email::text FROM users WHERE email_matches(email,$1)", "ADA@EXAMPLE.COM"), "ada@example.com")
			equal(t, "SCIM", s.one("SELECT user_name FROM scim_users"), "ada@example.com")
			equal(t, "import", s.one("SELECT email::text FROM jira_run"), "ada@example.com")
			equal(t, "people", s.one("SELECT people->'A'->>'EmailAddress' FROM jira_run"), "mei@example.com")
			equal(t, "demo", s.one("SELECT string_agg(email::text, ',') FROM demo_accounts"), "ada@example.com")
			equal(t, "batch", s.one(`SELECT account_id FROM users u JOIN unnest($1::text[]) a(address)
				ON email_matches(u.email, a.address)`, []string{"ADA@Example.com"}), "ada")
			run("SET enable_seqscan = off")
			var plan string
			if err := old.QueryRow(ctx, `EXPLAIN (FORMAT JSON) SELECT account_id FROM users
				WHERE email_matches(email, 'ADA@example.com')`).Scan(&plan); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(plan, "users_email") || !strings.Contains(plan, "Index Cond") {
				t.Errorf("lookup did not use users_email: %s", plan)
			}
			equal(t, "import update", s.one(`UPDATE jira_run SET email='New@Example.com',
				people='{"B":{"EmailAddress":"NEW@Example.com","DisplayName":"Ada"}}'
				RETURNING concat_ws(',',email::text, people->'B'->>'EmailAddress', people->'B'->>'DisplayName')`),
				"new@example.com,new@example.com,Ada")
			equal(t, "demo insert", s.one("INSERT INTO demo_accounts VALUES ('New@Example.com') RETURNING email::text"), "new@example.com")
			equal(t, "update", s.one("UPDATE users SET email=$1 RETURNING email::text", "MEI@Example.com"), "mei@example.com")
			equal(t, "insert", s.one("INSERT INTO users(email,display_name,password_hash) VALUES ($1,'Ada Bello','') RETURNING email::text", "ADA@example.com"), "ada@example.com")
			if _, err := db.Exec(ctx, "UPDATE users SET email='ADA@example.com' WHERE account_id='ada'"); err == nil {
				t.Fatal("accepted duplicate")
			}
			checkScimEmails(t, &s)
		})
	}
}
