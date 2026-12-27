package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

const password = "correct horse battery"

// fileLimit is the largest attachment that a site takes.
const fileLimit = 1 << 20

// site is a running server with an administrator, Ada, and a member, Mei.
type site struct {
	t        *testing.T
	url      string
	db       *pgxpool.Pool
	ada, mei string // account IDs
}

func newSite(t *testing.T) *site {
	t.Helper()
	db := storetest.New(t)
	handler, err := New(Config{App: fstest.MapFS{}, DB: db, FileLimit: fileLimit})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	s := &site{t: t, url: srv.URL, db: db}
	s.ada = s.addUser("ada@example.com", "Ada Bello", true)
	s.mei = s.addUser("mei@example.com", "Mei Tanaka", false)
	return s
}

func (s *site) addUser(email, name string, admin bool) string {
	s.t.Helper()
	id, err := auth.AddUser(s.t.Context(), s.db, auth.User{Email: email, DisplayName: name, Administrator: admin}, password)
	if err != nil {
		s.t.Fatal(err)
	}
	return id
}

// client sends requests as one person.
type client struct {
	site   *site
	http   *http.Client
	header http.Header
}

func (s *site) anonymous() *client {
	jar, _ := cookiejar.New(nil)
	return &client{site: s, http: &http.Client{Jar: jar}, header: http.Header{}}
}

func (s *site) signIn(email string) *client {
	s.t.Helper()
	c := s.anonymous()
	c.want(200, "POST", "/rest/gidora/1/session", fmt.Sprintf(`{"email":%q,"password":%q}`, email, password))
	return c
}

func (s *site) withToken(email, token string) *client {
	c := s.anonymous()
	r := http.Request{Header: c.header}
	r.SetBasicAuth(email, token)
	return c
}

type reply struct {
	t    *testing.T
	body any
}

// at follows map keys and list positions into the answer.
func (r reply) at(path ...any) any {
	r.t.Helper()
	value := r.body
	for _, step := range path {
		switch step := step.(type) {
		case string:
			object, ok := value.(map[string]any)
			if !ok {
				r.t.Fatalf("no %v in %v", path, r.body)
			}
			value = object[step]
		case int:
			list, ok := value.([]any)
			if !ok || step >= len(list) {
				r.t.Fatalf("no %v in %v", path, r.body)
			}
			value = list[step]
		}
	}
	return value
}

// send is want for other goroutines, which must not stop the test.
func (c *client) send(method, path, body string) (status int, err error) {
	req, err := http.NewRequestWithContext(c.site.t.Context(), method, c.site.url+path, strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	return res.StatusCode, res.Body.Close()
}

// want sends a request and fails the test unless the answer has this status.
func (c *client) want(status int, method, path, body string) reply {
	t := c.site.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, c.site.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for name, values := range c.header {
		req.Header[name] = values
	}
	if strings.HasPrefix(body, "--gidora") {
		req.Header.Set("Content-Type", "multipart/form-data; boundary=gidora")
	}
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != status {
		t.Fatalf("%s %s = %d %s, want %d", method, path, res.StatusCode, data, status)
	}
	out := reply{t: t}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &out.body); err != nil {
			t.Fatalf("%s %s: %v in %s", method, path, err, data)
		}
	}
	return out
}

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestSessions(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	const session, myself = "/rest/gidora/1/session", "/rest/api/3/myself"

	c := s.anonymous()
	equal(t, "signedIn", c.want(200, "GET", session, "").at("signedIn"), false)
	c.want(401, "GET", myself, "")
	c.want(401, "POST", session, `{"email":"ada@example.com","password":"wrong"}`)
	c.want(401, "POST", session, `{"email":"nobody@example.com","password":"`+password+`"}`)
	c.want(400, "POST", session, `{"email":`)
	c.want(401, "GET", myself, "")

	c.want(200, "POST", session, `{"email":" ADA@example.com ","password":"`+password+`"}`)
	now := c.want(200, "GET", session, "")
	equal(t, "administrator", now.at("administrator"), true)
	equal(t, "name", now.at("user", "displayName"), "Ada Bello")
	equal(t, "email", c.want(200, "GET", myself, "").at("emailAddress"), "ada@example.com")

	// Signing out ends the session on the server, not only in this browser.
	stolen := s.anonymous()
	req, _ := http.NewRequest("GET", s.url, nil)
	stolen.http.Jar.SetCookies(req.URL, c.http.Jar.Cookies(req.URL))
	stolen.want(200, "GET", myself, "")
	c.want(204, "DELETE", session, "")
	c.want(401, "GET", myself, "")
	stolen.want(401, "GET", myself, "")
}

func TestSessionsEnd(t *testing.T) {
	t.Parallel()
	for name, sql := range map[string]string{
		"expired":     "UPDATE sessions SET expires_at = now() - interval '1 second'",
		"deactivated": "UPDATE users SET active = false",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			c := s.signIn("mei@example.com")
			if _, err := s.db.Exec(t.Context(), sql); err != nil {
				t.Fatal(err)
			}
			c.want(401, "GET", "/rest/api/3/myself", "")
		})
	}
}

func TestSessionCookie(t *testing.T) {
	t.Parallel()
	db := storetest.New(t)
	if _, err := auth.AddUser(t.Context(), db, auth.User{Email: "ada@example.com", DisplayName: "Ada"}, password); err != nil {
		t.Fatal(err)
	}
	handler, err := New(Config{App: fstest.MapFS{}, DB: db, URL: "https://gidora.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	send := func(origin string) *httptest.ResponseRecorder {
		// The host differs from the public address, as behind a proxy.
		req := httptest.NewRequest("POST", "http://10.0.0.5/rest/gidora/1/session", strings.NewReader(`{"email":"ada@example.com","password":"`+password+`"}`))
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	rec := send("https://gidora.example.com")
	// The session, and that someone signed in here before.
	cookies := rec.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("got %d %s with %v, want two cookies", rec.Code, rec.Body, cookies)
	}
	for _, cookie := range cookies {
		if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
			t.Errorf("cookie = %v, want HttpOnly, Secure and SameSite=Lax", cookie)
		}
	}
	equal(t, "status from another site", send("https://evil.example").Code, 403)
}

func TestAPITokens(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	const tokens, myself = "/rest/gidora/1/tokens", "/rest/api/3/myself"
	mei := s.signIn("mei@example.com")
	mei.want(400, "POST", tokens, `{"name":" "}`)
	created := mei.want(201, "POST", tokens, `{"name":"Build server"}`)
	token := created.at("token").(string)

	script := s.withToken("mei@example.com", token)
	equal(t, "account", script.want(200, "GET", myself, "").at("accountId"), s.mei)
	s.withToken("ada@example.com", token).want(401, "GET", myself, "")
	s.withToken("mei@example.com", password).want(401, "GET", myself, "")
	script.want(403, "GET", tokens, "")
	script.want(403, "POST", tokens, `{"name":"Another"}`)

	// A bad Authorization header isn't rescued by a good session.
	mei.header.Set("Authorization", "Bearer nonsense")
	mei.want(401, "GET", myself, "")
	mei.header.Del("Authorization")

	list := mei.want(200, "GET", tokens, "")
	equal(t, "name", list.at(0, "name"), "Build server")
	equal(t, "token in the list", list.at(0, "token"), nil)
	if list.at(0, "lastUsed") == nil {
		t.Error("lastUsed is empty after the token was used")
	}

	one := tokens + "/" + created.at("id").(string)
	s.signIn("ada@example.com").want(404, "DELETE", one, "")
	mei.want(204, "DELETE", one, "")
	mei.want(404, "DELETE", one, "")
	script.want(401, "GET", myself, "")
}

func TestProjects(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	const project = "/rest/api/3/project"
	ada := s.signIn("ada@example.com")

	created := ada.want(201, "POST", project, `{"key":"DEMO","name":" Demo ","projectTypeKey":"software","leadAccountId":"`+s.mei+`"}`)
	id := fmt.Sprintf("%.0f", created.at("id"))
	for _, name := range []string{"DEMO", id} {
		got := ada.want(200, "GET", project+"/"+name, "")
		equal(t, "id", got.at("id"), id)
		equal(t, "name", got.at("name"), "Demo")
		equal(t, "lead", got.at("lead", "accountId"), s.mei)
		equal(t, "lead's email for an administrator", got.at("lead", "emailAddress"), "mei@example.com")
	}
	ada.want(404, "GET", project+"/demo", "") // keys are case sensitive

	changed := ada.want(200, "PUT", project+"/DEMO", `{"key":"SHOW","description":"New text"}`)
	equal(t, "key", changed.at("key"), "SHOW")
	equal(t, "name after changing other fields", changed.at("name"), "Demo")
	equal(t, "description", changed.at("description"), "New text")
	equal(t, "key found by the former key", ada.want(200, "GET", project+"/DEMO", "").at("key"), "SHOW")

	ada.want(204, "DELETE", project+"/SHOW", "")
	ada.want(404, "GET", project+"/SHOW", "")
	ada.want(201, "POST", project, `{"key":"SHOW","name":"Again"}`) // the key is free
	ada.want(204, "DELETE", project+"/SHOW?enableUndo=false", "")
	var kept int
	if err := s.db.QueryRow(t.Context(), "SELECT count(*) FROM projects").Scan(&kept); err != nil {
		t.Fatal(err)
	}
	equal(t, "projects kept in the trash", kept, 1)
}

// Links with a former key keep working, so nobody else can take it.
func TestChangeProjectKey(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	const project = "/rest/api/3/project"
	mei.want(201, "POST", issuePath, newIssueBody("First"))
	ada.want(200, "PUT", project+"/DEMO", `{"key":"SHOP"}`)
	ada.want(200, "PUT", project+"/DEMO", `{"key":"STORE"}`) // found by its former key

	for _, key := range []string{"DEMO", "SHOP", "STORE"} {
		equal(t, "project "+key, mei.want(200, "GET", project+"/"+key, "").at("key"), "STORE")
		equal(t, "issue "+key, mei.want(200, "GET", issuePath+"/"+key+"-1", "").at("key"), "STORE-1")
		noam.want(404, "GET", project+"/"+key, "")
		noam.want(404, "GET", issuePath+"/"+key+"-1", "")
	}
	equal(t, "next issue", mei.want(201, "POST", issuePath, newIssueBody("Second")).at("key"), "STORE-2")

	taken := ada.want(400, "POST", project, `{"key":"SHOP","name":"Other"}`)
	if taken.at("errors", "projectKey") == nil {
		t.Error("a former key could be taken")
	}
	ada.want(201, "POST", project, `{"key":"OTHER","name":"Other"}`)
	ada.want(400, "PUT", project+"/OTHER", `{"key":"DEMO"}`)
	equal(t, "key after a refused change", ada.want(200, "GET", project+"/OTHER", "").at("key"), "OTHER")

	// The project itself can go back. Then the key it leaves is remembered.
	equal(t, "key", ada.want(200, "PUT", project+"/STORE", `{"key":"SHOP"}`).at("key"), "SHOP")
	equal(t, "issue", mei.want(200, "GET", issuePath+"/STORE-1", "").at("key"), "SHOP-1")

	ada.want(204, "DELETE", project+"/SHOP", "")
	ada.want(404, "GET", project+"/STORE", "")
	ada.want(201, "POST", project, `{"key":"STORE","name":"Again"}`)
	ada.want(200, "PUT", project+"/OTHER", `{"key":"DEMO"}`)
}

func TestProjectErrors(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada := s.signIn("ada@example.com")
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"DEMO","name":"Demo"}`)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"OTHER","name":"Other"}`)
	long := strings.Repeat("x", 81)
	tests := []struct{ name, method, body, field string }{
		{"key taken", "POST", `{"key":"DEMO","name":"Two"}`, "projectKey"},
		{"key in small letters", "POST", `{"key":"demo2","name":"Two"}`, "projectKey"},
		{"key too long", "POST", `{"key":"ABCDEFGHIJK","name":"Two"}`, "projectKey"},
		{"no key", "POST", `{"name":"Two"}`, "projectKey"},
		{"no name", "POST", `{"key":"TWO","name":" "}`, "projectName"},
		{"name too long", "POST", `{"key":"TWO","name":"` + long + `"}`, "projectName"},
		{"unknown lead", "POST", `{"key":"TWO","name":"Two","leadAccountId":"nobody"}`, "projectLead"},
		{"other type", "POST", `{"key":"TWO","name":"Two","projectTypeKey":"service_desk"}`, "projectTypeKey"},
		{"script as link", "POST", `{"key":"TWO","name":"Two","url":"javascript:alert(1)"}`, "url"},
		{"change to a key that is taken", "PUT", `{"key":"OTHER"}`, "projectKey"},
		{"change to no name", "PUT", `{"name":""}`, "projectName"},
		{"change to an unknown lead", "PUT", `{"leadAccountId":"nobody"}`, "projectLead"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := "/rest/api/3/project"
			if tt.method == "PUT" {
				path += "/DEMO"
			}
			if ada.want(400, tt.method, path, tt.body).at("errors", tt.field) == nil {
				t.Errorf("no error for %s", tt.field)
			}
		})
	}
	ada.want(400, "POST", "/rest/api/3/project", `{"key":"TWO","name":"a\u0000b"}`)
	ada.want(400, "POST", "/rest/api/3/project", `not JSON`)
	ada.want(413, "POST", "/rest/api/3/project", `{"name":"`+strings.Repeat("x", 1<<20)+`"}`)
}

// People see only the projects they were added to.
func TestProjectsArePrivate(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SECRET","name":"Secret"}`)
	const secret, members = "/rest/api/3/project/SECRET", "/rest/gidora/1/project/SECRET/member"
	search := func(c *client) any { return c.want(200, "GET", "/rest/api/3/project/search", "").at("total") }

	// Mei can't tell the project from one that doesn't exist.
	equal(t, "total for Mei", search(mei), 0.0)
	missing := mei.want(404, "GET", "/rest/api/3/project/NOTHERE", "").at("errorMessages", 0)
	for _, r := range [][2]string{{"GET", secret}, {"PUT", secret}, {"DELETE", secret}, {"GET", members}, {"PUT", members + "/" + s.mei}, {"DELETE", members + "/" + s.ada}} {
		equal(t, r[0]+" "+r[1], mei.want(404, r[0], r[1], "{}").at("errorMessages", 0), missing)
	}
	mei.want(403, "POST", "/rest/api/3/project", `{"key":"MINE","name":"Mine"}`)
	for _, r := range [][2]string{{"GET", secret}, {"GET", members}, {"GET", "/rest/api/3/project/search"}} {
		s.anonymous().want(401, r[0], r[1], "")
	}

	// As a member, she can see the project but not change it.
	ada.want(204, "PUT", members+"/"+s.mei, "")
	ada.want(204, "PUT", members+"/"+s.mei, "") // again changes nothing
	ada.want(404, "PUT", members+"/nobody", "")
	equal(t, "total for Mei as a member", search(mei), 1.0)
	equal(t, "members", len(mei.want(200, "GET", members, "").body.([]any)), 2)
	mei.want(200, "GET", secret, "")
	mei.want(403, "PUT", secret, `{"name":"Changed"}`)
	mei.want(403, "PUT", members+"/"+s.mei, "")
	mei.want(403, "DELETE", members+"/"+s.ada, "")
	mei.want(403, "DELETE", secret, "")

	ada.want(400, "DELETE", members+"/"+s.ada, "") // the lead stays
	ada.want(204, "DELETE", members+"/"+s.mei, "")
	ada.want(404, "DELETE", members+"/"+s.mei, "")
	mei.want(404, "GET", secret, "")

	// The lead is always a member.
	ada.want(200, "PUT", secret, `{"leadAccountId":"`+s.mei+`"}`)
	mei.want(200, "GET", secret, "")
}

func TestProjectSearch(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	ids := map[string]string{}
	for _, p := range [][2]string{{"BB", "apple 100%"}, {"AA", "Cherry"}, {"CC", "banana"}} {
		created := ada.want(201, "POST", "/rest/api/3/project", fmt.Sprintf(`{"key":%q,"name":%q,"leadAccountId":%q}`, p[0], p[1], s.mei))
		ids[p[0]] = fmt.Sprintf("%.0f", created.at("id"))
	}
	keys := func(c *client, query string) string {
		page := c.want(200, "GET", "/rest/api/3/project/search?"+query, "")
		var found []string
		for i := range page.at("values").([]any) {
			found = append(found, page.at("values", i, "key").(string))
		}
		return strings.Join(found, " ")
	}
	tests := []struct{ name, query, want string }{
		{"everything", "", "AA BB CC"},
		{"by name", "orderBy=name", "BB CC AA"},
		{"by name, backwards", "orderBy=-name", "AA CC BB"},
		{"plus sign", "orderBy=+name", "BB CC AA"},
		{"text in a name", "query=CHERRY", "AA"},
		{"text in a key", "query=bb", "BB"},
		{"percent is not a wildcard", "query=%25", "BB"},
		{"keys", "keys=AA&keys=CC", "AA CC"},
		{"ids", "id=" + ids["BB"], "BB"},
		{"second page", "startAt=1&maxResults=1", "BB"},
		{"beyond the end", "startAt=9", ""},
		{"other type", "typeKey=business", ""},
		{"type among several", "typeKey=business,software", "AA BB CC"},
		{"deleted", "status=deleted", ""},
		{"category", "categoryId=1", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { equal(t, "keys", keys(ada, tt.query), tt.want) })
	}
	equal(t, "what Mei can edit", keys(mei, "action=edit"), "AA BB CC")
	equal(t, "what Mei can view", keys(mei, "action=view"), "AA BB CC")

	page := ada.want(200, "GET", "/rest/api/3/project/search?maxResults=2", "")
	equal(t, "isLast", page.at("isLast"), false)
	equal(t, "total", page.at("total"), 3.0)
	next, _ := strings.CutPrefix(page.at("nextPage").(string), s.url)
	last := ada.want(200, "GET", next, "")
	equal(t, "isLast on the last page", last.at("isLast"), true)
	equal(t, "key on the last page", last.at("values", 0, "key"), "CC")
	equal(t, "largest page", ada.want(200, "GET", "/rest/api/3/project/search?maxResults=5000", "").at("maxResults"), 100.0)

	for _, query := range []string{"startAt=-1", "maxResults=x", "orderBy=color", "id=x", "action=x", "propertyQuery=x"} {
		ada.want(400, "GET", "/rest/api/3/project/search?"+query, "")
	}
	many := slices.Repeat([]string{"keys=AA"}, 51)
	ada.want(400, "GET", "/rest/api/3/project/search?"+strings.Join(many, "&"), "")
}
