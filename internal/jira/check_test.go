package jira

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/occupysaas/gidora/internal/jira/jiratest"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

func fake(t *testing.T, h http.Handler) *Client {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	c, err := newClient(s.URL+"/", "ada@example.com", "private", true)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCheck(t *testing.T) {
	site := &jiratest.Site{Failures: []string{"drop", "429", "503"}}
	c := fake(t, site)
	file := filepath.Join(t.TempDir(), "people.csv")
	var out strings.Builder
	check := func() {
		t.Helper()
		out.Reset()
		if err := c.Check(t.Context(), []string{"SHOP", "DEMO"}, file, nil, &out); err != nil {
			t.Fatal(err)
		}
	}
	check()
	report := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{
		"SHOP-1, SHOP-3", "DEMO-1, DEMO-3", "Comes over", "Changes", "Stays behind",
		"Version references 4", "Sprints on Scrum boards 3", "Restricted comments 1", "Secured issues limited to project administrators 1",
		"Unsafe links removed 2", "Unsupported custom field values 1", "History items with author and date 101",
		"Missing issue numbers left unused 1", "Issues with priority changed to Medium 1", "Parents in other projects or at another level 1", "Links to other projects, added once both are imported 1", "Work logs 2", "Restricted work logs 1", "Votes (identities unchecked) 2", "Web links are only read", "Apps with a role in the project 1", "Direct role members subject to account matching 1",
		"Issues changed to Task with a type label 1", "Issues keeping their type 1", "Files (contents unchecked) 1", "Watches (identities unchecked) 1",
		"People without an email address 1", "Comments 1", "Custom field values 5", "Statuses by name and category 2",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "Chat") || strings.Contains(out.String(), "@") || site.CommentRequests.Load() != 4 {
		t.Fatal("address in report or wrong number of comment pages")
	}
	read := func() string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("people file isn't private")
	}
	data := read()
	if strings.Contains(data, "chat") || !strings.Contains(data, "mei,'=Mei Tanaka,,false") || strings.Count(data, "ada@example.com") != 1 {
		t.Fatal("wrong CSV")
	}
	edited := strings.Replace(data, ",,false", ",mei@example.com,false", 1) + "extra,Extra,,true\n"
	if err := os.WriteFile(file, []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	check()
	if !strings.Contains(read(), "mei@example.com") || !strings.Contains(read(), "extra,Extra,,true") {
		t.Fatal("lost edits")
	}
	if err := os.WriteFile(file, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if c.Check(t.Context(), []string{"SHOP"}, file, nil, io.Discard) == nil || read() != "broken" {
		t.Fatal("replaced invalid file")
	}
}

func TestSafety(t *testing.T) {
	for _, s := range []string{"http://127.0.0.1", "https://a:b@example.org", "https://example.org:443", "https://example.org:", "https://example.org?", "https://example.org#", "https://example.org//", "https://example.org/%2f", "https://example.org\\@other.org"} {
		if _, err := New(s, "ada@example.com", "private"); err == nil {
			t.Error("accepted invalid site")
		}
	}
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("followed redirect") }))
	defer other.Close()
	for _, failure := range []string{"401", "403", "404", "broken", "redirect"} {
		c := fake(t, &jiratest.Site{Failures: []string{failure}, Redirect: other.URL})
		err := c.Check(t.Context(), []string{"SHOP"}, "", nil, io.Discard)
		if err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "@") {
			t.Errorf("unsafe error for %s", failure)
		}
	}
	if retryAfter("9999999999", 0) != 5*time.Minute || retryAfter("bad", 2) != 4*time.Second {
		t.Fatal("wrong retry delay")
	}
	date := time.Now().Add(time.Minute).UTC().Format(http.TimeFormat)
	if d := retryAfter(date, 0); d <= 0 || d > time.Minute {
		t.Fatal(d)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(wait(ctx, time.Hour), context.Canceled) {
		t.Error("wait ignored cancellation")
	}
}

func TestDatabase(t *testing.T) {
	db := storetest.New(t)
	ctx := t.Context()
	if _, err := db.Exec(ctx, `INSERT INTO users(email,display_name,password_hash,administrator) VALUES ('ADA@example.com','Ada Bello','',true);
 UPDATE statuses SET category='done' WHERE name='To Do'`); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	c := fake(t, &jiratest.Site{})
	if err := c.Check(ctx, []string{"SHOP"}, "", db, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"existing account: ada", "different category: To Do", "key is free"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
	if _, err := db.Exec(ctx, "DELETE FROM schema_migrations"); err != nil {
		t.Fatal(err)
	}
	if err := c.Check(ctx, []string{"SHOP"}, "", db, &out); err == nil || !strings.Contains(err.Error(), "schema") {
		t.Fatal("accepted stale schema")
	}
	var n int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&n); err != nil || n != 0 {
		t.Fatal("ran migrations")
	}
}

func TestPeopleChangedDuringCheck(t *testing.T) {
	file := filepath.Join(t.TempDir(), "people.csv")
	all, before, err := readPeople(file)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, []byte("new file"), 0600); err != nil {
		t.Fatal(err)
	}
	if all.save(file, before) == nil {
		t.Fatal("overwrote a new file")
	}
	for _, name := range []string{" +1", "-1", "=1", "@x", "\tdata", "a\nb"} {
		guarded := safeCell(name)
		if guarded != "'"+name || safeCell(guarded) != guarded {
			t.Error("unsafe or unstable name")
		}
	}
}

func TestFindings(t *testing.T) {
	r := report{findings: map[string]*finding{}, people: people{}}
	for _, key := range []string{"SHOP-1", "SHOP-1", "SHOP-2", "SHOP-3", "SHOP-4", "SHOP-5", "SHOP-6"} {
		r.document(key, []byte(`{"type":"doc","version":1,"content":[{"type":"text","text":""}]}`))
	}
	f := r.findings["Documents needing repair"]
	if f == nil || f.count != 7 || len(f.keys) != 5 || f.keys[4] != "SHOP-5" {
		t.Fatal("wrong count or examples")
	}
	r.comment("SHOP-1", Comment{JsdPublic: new(false)})
	if r.findings["Restricted comments"] == nil || f.count != 7 {
		t.Fatal("inspected a private comment")
	}
	type limit = visibility
	r.limits = limits{"role/quiet": "7", "group/team": "8"}
	quiet := &limit{Type: "role", Value: "Quiet"}
	for _, tc := range []struct {
		comment Comment
		leaves  bool
	}{
		{Comment{}, false},
		{Comment{Visibility: quiet}, false},
		{Comment{Visibility: &limit{Type: "group", Value: "TEAM"}}, false},
		{Comment{Visibility: &limit{Type: "group", Value: "Quiet"}}, true},
		{Comment{Visibility: &limit{Type: "role", Value: "Other"}}, true},
		{Comment{Visibility: &limit{}}, true},
		{Comment{Visibility: quiet, JsdPublic: new(false)}, true},
	} {
		if got := r.leaves(tc.comment); got != tc.leaves {
			t.Errorf("leaves(%+v) = %t", tc.comment, got)
		}
	}
}

func TestReadLimits(t *testing.T) {
	site := &jiratest.Site{Failures: []string{"429", "503", "429", "503"}}
	c := fake(t, site)
	if err := c.read(t.Context(), platform+"issue", nil, struct{}{}, nil); err == nil || site.Requests.Load() != 0 {
		t.Fatal("allowed an issue write")
	}
	if err := c.Check(t.Context(), []string{"SHOP OR 1=1"}, "", nil, io.Discard); err == nil || site.Requests.Load() != 0 {
		t.Fatal("allowed a JQL expression")
	}
	if err := c.Check(t.Context(), []string{"SHOP"}, "", nil, io.Discard); err == nil || site.Requests.Load() != 4 {
		t.Fatal("wrong retry limit")
	}
	c = fake(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"issues":[],"nextPageToken":"again"}`)
	}))
	if err := c.Issues(t.Context(), "SHOP", func([]Issue) error { return nil }); !errors.Is(err, invalid) {
		t.Fatal("accepted a repeated token")
	}
}

func TestPartialAccess(t *testing.T) {
	site := &jiratest.Site{}
	c := fake(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == boards || strings.HasSuffix(r.URL.Path, "/roledetails") {
			w.WriteHeader(403)
			return
		}
		site.ServeHTTP(w, r)
	}))
	var out strings.Builder
	if err := c.Check(t.Context(), []string{"SHOP"}, "", nil, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Membership is incomplete", "boards or sprints", "SHOP-3"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
	if err := c.Check(t.Context(), []string{"OTHER"}, "", nil, io.Discard); !errors.Is(err, missing) {
		t.Error("accepted an invisible project")
	}
}

func TestPeopleFromSpreadsheets(t *testing.T) {
	for _, data := range []string{
		"\ufeffaccount ID,name,email,active in Jira\r\n1,Mei Tanaka,mei@example.com,TRUE\r\n",
		"\ufeffaccount ID;name;email;active in Jira\r\n1;Mei Tanaka;mei@example.com;TRUE\r\n",
	} {
		file := filepath.Join(t.TempDir(), "people.csv")
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		all, _, err := readPeople(file)
		if err != nil {
			t.Fatal(err)
		}
		if p := all["1"]; p.DisplayName != "Mei Tanaka" || p.EmailAddress != "mei@example.com" || p.Active == nil || !*p.Active {
			t.Errorf("read %+v from %q", p, data)
		}
	}
}
