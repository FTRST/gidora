package server

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/auth"
	"golang.org/x/oauth2"
)

func TestOAuthScopes(t *testing.T) {
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string
			Scopes      []string `json:"x-oauth-scopes"`
		}
	}
	data, err := os.ReadFile("../../api/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	for path, methods := range doc.Paths {
		for method, op := range methods {
			policy := auth.OAuthScope(strings.ToUpper(method) + " " + path)
			if len(op.Scopes) != 0 && policy != "closed" && policy != strings.Join(op.Scopes, " ") {
				t.Errorf("%s requires %v, got %q", op.OperationID, op.Scopes, policy)
			}
			if policy == "" {
				t.Errorf("decide scope for %s", op.OperationID)
			}
		}
	}
}

func TestOAuth(t *testing.T) {
	s, ada, mei, noam, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Private"))
	const apps = "/rest/gidora/1/oauth/apps"
	const consent = "/rest/gidora/1/oauth/consent"
	const body = `{"name":"Reports","description":"","redirects":["http://127.0.0.1/back"],"scopes":["read:jira-work","offline_access"],"active":true,"confidential":false}`
	mei.want(403, "POST", apps, body)
	ada.want(400, "POST", apps, strings.Replace(body, "127.0.0.1", "example.org", 1))
	id := ada.want(201, "POST", apps, body).at("id").(string)
	verifier := oauth2.GenerateVerifier()
	back := "http://127.0.0.1:3210/back"
	q := url.Values{"response_type": {"code"}, "client_id": {id}, "redirect_uri": {back}, "scope": {"read:jira-work offline_access"}, "state": {"a +&"}, "code_challenge_method": {"S256"}, "code_challenge": {oauth2.S256ChallengeFromVerifier(verifier)}}
	q.Set("redirect_uri", back+"/")
	mei.want(400, "POST", consent, fmt.Sprintf(`{"query":%q}`, q.Encode()))
	q.Set("redirect_uri", back)
	q.Set("scope", "write:jira-work")
	refused := mei.want(200, "POST", consent, fmt.Sprintf(`{"query":%q}`, q.Encode()))
	if !strings.Contains(refused.at("location").(string), "error=invalid_scope") {
		t.Fatal("unregistered scope accepted")
	}
	q.Set("scope", "read:jira-work offline_access")
	approve := func(c *client) string {
		preview := c.want(200, "POST", consent, fmt.Sprintf(`{"query":%q}`, q.Encode()))
		got := c.want(200, "POST", consent, fmt.Sprintf(`{"query":%q,"decision":"allow","revision":%q}`, q.Encode(), preview.at("revision")))
		u, err := url.Parse(got.at("location").(string))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "state", u.Query().Get("state"), "a +&")
		equal(t, "issuer", u.Query().Get("iss"), s.url)
		return u.Query().Get("code")
	}
	exchange := s.anonymous()
	exchange.header.Set("Content-Type", "application/x-www-form-urlencoded")
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {id}, "redirect_uri": {back}, "code_verifier": {verifier}, "code": {approve(noam)}}
	call := func(status int) reply { return exchange.want(status, "POST", "/oauth/token", form.Encode()) }
	program := s.anonymous()
	use := func(r reply) { program.header.Set("Authorization", "Bearer "+r.at("access_token").(string)) }
	use(call(200))
	program.want(404, "GET", issuePath+"/DEMO-1", "")
	call(400)
	program.want(401, "GET", issuePath+"/DEMO-1", "")
	form.Set("code", approve(mei))
	form.Set("code_verifier", oauth2.GenerateVerifier())
	call(400)
	form.Set("code_verifier", verifier)
	tokens := call(200)
	use(tokens)
	program.want(200, "GET", issuePath+"/DEMO-1", "")
	program.want(403, "POST", issuePath, newIssueBody("Forbidden"))
	program.want(403, "GET", apps, "")
	form = url.Values{"grant_type": {"refresh_token"}, "client_id": {id}, "refresh_token": {tokens.at("refresh_token").(string)}}
	use(call(200))
	// Set the spent marker explicitly so scheduling cannot affect this check.
	marker := func(value string) {
		if _, err := s.db.Exec(t.Context(), "UPDATE oauth_tokens SET spent=$1::text::timestamptz WHERE kind='refresh' AND spent IS NOT NULL", value); err != nil {
			t.Fatal(err)
		}
	}
	marker("infinity")
	call(400)
	program.want(200, "GET", issuePath+"/DEMO-1", "")
	marker("-infinity")
	call(400)
	program.want(401, "GET", issuePath+"/DEMO-1", "")
	form = url.Values{"grant_type": {"authorization_code"}, "client_id": {id}, "redirect_uri": {back}, "code_verifier": {verifier}, "code": {approve(mei)}}
	use(call(200))
	ada.want(204, "DELETE", "/rest/gidora/1/project/DEMO/member/"+s.mei, "")
	program.want(404, "GET", issuePath+"/DEMO-1", "")
	noam.want(404, "DELETE", "/rest/gidora/1/oauth/grants/"+id, "")
	mei.want(204, "DELETE", "/rest/gidora/1/oauth/grants/"+id, "")
	program.want(401, "GET", issuePath+"/DEMO-1", "")
}

func TestConfidentialProgram(t *testing.T) {
	s := newSite(t)
	ada := s.signIn("ada@example.com")
	const apps = "/rest/gidora/1/oauth/apps"
	const consent = "/rest/gidora/1/oauth/consent"
	const details = `{"name":"Private reports","description":"Only this program sees this","redirects":["https://reports.example.org/callback?view=1"],"scopes":["read:jira-user"],"active":true,"confidential":true}`
	ada.want(400, "POST", apps, strings.Replace(details, "Private", `Private\u0000`, 1))
	created := ada.want(201, "POST", apps, details)
	secret, id := created.at("secret").(string), created.at("id").(string)
	if _, ok := ada.want(200, "GET", apps, "").at(0).(map[string]any)["secret"]; ok {
		t.Fatal("secret listed")
	}
	verifier := oauth2.GenerateVerifier()
	back := "https://reports.example.org/callback?view=1"
	q := url.Values{"response_type": {"code"}, "scope": {"read:jira-user"}, "redirect_uri": {back}, "client_id": {id}, "code_challenge_method": {"S256"}, "code_challenge": {oauth2.S256ChallengeFromVerifier(verifier)}}
	preview := fmt.Sprintf(`{"query":%q}`, q.Encode())
	revision := ada.want(200, "POST", consent, preview).at("revision")
	decide := func(choice string) string {
		return ada.want(200, "POST", consent, fmt.Sprintf(`{"query":%q,"revision":%q,"decision":%q}`, q.Encode(), revision, choice)).at("location").(string)
	}
	if !strings.Contains(decide("deny"), "view=1&error=access_denied") {
		t.Fatal("denial did not preserve query")
	}
	callback, err := url.Parse(decide("allow"))
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {callback.Query().Get("code")}, "code_verifier": {verifier}, "redirect_uri": {back}}
	exchange := func(key string) *client {
		c := s.withToken(id, key)
		c.header.Set("Content-Type", "application/x-www-form-urlencoded")
		return c
	}
	fresh := ada.want(200, "POST", apps+"/"+id+"/secret", "").at("secret").(string)
	exchange(secret).want(401, "POST", "/oauth/token", form.Encode())
	c := exchange(fresh)
	tokens := c.want(200, "POST", "/oauth/token", form.Encode())
	if _, ok := tokens.body.(map[string]any)["refresh_token"]; ok {
		t.Fatal("unexpected refresh")
	}
	access := tokens.at("access_token").(string)
	delegated := s.anonymous()
	delegated.header.Set("Authorization", "Bearer "+access)
	delegated.want(200, "GET", "/rest/api/3/myself", "")
	delegated.want(403, "GET", auditPath, "")
	delegated.want(403, "GET", "/rest/gidora/1/tokens", "")
	if !strings.Contains(ada.want(200, "POST", consent, preview).at("location").(string), "code=") {
		t.Fatal("consent not remembered")
	}
	c.want(200, "POST", "/oauth/revoke", url.Values{"token": {access}}.Encode())
	delegated.want(401, "GET", "/rest/api/3/myself", "")
	ada.want(200, "PUT", apps+"/"+id, strings.Replace(details, `"active":true`, `"active":false`, 1))
	ada.want(404, "POST", consent, preview)
	ada.want(204, "DELETE", apps+"/"+id, "")
	var leaked bool
	err = s.db.QueryRow(t.Context(), `SELECT EXISTS (SELECT FROM audit_entries WHERE object_type='oauth_apps' AND
 (changes::text LIKE '%'||$1::text||'%' OR changes::text LIKE '%Only this program%' OR changes::text LIKE '%reports.example.org%'))`, fresh).Scan(&leaked)
	if err != nil || leaked {
		t.Fatal("unsafe audit entry", err)
	}
}

func TestBearerAPIToken(t *testing.T) {
	s := newSite(t)
	ada := s.signIn("ada@example.com")
	token := ada.want(201, "POST", "/rest/gidora/1/tokens", `{"name":"Build"}`).at("token").(string)
	script := s.anonymous()
	script.header.Set("Authorization", "Bearer "+token)
	equal(t, "account", script.want(200, "GET", "/rest/api/3/myself", "").at("accountId"), s.ada)
	script.want(403, "GET", "/rest/gidora/1/oauth/apps", "")
	script.want(403, "GET", "/rest/gidora/1/oauth/grants", "")
}
