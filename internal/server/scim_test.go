package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

const (
	scimPath     = "/rest/gidora/1/scim/v2"
	scimUsers    = scimPath + "/Users"
	scimGroups   = scimPath + "/Groups"
	provisioning = "/rest/gidora/1/provisioning"
	coreUser     = "urn:ietf:params:scim:schemas:core:2.0:User"
)

// scimToken makes an access token for a provider.
func (c *client) scimToken(provider string, keepOld bool) string {
	c.site.t.Helper()
	return c.want(201, "POST", provisioning+"/"+provider+"/token", fmt.Sprintf(`{"keepOld":%t}`, keepOld)).at("token").(string)
}

func (s *site) bearer(token string) *client {
	c := s.anonymous()
	c.header.Set("Authorization", "Bearer "+token)
	c.header.Set("Content-Type", "application/scim+json")
	return c
}

// scimSite has two providers that may both manage accounts.
func scimSite(t *testing.T) (s *site, ada, main, partners *client) {
	t.Helper()
	s = newSite(t)
	twoProviders(t, s)
	ada = s.signIn("ada@example.com")
	return s, ada, s.bearer(ada.scimToken("main", false)), s.bearer(ada.scimToken("partners", false))
}

// status is want for other goroutines.
func (c *client) status(method, path, body string) (int, error) {
	req, err := http.NewRequestWithContext(c.site.t.Context(), method, c.site.url+path, strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header = c.header.Clone()
	res, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	return res.StatusCode, res.Body.Close()
}

func (c *client) newUser(body string) string {
	c.site.t.Helper()
	return c.want(201, "POST", scimUsers, body).at("id").(string)
}

func patch(operations ...string) string {
	return `{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[` + strings.Join(operations, ",") + `]}`
}

func filtered(path, filter string) string { return path + "?filter=" + url.QueryEscape(filter) }

func (r reply) refused(status, kind string) {
	r.t.Helper()
	equal(r.t, "error schema", r.at("schemas", 0), "urn:ietf:params:scim:api:messages:2.0:Error")
	equal(r.t, "error status", r.at("status"), status)
	var want any
	if kind != "" {
		want = kind
	}
	equal(r.t, "scimType", r.at("scimType"), want)
}

func (s *site) one(sql string, args ...any) (out string) {
	s.t.Helper()
	if err := s.db.QueryRow(s.t.Context(), sql, args...).Scan(&out); err != nil {
		s.t.Fatal(err)
	}
	return out
}

func TestScimToken(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	twoProviders(t, s)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	for _, op := range [][2]string{{"GET", provisioning}, {"POST", provisioning + "/main/token"}, {"DELETE", provisioning + "/main"}, {"DELETE", peoplePath + "/" + s.ada + "/provider"}} {
		mei.want(403, op[0], op[1], `{"keepOld":false}`)
		s.anonymous().want(401, op[0], op[1], `{"keepOld":false}`)
	}
	personal := ada.want(201, "POST", "/rest/gidora/1/tokens", `{"name":"Script"}`).at("token").(string)
	s.withToken("ada@example.com", personal).want(403, "POST", provisioning+"/main/token", `{"keepOld":false}`)
	ada.want(404, "POST", provisioning+"/other/token", `{"keepOld":false}`)
	ada.want(404, "DELETE", provisioning+"/main", "")

	first := ada.scimToken("main", false)
	equal(t, "only a hash", s.one("SELECT count(*)::text FROM scim_access WHERE encode(token_hash, 'escape') LIKE '%gidora%'"), "0")
	s.bearer(first).want(200, "GET", scimUsers, "")
	for name, c := range map[string]*client{
		"none": s.anonymous(), "session": ada, "personal": s.bearer(personal), "personal, basic": s.withToken("ada@example.com", personal),
		"wrong": s.bearer(first + "x"), "basic": s.withToken("ada@example.com", first), "empty": s.bearer(""),
	} {
		for _, path := range []string{scimUsers, scimPath + "/ServiceProviderConfig", scimPath + "/nothing"} {
			got := c.want(401, "GET", path, "")
			got.refused("401", "")
			equal(t, name, got.at("detail"), "Send an access token that works.")
		}
	}
	// It opens nothing else.
	for _, path := range []string{"/rest/api/3/myself", peoplePath, provisioning, "/rest/api/3/project/search"} {
		s.bearer(first).want(401, "GET", path, "")
	}
	equal(t, "no session", s.bearer(first).want(200, "GET", sessionPath, "").at("signedIn"), false)

	second := ada.scimToken("main", true)
	s.bearer(first).want(200, "GET", scimUsers, "")
	s.bearer(second).want(200, "GET", scimUsers, "")
	if ada.want(200, "GET", provisioning, "").at(0, "oldTokenUntil") == nil {
		t.Error("the page doesn't show the old token")
	}
	s.exec("UPDATE scim_access SET old_until = now()")
	s.bearer(first).want(401, "GET", scimUsers, "")
	third := ada.scimToken("main", false)
	s.bearer(second).want(401, "GET", scimUsers, "")
	s.bearer(third).want(200, "GET", scimUsers, "")

	// The other provider's token is its own.
	other := ada.scimToken("partners", false)
	ada.want(204, "DELETE", provisioning+"/main", "")
	s.bearer(third).want(401, "GET", scimUsers, "")
	s.bearer(other).want(200, "GET", scimUsers, "")
	// A provider that isn't set up any more doesn't get in, but its token can go.
	s.serve(fakeProvider(t, ""))
	s.bearer(other).want(401, "GET", scimUsers, "")
	list := ada.want(200, "GET", provisioning, "")
	equal(t, "former provider", list.at(1, "available"), false)
	ada.want(204, "DELETE", provisioning+"/partners", "")
}

func TestScimTokenRemovedWhileWaiting(t *testing.T) {
	t.Parallel()
	s, _, main, _ := scimSite(t)
	tx, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), "SELECT pg_advisory_xact_lock(hashtext('account administration'))"); err != nil {
		t.Fatal(err)
	}
	// Its last call is recent, so that only the lock can hold it up.
	s.exec("UPDATE scim_access SET called_at = now()")
	result := make(chan int, 1)
	go func() {
		status, _ := main.status("POST", scimUsers, `{"userName":"kim@example.com"}`)
		result <- status
	}()
	s.waiting(1)
	if _, err := tx.Exec(t.Context(), "DELETE FROM scim_access WHERE provider = 'main'"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	equal(t, "refused", <-result, 401)
	equal(t, "no account", s.one("SELECT count(*)::text FROM users WHERE email = 'kim@example.com'"), "0")
}

func TestScimDescriptions(t *testing.T) {
	t.Parallel()
	s, _, main, _ := scimSite(t)
	config := main.want(200, "GET", scimPath+"/ServiceProviderConfig", "")
	for name, want := range map[string]bool{"patch": true, "filter": true, "bulk": false, "sort": false, "etag": false, "changePassword": false} {
		equal(t, name, config.at(name, "supported"), want)
	}
	for _, list := range []string{"/ResourceTypes", "/Schemas"} {
		all := main.want(200, "GET", scimPath+list, "")
		equal(t, "total", all.at("totalResults"), 2.0)
		for i := range 2 {
			one := all.at("Resources", i, "id").(string)
			equal(t, "one", main.want(200, "GET", scimPath+list+"/"+one, "").at("id"), one)
		}
		main.want(404, "GET", scimPath+list+"/Other", "").refused("404", "")
		main.want(403, "GET", filtered(scimPath+list, `name eq "User"`), "").refused("403", "")
	}
	main.want(501, "GET", scimPath+"/Me", "").refused("501", "")
	main.want(501, "POST", scimPath+"/Bulk", "{}").refused("501", "")
	main.want(501, "POST", scimUsers+"/.search", "{}").refused("501", "")
	main.want(405, "DELETE", scimUsers, "").refused("405", "")
	main.want(404, "GET", scimPath+"/Other", "").refused("404", "")

	req, _ := http.NewRequestWithContext(t.Context(), "POST", s.url+scimUsers, strings.NewReader(`{"userName":"kim@example.com"}`))
	req.Header = main.header
	res, err := main.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	equal(t, "media type", res.Header.Get("Content-Type"), "application/scim+json")
	equal(t, "not cached", res.Header.Get("Cache-Control"), "no-store")
	var made struct {
		Meta struct{ Location, ResourceType string }
	}
	if err := json.NewDecoder(res.Body).Decode(&made); err != nil {
		t.Fatal(err)
	}
	equal(t, "location", made.Meta.Location, res.Header.Get("Location"))
	main.want(200, "GET", strings.TrimPrefix(made.Meta.Location, s.url), "")
}

func TestScimCreate(t *testing.T) {
	t.Parallel()
	s, ada, main, _ := scimSite(t)
	const body = `{"schemas":["` + coreUser + `"],"externalId":"7","userName":"Kim@example.com","name":{"givenName":"Kim","familyName":"Example"},
		"emails":[{"value":"home@example.org","type":"home"},{"value":"kim@example.com","type":"work"}],"active":true,"title":"Boss","password":"` + password + `"}`
	kim := main.want(201, "POST", scimUsers, body)
	id := kim.at("id").(string)
	equal(t, "name", kim.at("displayName"), "Kim Example")
	equal(t, "address", kim.at("emails", 0, "value"), "kim@example.com")
	equal(t, "one address", len(kim.at("emails").([]any)), 1)
	equal(t, "external ID", kim.at("externalId"), "7")
	equal(t, "no password", kim.at("password"), nil)
	equal(t, "none stored", s.one("SELECT password_hash FROM users WHERE account_id = $1", id), "")
	row := ada.want(200, "GET", peoplePath+"?query=kim", "")
	equal(t, "standard account", row.at(0, "administrator"), false)
	equal(t, "manager", row.at(0, "managedBy", "id"), "main")
	equal(t, "not ended", row.at(0, "deactivatedByProvider"), false)

	main.want(409, "POST", scimUsers, body).refused("409", "uniqueness")
	main.want(409, "POST", scimUsers, `{"userName":"KIM@EXAMPLE.COM","emails":[{"value":"other@example.com"}]}`).refused("409", "uniqueness")
	main.want(409, "POST", scimUsers, `{"userName":"other@example.com","externalId":"7"}`).refused("409", "uniqueness")
	equal(t, "nothing half made", s.one("SELECT count(*)::text FROM users WHERE email = 'other@example.com'"), "0")

	equal(t, "name from the address", main.want(201, "POST", scimUsers, `{"USERNAME":"noam@example.com","Active":"False"}`).at("displayName"), "noam")
	equal(t, "made inactive", ada.want(200, "GET", peoplePath+"?query=noam", "").at(0, "user", "active"), false)
	for _, bad := range []string{
		`{`, `[]`, `null`, `{}`, `{"userName":""}`, `{"userName":7}`, `{"userName":"nobody"}`, `{"userName":"a@example.com","active":"maybe"}`,
		`{"userName":"a@example.com","emails":[{"value":"not an address"}]}`, `{"userName":"a@example.com","emails":"a@example.com"}`,
		`{"userName":"a@example.com","displayName":"a\u0000b"}`, `{"userName":"a@example.com","displayName":"` + strings.Repeat("x", 256) + `"}`,
		`{"userName":"a@example.com"}{}`,
	} {
		main.want(400, "POST", scimUsers, bad)
	}
	main.want(413, "POST", scimUsers, `{"userName":"`+strings.Repeat("x", 200<<10)+`"}`).refused("413", "")
	main.header.Set("Content-Type", "text/plain")
	main.want(415, "POST", scimUsers, `{"userName":"a@example.com"}`).refused("415", "")
}

func TestScimCreateAtOnce(t *testing.T) {
	t.Parallel()
	s, _, main, partners := scimSite(t)
	results := make(chan int, 6)
	for i := range 6 {
		c := []*client{main, partners}[i%2]
		go func() {
			status, err := c.status("POST", scimUsers, `{"userName":"kim@example.com"}`)
			if err != nil {
				t.Error(err)
			}
			results <- status
		}()
	}
	got := []int{}
	for range 6 {
		got = append(got, <-results)
	}
	slices.Sort(got)
	equal(t, "answers", fmt.Sprint(got), "[201 409 409 409 409 409]")
	equal(t, "accounts", s.one("SELECT count(*)::text FROM users WHERE email = 'kim@example.com'"), "1")
}

// Which accounts that exist already a provider gets.
func TestScimTakeover(t *testing.T) {
	t.Parallel()
	s, ada, main, partners := scimSite(t)
	invite := func(name string, admin bool) string {
		email := name + "@example.com"
		ada.want(200, "POST", peoplePath, fmt.Sprintf(`{"name":%q,"email":%q,"administrator":%t}`, name, email, admin))
		return s.one("SELECT account_id FROM users WHERE email = $1", email)
	}
	user := func(name string) string {
		return fmt.Sprintf(`{"userName":"%s@example.com","displayName":"Taken"}`, name)
	}
	issuer := func(id string) string {
		return s.one("SELECT issuer FROM oidc_links WHERE account_id = $1", id)
	}
	link := func(id, provider string) {
		s.exec("INSERT INTO oidc_links (issuer, subject, account_id) VALUES ($1, $2, $2)", provider, id)
	}
	invited, root, linked, former, gone := invite("invited", false), invite("root", true), invite("linked", false), invite("former", false), invite("gone", false)
	link(former, "https://former.example.org")
	s.deactivate(gone)

	refusal := partners.want(409, "POST", scimUsers, user("mei"))
	refusal.refused("409", "uniqueness")
	for _, name := range []string{"ada", "root", "former", "gone"} {
		equal(t, name, fmt.Sprint(partners.want(409, "POST", scimUsers, user(name)).body), fmt.Sprint(refusal.body))
	}
	for _, name := range []string{"former", "gone"} {
		equal(t, name, fmt.Sprint(main.want(409, "POST", scimUsers, user(name)).body), fmt.Sprint(refusal.body))
	}
	equal(t, "nobody was renamed", s.one("SELECT count(*)::text FROM users WHERE display_name = 'Taken'"), "0")

	equal(t, "invited", partners.newUser(user("invited")), invited)
	equal(t, "renamed", s.one("SELECT display_name FROM users WHERE account_id = $1", invited), "Taken")
	equal(t, "Mei goes to the main provider", main.newUser(user("mei")), s.mei)
	equal(t, "an administrator too", main.newUser(user("root")), root)
	equal(t, "and stays one", s.one("SELECT administrator::text FROM users WHERE account_id = $1", root), "true")

	// The other one's accounts look like nothing at all.
	for _, c := range []struct {
		who *client
		id  string
	}{{main, invited}, {partners, s.mei}} {
		one := scimUsers + "/" + c.id
		c.who.want(404, "GET", one, "").refused("404", "")
		c.who.want(404, "PUT", one, user("x"))
		c.who.want(404, "PATCH", one, patch(`{"op":"replace","path":"active","value":false}`))
		c.who.want(404, "DELETE", one, "")
		c.who.want(400, "POST", scimGroups, `{"displayName":"Theirs","members":[{"value":"`+c.id+`"}]}`).refused("400", "invalidValue")
		c.who.want(409, "POST", scimUsers, user(map[string]string{invited: "invited", s.mei: "mei"}[c.id]))
		equal(t, "filter", c.who.want(200, "GET", filtered(scimUsers, `id eq "`+c.id+`"`), "").at("totalResults"), 0.0)
	}
	equal(t, "nothing found", partners.want(200, "GET", filtered(scimUsers, `userName eq "mei@example.com"`), "").at("totalResults"), 0.0)
	equal(t, "same answer", fmt.Sprint(partners.want(409, "PATCH", scimUsers+"/"+invited, patch(`{"op":"replace","path":"userName","value":"mei@example.com"}`)).body), fmt.Sprint(refusal.body))

	// Someone who signed in there already.
	mainIssuer, partnersIssuer := fakeProvider(t, ""), fakeProvider(t, "partners")
	s.serve(mainIssuer, partnersIssuer)
	partnersIssuer.signIn(t, s, `{"sub":"linked","email":"linked@example.com"}`, oidcDest)
	equal(t, "linked", issuer(linked), partnersIssuer.url)
	main.want(409, "POST", scimUsers, user("linked"))
	equal(t, "its own", partners.newUser(user("linked")), linked)
}

func TestScimDomains(t *testing.T) {
	t.Parallel()
	_, ada, main, partners := scimSite(t)
	ada.want(204, "PUT", settingsPath, `{"passwords":true,"accountDomains":[{"domain":"example.com","provider":"main"}]}`)
	// The answer doesn't depend on whether someone has the address.
	for _, name := range []string{"mei", "nobody"} {
		partners.want(403, "POST", scimUsers, `{"userName":"`+name+`@Example.com"}`).refused("403", "")
	}
	kim := partners.newUser(`{"userName":"kim@example.org"}`)
	partners.want(403, "PATCH", scimUsers+"/"+kim, patch(`{"op":"replace","path":"userName","value":"kim@example.com"}`))
	main.newUser(`{"userName":"kim@example.com"}`)
	main.newUser(`{"userName":"rosa@example.net"}`) // in no list
	equal(t, "problem", ada.want(200, "GET", provisioning, "").at(1, "problem"), "domain")
}

// The first time, the person comes with a verified address at the same provider.
func TestScimFirstSignIn(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	main, partners := twoProviders(t, s)
	ada := s.signIn("ada@example.com")
	scim := s.bearer(ada.scimToken("partners", false))
	id := scim.newUser(`{"userName":"kim@example.com","externalId":"someone-else"}`)
	const kim = `{"sub":"kim","email":"kim@example.com"}`
	main.signIn(t, s, kim, noAccount)
	partners.signIn(t, s, `{"sub":"someone-else","email":"other@example.com"}`, noAccount)
	partners.signIn(t, s, `{"sub":"kim","email":"kim@example.com","email_verified":false}`, refused+"unverified")
	c := partners.signIn(t, s, kim, oidcDest)
	equal(t, "account", c.want(200, "GET", "/rest/api/3/myself", "").at("accountId"), id)
	scim.want(200, "PATCH", scimUsers+"/"+id, patch(`{"op":"replace","path":"active","value":false}`))
	c.want(401, "GET", "/rest/api/3/myself", "")
	partners.signIn(t, s, kim, refused+"inactive")
}

func TestScimPatch(t *testing.T) {
	t.Parallel()
	s, _, main, _ := scimSite(t)
	for _, tc := range []struct{ operations, attribute, want string }{
		{`{"op":"replace","path":"displayName","value":"New"}`, "displayName", "New"},
		{`{"op":"Add","path":"displayName","value":"New"}`, "displayName", "New"},
		{`{"op":"REPLACE","value":{"DisplayName":"New"}}`, "displayName", "New"},
		{`{"op":"add","value":{"` + coreUser + `:displayName":"New"}}`, "displayName", "New"},
		{`{"op":"replace","path":"` + coreUser + `:displayName","value":"New"}`, "displayName", "New"},
		{`{"op":"remove","path":"displayName"}`, "displayName", "Kim Example"},
		{`{"op":"remove","path":"displayName"},{"op":"replace","path":"name.familyName","value":"New"}`, "displayName", "Kim New"},
		{`{"op":"remove","path":"displayName"},{"op":"replace","value":{"name.givenName":"New"}}`, "displayName", "New Example"},
		{`{"op":"remove","path":"displayName"},{"op":"replace","path":"name","value":{"familyName":"B","formatted":"A. B"}}`, "displayName", "A. B"},
		{`{"op":"remove","path":"displayName"},{"op":"remove","path":"name"}`, "displayName", "Kim"}, // kept
		{`{"op":"replace","path":"userName","value":"kim"}`, "userName", "kim"},
		{`{"op":"replace","path":"externalId","value":"8"}`, "externalId", "8"},
		{`{"op":"remove","path":"externalId"}`, "externalId", "<nil>"},
		{`{"op":"replace","path":"active","value":false}`, "active", "false"},
		{`{"op":"Replace","path":"active","value":"False"}`, "active", "false"},
		{`{"op":"replace","value":{"active":false}}`, "active", "false"},
		{`{"op":"replace","value":{"active":"false"}}`, "active", "false"},
		{`{"op":"replace","path":"active","value":false},{"op":"add","path":"active","value":"True"}`, "active", "true"},
		{`{"op":"replace","path":"emails","value":[{"value":"new@example.com","type":"work","primary":true}]}`, "emails", "new@example.com"},
		{`{"op":"replace","path":"emails[type eq \"work\"].value","value":"new@example.com"}`, "emails", "new@example.com"},
		{`{"op":"add","path":"emails[primary eq true].value","value":"new@example.com"}`, "emails", "new@example.com"},
		{`{"op":"replace","value":{"emails[type eq \"work\"].value":"new@example.com"}}`, "emails", "new@example.com"},
		{`{"op":"replace","path":"emails[type eq \"home\"].value","value":"new@example.com"}`, "emails", "kim@example.com"},
		{`{"op":"add","path":"emails","value":[{"value":"new@example.com","type":"home"}]}`, "emails", "kim@example.com"},
		{`{"op":"add","path":"emails","value":{"value":"new@example.com","primary":"True"}}`, "emails", "new@example.com"},
		{`{"op":"remove","path":"emails[type eq \"work\"]"},{"op":"add","path":"emails","value":[{"value":"new@example.com"}]}`, "emails", "new@example.com"},
		{`{"op":"remove","path":"emails"},{"op":"replace","path":"userName","value":"new@example.com"}`, "emails", "new@example.com"},
		{`{"op":"replace","path":"title","value":"Boss"},{"op":"add","path":"phoneNumbers[type eq \"work\"].value","value":"1"}`, "displayName", "Kim"},
		{`{"op":"add","path":"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:department","value":"Shop"}`, "displayName", "Kim"},
		{`{"op":"replace","value":{"id":"other","schemas":[],"meta":{},"groups":[],"password":"x","displayName":"New"}}`, "displayName", "New"},
	} {
		s.exec("DELETE FROM users WHERE email IN ('kim@example.com', 'new@example.com')")
		id := main.newUser(`{"userName":"kim@example.com","externalId":"7","displayName":"Kim","name":{"givenName":"Kim","familyName":"Example"},"emails":[{"value":"kim@example.com","type":"work"}]}`)
		got := main.want(200, "PATCH", scimUsers+"/"+id, patch(tc.operations))
		value := got.at(tc.attribute)
		if tc.attribute == "emails" {
			value = got.at("emails", 0, "value")
		}
		equal(t, tc.operations, fmt.Sprint(value), tc.want)
		equal(t, "ID", got.at("id"), id)
		equal(t, "the same when read", fmt.Sprint(main.want(200, "GET", scimUsers+"/"+id, "").at(tc.attribute)), fmt.Sprint(got.at(tc.attribute)))
	}

	s.exec("DELETE FROM users WHERE email IN ('kim@example.com', 'new@example.com')")
	one := scimUsers + "/" + main.newUser(`{"userName":"kim@example.com","displayName":"Kim"}`)
	const rename = `{"op":"replace","path":"displayName","value":"New"},`
	for _, tc := range []struct{ operation, kind string }{
		{`{"op":"move","path":"displayName"}`, "invalidSyntax"},
		{`{"op":"remove"}`, "noTarget"},
		{`{"op":"replace","value":"x"}`, "invalidValue"},
		{`{"op":"replace","path":"displayName","value":["x"]}`, "invalidValue"},
		{`{"op":"replace","path":"display name","value":"x"}`, "invalidPath"},
		{`{"op":"replace","path":"userName[type eq \"x\"]","value":"x"}`, "invalidPath"},
		{`{"op":"replace","path":"emails[type co \"work\"].value","value":"x"}`, "invalidFilter"},
		{`{"op":"replace","path":"emails[value eq \"other@example.com\"].value","value":"x"}`, "noTarget"},
		{`{"op":"replace","path":"id","value":"x"}`, "mutability"},
		{`{"op":"replace","path":"meta","value":{}}`, "mutability"},
		{`{"op":"remove","path":"userName"}`, "mutability"},
		{`{"op":"remove","path":"active"}`, "mutability"},
		{`{"op":"replace","path":"active","value":1}`, "invalidValue"},
		{`{"op":"replace","path":"userName","value":"no address"}`, "invalidValue"},
	} {
		main.want(400, "PATCH", one, patch(rename+tc.operation)).refused("400", tc.kind)
	}
	main.want(400, "PATCH", one, `{"Operations":[]}`)
	equal(t, "all or nothing", main.want(200, "GET", one, "").at("displayName"), "Kim")
}

func TestScimPut(t *testing.T) {
	t.Parallel()
	_, _, main, _ := scimSite(t)
	one := scimUsers + "/" + main.newUser(`{"userName":"kim@example.com","externalId":"7","displayName":"Kim","name":{"givenName":"Kim"},"active":false}`)
	got := main.want(200, "PUT", one, `{"userName":"kim@example.org","id":"other"}`)
	equal(t, "address", got.at("emails", 0, "value"), "kim@example.org")
	equal(t, "part of the name is gone", got.at("name", "givenName"), nil)
	equal(t, "still inactive", got.at("active"), false)
	equal(t, "external ID", got.at("externalId"), "7")
	for range 2 {
		equal(t, "active", main.want(200, "PUT", one, `{"userName":"kim@example.org","active":true}`).at("active"), true)
	}
	main.want(400, "PUT", one, `{"displayName":"Kim"}`).refused("400", "invalidValue")
	main.want(404, "PUT", scimUsers+"/other", `{"userName":"a@example.org"}`)
	main.newUser(`{"userName":"mei2@example.org"}`)
	main.want(409, "PUT", one, `{"userName":"MEI2@example.org"}`).refused("409", "uniqueness")
	main.want(409, "PUT", one, `{"userName":"Mei@example.com"}`).refused("409", "uniqueness")
}

func TestScimDeactivate(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	twoProviders(t, s)
	main := s.bearer(ada.scimToken("main", false))
	one := scimUsers + "/" + main.newUser(`{"userName":"mei@example.com","externalId":"7","displayName":"Mei Tanaka"}`)
	account := peoplePath + "/" + s.mei
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	reset := func(token string) string { return fmt.Sprintf(`{"token":%q,"password":%q}`, token, password) }

	for _, end := range []struct{ method, body string }{{"PATCH", patch(`{"op":"replace","path":"active","value":false}`)}, {"PUT", `{"userName":"mei@example.com","active":false}`}, {"DELETE", ""}} {
		mei := s.signIn("mei@example.com")
		token := mei.want(201, "POST", "/rest/gidora/1/tokens", `{"name":"Script"}`).at("token").(string)
		link := ada.want(200, "POST", account+"/link", "").at("token").(string)
		mei.want(200, "POST", ownLink, fmt.Sprintf(`{"provider":"main","current":%q}`, password))
		status := 200
		if end.method == "DELETE" {
			status = 204
		}
		main.want(status, end.method, one, end.body)
		mei.want(401, "GET", "/rest/api/3/myself", "")
		s.withToken("mei@example.com", token).want(401, "GET", "/rest/api/3/myself", "")
		s.anonymous().want(400, "POST", passwordPath, reset(link))
		s.anonymous().want(401, "POST", sessionPath, fmt.Sprintf(`{"email":"mei@example.com","password":%q}`, password))
		equal(t, "nothing left", s.one(`SELECT ((SELECT count(*) FROM sessions WHERE account_id = $1) + (SELECT count(*) FROM api_tokens WHERE account_id = $1)
			+ (SELECT count(*) FROM oidc_attempts WHERE session_hash IS NOT NULL))::text`, s.mei), "0")
		equal(t, "her issue", ada.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "reporter", "displayName"), "Mei Tanaka")

		// An administrator can't let her in by accident.
		row := ada.want(200, "GET", peoplePath+"?query=mei", "")
		equal(t, "who ended it", row.at(0, "deactivatedByProvider"), true)
		ada.want(409, "PUT", account, `{"active":true}`)
		equal(t, "still inactive", ada.want(200, "GET", peoplePath+"?query=mei", "").at(0, "user", "active"), false)
		if end.method != "DELETE" {
			main.want(200, "PATCH", one, patch(`{"op":"replace","value":{"active":true}}`))
		}
	}

	main.want(404, "GET", one, "")
	main.want(404, "DELETE", one, "")
	equal(t, "not listed", main.want(200, "GET", scimUsers, "").at("totalResults"), 0.0)
	// The address may have a new owner.
	main.want(409, "POST", scimUsers, `{"userName":"mei@example.com","externalId":"8"}`)
	main.want(409, "POST", scimUsers, `{"userName":"mei@example.com"}`)
	equal(t, "comes back", main.newUser(`{"userName":"mei@example.com","externalId":"7"}`), s.mei)
	s.signIn("mei@example.com").want(200, "GET", issuePath+"/DEMO-1", "")
}

func TestScimAndAdministrator(t *testing.T) {
	t.Parallel()
	s, ada, main, _ := scimSite(t)
	one, account := scimUsers+"/"+main.newUser(`{"userName":"mei@example.com","externalId":"7"}`), peoplePath+"/"+s.mei
	active := func(value bool) any {
		return main.want(200, "PATCH", one, patch(fmt.Sprintf(`{"op":"replace","path":"active","value":%t}`, value))).at("active")
	}
	// What an administrator ended, the provider doesn't take back.
	ada.want(204, "PUT", account, `{"active":false}`)
	equal(t, "repeated", active(true), false)
	equal(t, "off", active(false), false)
	equal(t, "and on", active(true), false)
	equal(t, "PUT", main.want(200, "PUT", one, `{"userName":"mei@example.com","active":true}`).at("active"), false)
	ada.want(204, "PUT", account, `{"active":true}`)
	equal(t, "by hand", main.want(200, "GET", one, "").at("active"), true)
	equal(t, "other changes work", func() any { ada.want(204, "PUT", account, `{"administrator":true}`); return active(true) }(), true)

	// Taking the account over changes nothing else.
	active(false)
	ada.want(409, "PUT", account, `{"active":true}`)
	ada.want(204, "DELETE", account+"/provider", "")
	ada.want(404, "DELETE", account+"/provider", "")
	row := ada.want(200, "GET", peoplePath+"?query=mei", "")
	equal(t, "still inactive", row.at(0, "user", "active"), false)
	equal(t, "no manager", row.at(0, "managedBy"), nil)
	main.want(404, "GET", one, "")
	main.want(409, "POST", scimUsers, `{"userName":"mei@example.com","externalId":"7"}`)
	ada.want(204, "PUT", account, `{"active":true}`)
	s.signIn("mei@example.com")

	// Removing the token leaves accounts alone too, and can release all of them.
	equal(t, "again", main.newUser(`{"userName":"mei@example.com"}`), s.mei)
	main.newUser(`{"userName":"kim@example.com","active":false}`)
	ada.want(204, "DELETE", provisioning+"/main", "")
	equal(t, "still managed", ada.want(200, "GET", provisioning, "").at(0, "accounts"), 2.0)
	ada.want(204, "DELETE", provisioning+"/main?release=true", "")
	ada.want(404, "DELETE", provisioning+"/main?release=true", "")
	equal(t, "released", ada.want(200, "GET", provisioning, "").at(0, "accounts"), 0.0)
	equal(t, "Kim", ada.want(200, "GET", peoplePath+"?query=kim", "").at(0, "user", "active"), false)
	s.signIn("mei@example.com")
}

func TestScimPasswordLinkToOldAddress(t *testing.T) {
	t.Parallel()
	s, ada, main, _ := scimSite(t)
	one := scimUsers + "/" + main.newUser(`{"userName":"mei@example.com"}`)
	token := ada.want(200, "POST", peoplePath+"/"+s.mei+"/link", "").at("token").(string)
	body := fmt.Sprintf(`{"token":%q,"password":%q}`, token, password)
	main.want(200, "PATCH", one, patch(`{"op":"replace","path":"displayName","value":"Mei"}`))
	equal(t, "kept", s.one("SELECT (reset_hash IS NOT NULL)::text FROM users WHERE account_id = $1", s.mei), "true")
	main.want(200, "PATCH", one, patch(`{"op":"replace","path":"userName","value":"mei@example.org"}`))
	s.anonymous().want(400, "POST", passwordPath, body)
	s.signIn("mei@example.org")
}

func TestScimLastAdministrator(t *testing.T) {
	t.Parallel()
	s, ada, main, _ := scimSite(t)
	const same = `"userName":"ada@example.com"`
	one := scimUsers + "/" + main.newUser(`{`+same+`,"externalId":"1"}`)
	off := patch(`{"op":"replace","path":"active","value":false}`)
	move := patch(`{"op":"replace","path":"userName","value":"typo@example.com"}`)
	refuse := func(when string) {
		t.Helper()
		for _, op := range [][2]string{{"PATCH", off}, {"PUT", `{` + same + `,"active":"false"}`}, {"PATCH", move}} {
			main.want(400, op[0], one, op[1]).refused("400", "mutability")
		}
		main.want(400, "DELETE", one, "").refused("400", "mutability")
		ada.want(200, "GET", peoplePath, "")
		equal(t, when, ada.want(200, "GET", provisioning, "").at(0, "problem"), "administrator")
	}
	refuse("alone")
	// Someone who has no way to sign in doesn't count.
	ada.want(200, "POST", peoplePath, `{"name":"Root","email":"root@example.com","administrator":true}`)
	refuse("the other was only invited")
	main.want(200, "PATCH", one, patch(`{"op":"replace","path":"displayName","value":"Ada B."}`))

	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"administrator":true}`)
	main.want(200, "PATCH", one, move)
	main.want(200, "PATCH", one, off)
	mei := scimUsers + "/" + main.newUser(`{"userName":"mei@example.com"}`)
	main.want(400, "DELETE", mei, "").refused("400", "mutability")
}

// mapSCIM sends one group's name to a group here, and takes the members from SCIM.
func mapSCIM(name, id, admins string) string {
	return fmt.Sprintf(`{"passwords":true,"accountDomains":[],"groupsSource":"scim","groups":[{"providerGroup":%q,"groupId":%q}],"administratorGroups":[%s]}`, name, id, admins)
}

func TestScimGroups(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	twoProviders(t, s)
	support := s.newGroup(ada, "Support")
	ada.want(200, "POST", demoRoles+"/3", `{"groupId":["`+support+`"]}`)
	ada.want(201, "POST", groupUsers+support, person(s.ada))
	ada.want(400, "PUT", settingsPath, mapSCIM("Team A", support, "")) // no token yet
	ada.want(400, "PUT", settingsPath, `{"passwords":true,"accountDomains":[],"groupsSource":"other"}`)
	main, partners := s.bearer(ada.scimToken("main", false)), s.bearer(ada.scimToken("partners", false))
	main.newUser(`{"userName":"mei@example.com"}`)
	main.newUser(`{"userName":"noam@example.com"}`)
	kim := partners.newUser(`{"userName":"kim@example.com"}`)
	who := func() string {
		t.Helper()
		list := ada.want(200, "GET", groupPath+"/member?groupId="+support, "")
		return list.texts(list.at("values"), "accountId")
	}
	ids := func(all ...string) string { slices.Sort(all); return strings.Join(all, ", ") }
	sorted := func() string { t.Helper(); return ids(strings.Split(who(), ", ")...) }
	value := func(id string) string { return `{"value":"` + id + `"}` }

	made := main.want(201, "POST", scimGroups, `{"displayName":"Team A","externalId":"g","members":[`+value(s.mei)+`]}`)
	one := scimGroups + "/" + made.at("id").(string)
	equal(t, "member", made.at("members", 0, "value"), s.mei)
	main.want(409, "POST", scimGroups, `{"displayName":"Team A"}`).refused("409", "uniqueness")
	partners.want(201, "POST", scimGroups, `{"displayName":"Team A","members":[`+value(kim)+`]}`)
	partners.want(404, "GET", one, "")
	partners.want(404, "DELETE", one, "")
	equal(t, "doesn't count yet", who(), s.ada)

	// The provider's group is there already, so choosing it changes everything at once.
	ada.want(204, "PUT", settingsPath, mapSCIM("Team A", support, ""))
	equal(t, "source", ada.want(200, "GET", settingsPath, "").at("groupsSource"), "scim")
	equal(t, "exactly the provider's", who(), s.mei)
	ada.want(400, "POST", groupUsers+support, person(noamID))
	const project = restPath + "/project/DEMO"
	noam.want(404, "GET", project, "")

	for _, tc := range []struct{ operations, want string }{
		{`{"op":"add","path":"members","value":[` + value(noamID) + `]}`, ids(s.mei, noamID)},
		{`{"op":"Add","path":"members","value":[` + value(noamID) + `]}`, ids(s.mei, noamID)},
		{`{"op":"remove","path":"members[value eq \"` + noamID + `\"]"}`, s.mei},
		{`{"op":"remove","path":"members[value eq \"` + noamID + `\"]"}`, s.mei},
		{`{"op":"add","value":{"members":[` + value(noamID) + `]}}`, ids(s.mei, noamID)},
		{`{"op":"Remove","path":"members","value":[` + value(s.mei) + `]}`, noamID},
		{`{"op":"replace","path":"members","value":[` + value(s.mei) + `]}`, s.mei},
		{`{"op":"replace","value":{"id":"x","displayName":"Team A","members":` + value(noamID) + `}}`, noamID},
		{`{"op":"remove","path":"members"}`, ""},
		{`{"op":"add","path":"members","value":[` + value(s.mei) + `]},{"op":"add","path":"members","value":[` + value(noamID) + `]}`, ids(s.mei, noamID)},
		{`{"op":"replace","path":"displayName","value":"Team B"}`, ""},
		{`{"op":"replace","path":"displayName","value":"Team A"}`, ids(s.mei, noamID)},
	} {
		main.want(204, "PATCH", one, patch(tc.operations))
		equal(t, tc.operations, sorted(), tc.want)
	}
	noam.want(200, "GET", project, "")
	for _, tc := range []struct{ operation, kind string }{
		{`{"op":"remove","path":"members","value":"x"}`, "invalidValue"},
		{`{"op":"remove","path":"members","value":[{"display":"Mei"}]}`, "invalidValue"},
		{`{"op":"remove","path":"members[display eq \"Mei\"]"}`, "invalidFilter"},
		{`{"op":"add","path":"members","value":[` + value(kim) + `]}`, "invalidValue"},
		{`{"op":"add","path":"members","value":[` + value(s.ada) + `]}`, "invalidValue"},
		{`{"op":"remove","path":"displayName"}`, "mutability"},
		{`{"op":"replace","path":"displayName","value":""}`, "invalidValue"},
	} {
		main.want(400, "PATCH", one, patch(tc.operation)).refused("400", tc.kind)
		equal(t, "unchanged after "+tc.operation, sorted(), ids(s.mei, noamID))
	}

	// Signing in doesn't change them, and neither does the other provider.
	equal(t, "PUT", len(main.want(200, "PUT", one, `{"displayName":"Team A","members":[`+value(noamID)+`]}`).at("members").([]any)), 1)
	equal(t, "after PUT", who(), noamID)
	issuer := newIssuer(t, s)
	issuer.claimed(t, s, `{"groups":[]}`)
	equal(t, "after signing in", who(), noamID)
	twoProviders(t, s)

	// Someone deleted leaves, and a new empty group takes nobody away.
	main.want(204, "DELETE", scimUsers+"/"+noamID, "")
	equal(t, "after deleting Noam", who(), "")
	main.want(204, "PATCH", one, patch(`{"op":"add","path":"members","value":[`+value(s.mei)+`]}`))
	mei.want(200, "GET", project, "")
	main.want(204, "DELETE", one, "")
	equal(t, "after deleting the group", who(), "")
	s.exec("INSERT INTO group_members SELECT id, $1 FROM groups WHERE id::text = $2", s.ada, support)
	main.want(201, "POST", scimGroups, `{"displayName":"Team A"}`)
	equal(t, "nobody left yet", who(), s.ada)

	// The settings can still be saved after the token is gone.
	ada.want(204, "DELETE", provisioning+"/main", "")
	ada.want(204, "PUT", settingsPath, `{"passwords":true,"accountDomains":[]}`)
	ada.want(204, "PUT", settingsPath, `{"passwords":true,"accountDomains":[],"groupsProvider":"partners"}`)
	equal(t, "the other provider's", who(), kim)
}

func TestScimAdministrators(t *testing.T) {
	t.Parallel()
	s, ada, main, _ := scimSite(t)
	is := func(id string) string {
		t.Helper()
		return s.one("SELECT administrator::text FROM users WHERE account_id = $1", id)
	}
	main.newUser(`{"userName":"mei@example.com"}`)
	one := scimGroups + "/" + main.want(201, "POST", scimGroups, `{"displayName":"Root","members":[{"value":"`+s.mei+`"}]}`).at("id").(string)
	const chosen = `{"passwords":true,"accountDomains":[],"groupsSource":"scim","administratorGroups":["Root"]}`
	ada.want(204, "PUT", settingsPath, chosen)
	equal(t, "Mei", is(s.mei), "true")
	equal(t, "Ada isn't the provider's", is(s.ada), "true")

	// Now she is, and only the group counts.
	main.newUser(`{"userName":"ada@example.com"}`)
	main.want(204, "PATCH", one, patch(`{"op":"add","path":"members","value":[{"value":"`+s.ada+`"}]}`))
	main.want(204, "PATCH", one, patch(`{"op":"remove","path":"members[value eq \"`+s.ada+`\"]"}`))
	equal(t, "Ada", is(s.ada), "false")
	ada.want(403, "GET", settingsPath, "")

	// Mei is the last one, whichever way she would go.
	main.want(400, "PATCH", one, patch(`{"op":"remove","path":"members"}`)).refused("400", "mutability")
	main.want(400, "PATCH", one, patch(`{"op":"replace","path":"displayName","value":"Other"}`)).refused("400", "mutability")
	main.want(400, "PUT", one, `{"displayName":"Root","members":[]}`).refused("400", "mutability")
	main.want(400, "DELETE", one, "").refused("400", "mutability")
	main.want(400, "DELETE", scimUsers+"/"+s.mei, "").refused("400", "mutability")
	equal(t, "Mei", is(s.mei), "true")
	equal(t, "members", main.want(200, "GET", one, "").at("members", 0, "value"), s.mei)

	// The settings can't lock everyone out either.
	mei := s.signIn("mei@example.com")
	main.want(201, "POST", scimGroups, `{"displayName":"Empty"}`)
	refusal := mei.want(400, "PUT", settingsPath, strings.Replace(chosen, "Root", "Empty", 1))
	if refusal.at("errors", "groupsSource") == nil {
		t.Error("no reason")
	}
	equal(t, "Mei", is(s.mei), "true")
}

func TestScimLargeGroup(t *testing.T) {
	t.Parallel()
	s, ada, main, _ := scimSite(t)
	support := s.newGroup(ada, "Support")
	s.exec(`WITH made AS (INSERT INTO users (email, display_name, password_hash) SELECT 'p' || n || '@example.com', 'P', '' FROM generate_series(1, 10000) n RETURNING account_id, email)
		INSERT INTO scim_users (account_id, provider, user_name) SELECT account_id, 'main', email FROM made`)
	var members string
	if err := s.db.QueryRow(t.Context(), "SELECT json_agg(json_build_object('value', account_id))::text FROM scim_users").Scan(&members); err != nil {
		t.Fatal(err)
	}
	one := scimGroups + "/" + main.want(201, "POST", scimGroups, `{"displayName":"All"}`).at("id").(string)
	ada.want(204, "PUT", settingsPath, mapSCIM("All", support, ""))
	in := func() any {
		return ada.want(200, "GET", groupPath+"/member?maxResults=1&groupId="+support, "").at("total")
	}
	main.want(204, "PATCH", one, patch(`{"op":"add","path":"members","value":`+members+`}`))
	equal(t, "all", in(), 10000.0)
	equal(t, "PUT", len(main.want(200, "PUT", one, `{"displayName":"All","members":`+members+`}`).at("members").([]any)), 10000)
	equal(t, "without members", main.want(200, "GET", one+"?excludedAttributes=members", "").at("members"), nil)
	main.want(204, "PATCH", one, patch(`{"op":"remove","path":"members"}`))
	equal(t, "nobody", in(), 0.0)
}

func TestScimLists(t *testing.T) {
	t.Parallel()
	_, _, main, partners := scimSite(t)
	for i := range 3 {
		main.newUser(fmt.Sprintf(`{"userName":"kim%d@example.com","externalId":"Kim-%d","displayName":"Kim \"%d\"","emails":[{"value":"k%d@example.org","type":"work"}]}`, i, i, i, i))
	}
	partners.newUser(`{"userName":"other@example.com"}`)
	mine := main.want(200, "GET", scimUsers, "")
	id := mine.at("Resources", 1, "id").(string)
	group := main.want(201, "POST", scimGroups, `{"displayName":"Team A","externalId":"g","members":[{"value":"`+id+`"}]}`).at("id").(string)
	for _, tc := range []struct {
		path, filter string
		want         int
	}{
		{scimUsers, "", 3},
		{scimUsers, `userName eq "KIM1@example.com"`, 1},
		{scimUsers, `USERNAME EQ "kim1@example.com"`, 1},
		{scimUsers, coreUser + `:userName eq "kim1@example.com"`, 1},
		{scimUsers, `externalId eq "Kim-1"`, 1},
		{scimUsers, `externalId eq "kim-1"`, 0},
		{scimUsers, `displayName eq "kim \"1\""`, 1},
		{scimUsers, `emails eq "K1@example.org"`, 1},
		{scimUsers, `emails.value eq "k1@example.org"`, 1},
		{scimUsers, `emails[type eq "work"].value eq "k1@example.org"`, 1},
		{scimUsers, `id eq "` + id + `" and externalId eq "Kim-1"`, 1},
		{scimUsers, `id eq "` + id + `" and externalId eq "Kim-2"`, 0},
		{scimUsers, `userName eq "other@example.com"`, 0},
		{scimUsers, `userName eq "' OR 1=1 --"`, 0},
		{scimGroups, `displayName eq "Team A"`, 1},
		{scimGroups, `displayName eq "team a"`, 0},
		{scimGroups, `externalId eq "g"`, 1},
		{scimGroups, `id eq "` + group + `" and members eq "` + id + `"`, 1},
		{scimGroups, `members.value eq "other"`, 0},
	} {
		got := main.want(200, "GET", filtered(tc.path, tc.filter), "")
		equal(t, tc.filter, got.at("totalResults"), float64(tc.want))
		equal(t, tc.filter+" shown", len(got.at("Resources").([]any)), tc.want)
	}
	for _, bad := range []string{`userName`, `userName co "x"`, `userName eq x`, `userName eq "x" or id eq "y"`, `title eq "x"`, `userName.x eq "x"`, `(userName eq "x")`, `userName eq "x`} {
		main.want(400, "GET", filtered(scimUsers, bad), "").refused("400", "invalidFilter")
	}
	main.want(400, "GET", filtered(scimUsers, "userName eq \"a\\u0000\""), "").refused("400", "invalidValue")

	seen := map[any]bool{}
	for _, start := range []string{"-5", "2", "3", "4"} {
		page := main.want(200, "GET", scimUsers+"?count=1&startIndex="+start, "")
		equal(t, "total", page.at("totalResults"), 3.0)
		for _, u := range page.at("Resources").([]any) {
			seen[u.(map[string]any)["id"]] = true
		}
	}
	equal(t, "each once", len(seen), 3)
	equal(t, "only the total", len(main.want(200, "GET", scimUsers+"?count=0", "").at("Resources").([]any)), 0)
	main.want(400, "GET", scimUsers+"?count=x", "").refused("400", "invalidValue")

	short := main.want(200, "GET", scimUsers+"/"+id+"?attributes=userName,emails.value", "").body.(map[string]any)
	equal(t, "chosen", len(short), 4) // with id and schemas
	equal(t, "without members", main.want(200, "GET", scimGroups+"?excludedAttributes=members", "").at("Resources", 0, "members"), nil)
	equal(t, "PATCH with attributes", main.want(200, "PATCH", scimGroups+"/"+group+"?attributes=displayName", patch(`{"op":"replace","path":"externalId","value":"h"}`)).at("displayName"), "Team A")
}
