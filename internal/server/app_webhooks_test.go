package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/oauth2"
)

const (
	appHooks    = "/rest/api/3/webhook"
	appPrograms = "/rest/gidora/1/oauth/apps"
	hookScopes  = "read:jira-work manage:jira-webhook"
	hookProgram = `{"name":"Builds","description":"","redirects":["https://build.example.org/back","http://127.0.0.1/back"],"scopes":["read:jira-work","manage:jira-webhook"],"active":true,"confidential":false}`
	hookTarget  = "https://build.example.org/events"
	createdHook = `{"events":["jira:issue_created"],"jqlFilter":""}`
)

func (h *hookSite) program() string {
	return h.ada.want(201, "POST", appPrograms, hookProgram).at("id").(string)
}

func (h *hookSite) grant(person *client, id, scopes string) *client {
	h.t.Helper()
	const consent = "/rest/gidora/1/oauth/consent"
	const back = "https://build.example.org/back"
	verifier := oauth2.GenerateVerifier()
	q := url.Values{"response_type": {"code"}, "client_id": {id}, "redirect_uri": {back}, "scope": {scopes}, "code_challenge_method": {"S256"}, "code_challenge": {oauth2.S256ChallengeFromVerifier(verifier)}}.Encode()
	rev := person.want(200, "POST", consent, fmt.Sprintf(`{"query":%q}`, q)).at("revision")
	answer := person.want(200, "POST", consent, fmt.Sprintf(`{"query":%q,"decision":"allow","revision":%q}`, q, rev))
	redirect, err := url.Parse(answer.at("location").(string))
	if err != nil {
		h.t.Fatal(err)
	}
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {id}, "redirect_uri": {back}, "code_verifier": {verifier}, "code": {redirect.Query().Get("code")}}
	c := h.anonymous()
	c.header.Set("Content-Type", "application/x-www-form-urlencoded")
	token := c.want(200, "POST", "/oauth/token", form.Encode()).at("access_token").(string)
	c.header.Set("Authorization", "Bearer "+token)
	c.header.Set("Content-Type", "application/json")
	return c
}

func registration(target, hooks string) string {
	return fmt.Sprintf(`{"url":%q,"webhooks":[%s]}`, target, hooks)
}

func TestAppWebhookRegistration(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	id := h.program()
	token := h.ada.want(201, "POST", "/rest/gidora/1/tokens", `{"name":"Build"}`).at("token").(string)
	for _, c := range []*client{h.anonymous(), h.ada, h.mei, h.withToken("ada@example.com", token), h.grant(h.mei, id, "manage:jira-webhook"), h.grant(h.ada, id, "read:jira-work")} {
		c.want(403, "GET", appHooks, "")
		c.want(403, "POST", appHooks, registration(hookTarget, createdHook))
		c.want(403, "GET", appHooks+"/failed", "")
		c.want(403, "PUT", appHooks+"/refresh", `{"webhookIds":[1]}`)
		c.want(403, "DELETE", appHooks, `{"webhookIds":[1]}`)
	}
	app := h.grant(h.mei, id, hookScopes)
	other := h.grant(h.ada, id, hookScopes)
	other.want(403, "GET", webhookPath, "")
	for _, target := range []string{"https://build.example.org:444/events", "https://build.example.org.other.example", "http://127.0.0.1/events", "https://build.example.org@other.example", "https://build.example.org/#x", hookTarget + "\x00"} {
		app.want(400, "POST", appHooks, registration(target, createdHook))
	}
	app.want(400, "POST", appHooks, registration(hookTarget, strings.Repeat(createdHook+",", 100)+createdHook))
	app.want(400, "DELETE", appHooks, `{"webhookIds":[]}`)
	app.want(400, "GET", appHooks+"/failed?after=-1", "")
	result := app.want(200, "POST", appHooks, registration(hookTarget, createdHook+`,
 {"events":["jira:issue_updated"],"jqlFilter":"summary ~ x"},
 {"events":["worklog_created"],"jqlFilter":""},
 {"events":["comment_created"],"jqlFilter":"project = DEMO","issuePropertyKeysFilter":["test"]},
 {"events":["jira:issue_updated"],"jqlFilter":"status IS EMPTY"},
 {"events":["jira:issue_created"]},
 {"events":["jira:version_created"],"jqlFilter":""},
 {"events":["jira:issue_updated"],"jqlFilter":"project = DEMO ORDER BY key"},
 {"events":["jira:issue_updated"],"jqlFilter":"project = DEMO","fieldIdsFilter":["x\u0000y"]},
 {"events":["comment_updated"],"jqlFilter":"project IN (DEMO)"}`))
	for i := 1; i <= 8; i++ {
		if result.at("webhookRegistrationResult", i, "errors", 0) == "" {
			t.Fatal("missing error")
		}
	}
	first := result.at("webhookRegistrationResult", 0, "createdWebhookId")
	app.want(400, "POST", appHooks, registration(hookTarget+"/other", createdHook))
	if text := fmt.Sprint(h.ada.want(200, "GET", auditPath+"?limit=100", "").body); strings.Contains(text, "/events") || strings.Contains(text, "project IN (DEMO)") || strings.Contains(text, "oat_") {
		t.Fatal("registration details in history")
	}
	ids := fmt.Sprintf(`{"webhookIds":[%v,999999]}`, first)
	equal(t, "private", other.want(200, "GET", appHooks, "").at("total"), float64(0))
	other.want(202, "DELETE", appHooks, ids)
	other.want(200, "PUT", appHooks+"/refresh", ids)
	equal(t, "site", len(h.ada.want(200, "GET", webhookPath, "").body.([]any)), 0)
	h.ada.want(404, "GET", fmt.Sprint(webhookPath, "/", first), "")
	equal(t, "program", h.ada.want(200, "GET", appPrograms, "").at(0, "webhookCount"), float64(2))
	equal(t, "personal", h.mei.want(200, "GET", "/rest/gidora/1/oauth/grants", "").at(0, "webhookCount"), float64(2))
	renewed := app.want(200, "PUT", appHooks+"/refresh", ids)
	page := app.want(200, "GET", appHooks+"?maxResults=1", "")
	equal(t, "first", page.at("values", 0, "id"), first)
	equal(t, "expiry", page.at("values", 0, "expirationDate"), renewed.at("expirationDate"))
	equal(t, "more", page.at("isLast"), false)
	many := app.want(200, "POST", appHooks, registration(hookTarget, strings.Repeat(createdHook+",", 3)+createdHook))
	if many.at("webhookRegistrationResult", 3, "errors", 0) == "" {
		t.Fatal("limit")
	}
	app.want(202, "DELETE", appHooks, ids)
	equal(t, "remaining", app.want(200, "GET", appHooks, "").at("total"), float64(4))
	h.exec("UPDATE webhooks SET expires_at=now()")
	app.want(200, "PUT", appHooks+"/refresh", ids)
	equal(t, "expired", app.want(200, "GET", appHooks, "").at("total"), float64(0))
}

func TestAppWebhookDelivery(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	id := h.program()
	app := h.grant(h.mei, id, hookScopes)
	outsider := h.grant(h.signIn("noam@example.com"), id, hookScopes)
	outsider.want(200, "POST", appHooks, registration(hookTarget, createdHook))
	app.want(200, "POST", appHooks, registration(hookTarget, `{"events":["jira:issue_created","jira:issue_updated","comment_created","comment_deleted","jira:issue_deleted"],"jqlFilter":"project = DEMO","fieldIdsFilter":["summary"]}`))
	// Substitute the test receiver only after the registration checks.
	h.exec("UPDATE webhooks SET url=$1", h.receiver.url)
	h.ada.want(201, "POST", issuePath, newIssueBody("Build"))
	equal(t, "only a member", h.waiting(), 1)
	h.receiver.answer(400, "")
	got := h.deliver()
	equal(t, "created", kinds(got), "jira:issue_created")
	mac := hmac.New(sha256.New, []byte(strings.TrimPrefix(app.header.Get("Authorization"), "Bearer ")))
	mac.Write([]byte("gidora-webhook-v1\n" + hookTarget))
	equal(t, "signed", got[0].signed(hex.EncodeToString(mac.Sum(nil))), true)
	h.ada.want(204, "PUT", oneIssue, `{"fields":{"labels":["x"]}}`)
	equal(t, "field", kinds(h.deliver()), "")
	h.ada.want(204, "PUT", oneIssue, summary("Next"))
	equal(t, "matching", kinds(h.deliver()), "jira:issue_updated")
	h.exec("UPDATE webhook_deliveries SET tried_at=now()")
	failed := app.want(200, "GET", appHooks+"/failed?maxResults=1", "")
	equal(t, "ties", len(failed.at("values").([]any)), 2)
	if !strings.Contains(failed.at("values", 0, "body").(string), "Next") {
		t.Fatal("missing current body")
	}
	equal(t, "cursor", len(app.want(200, "GET", strings.TrimPrefix(failed.at("next").(string), h.url), "").at("values").([]any)), 0)
	equal(t, "private", len(outsider.want(200, "GET", appHooks+"/failed", "").at("values").([]any)), 0)
	limited := limitedBody(mentioning(), `{"type":"role","value":"Administrator"}`)
	hidden := h.ada.want(201, "POST", itsComments, limited).at("id").(string)
	h.ada.want(204, "DELETE", itsComments+"/"+hidden, "")
	equal(t, "hidden comment", h.waiting(), 0)
	comment := h.ada.want(201, "POST", itsComments, commentBody("Visible")).at("id").(string)
	h.ada.want(200, "PUT", itsComments+"/"+comment, limited)
	equal(t, "hidden before sending", kinds(h.deliver()), "")
	h.ada.want(201, "POST", itsComments, commentBody("Visible"))
	h.ada.archive("DEMO-1")
	equal(t, "archived", kinds(h.deliver()), "")
	equal(t, "hidden failures", len(app.want(200, "GET", appHooks+"/failed", "").at("values").([]any)), 0)
	h.ada.unarchive("DEMO-1")
	h.receiver.answer(200, "")
	h.ada.want(204, "DELETE", oneIssue, "")
	deleted := h.deliver()
	equal(t, "deleted", kinds(deleted), "jira:issue_deleted")
	equal(t, "ID only", len(deleted[0].body["issue"].(map[string]any)), 1)
}

func TestAppWebhookWithdrawal(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	id := h.program()
	app := h.grant(h.mei, id, hookScopes)
	app.want(200, "POST", appHooks, registration(hookTarget, createdHook))
	h.exec("UPDATE webhooks SET url=$1", h.receiver.url)
	h.ada.want(201, "POST", issuePath, newIssueBody("One"))
	h.ada.want(201, "POST", issuePath, newIssueBody("Two"))
	h.receiver.answer(503, "")
	h.receiver.meanwhile(func(string) {
		status, err := h.mei.send("DELETE", "/rest/gidora/1/oauth/grants/"+id, "")
		if status != 204 || err != nil {
			t.Errorf("withdraw: %d %v", status, err)
		}
	})
	equal(t, "already sent", kinds(h.deliver()), "jira:issue_created")
	equal(t, "nothing waiting", h.waiting(), 0)
	equal(t, "nothing recorded", h.count("SELECT count(*) FROM webhook_deliveries"), 0)
	app.want(403, "GET", appHooks, "")
}

func TestAppWebhookRetryVisibility(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	_, level := secureDemo(h.ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+h.site.ada+`"}]}`)
	app := h.grant(h.mei, h.program(), hookScopes)
	app.want(200, "POST", appHooks, registration(hookTarget, createdHook))
	h.exec("UPDATE webhooks SET url=$1", h.receiver.url)
	h.ada.want(201, "POST", issuePath, newIssueBody("First"))
	h.receiver.answer(503, "")
	equal(t, "first", kinds(h.deliver()), "jira:issue_created")
	equal(t, "waiting", h.waiting(), 1)
	h.ada.want(204, "PUT", oneIssue, `{"fields":{"security":{"id":"`+level+`"}}}`)
	h.exec("UPDATE webhooks SET due_at=now()")
	h.exec("UPDATE webhook_events SET due_at=now()")
	equal(t, "hidden", kinds(h.deliver()), "")
	equal(t, "dropped", h.waiting(), 0)
	equal(t, "hidden history", len(app.want(200, "GET", appHooks+"/failed", "").at("values").([]any)), 0)
}

func TestAppWebhookProperties(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	app := h.grant(h.mei, h.program(), hookScopes)
	app.want(200, "POST", appHooks, registration(hookTarget, `{"events":["issue_property_set","issue_property_deleted"],"jqlFilter":"","issuePropertyKeysFilter":["build"]}`))
	equal(t, "key", app.want(200, "GET", appHooks, "").at("values", 0, "issuePropertyKeysFilter", 0), "build")
	h.exec("UPDATE webhooks SET url=$1", h.receiver.url)
	h.ada.want(201, "POST", issuePath, newIssueBody("Build"))
	const props = oneIssue + "/properties/"
	h.ada.want(201, "PUT", props+"other", "1")
	h.ada.want(201, "PUT", props+"build", "2")
	equal(t, "only build", h.waiting(), 1)
	got := h.deliver()
	equal(t, "set", kinds(got), "issue_property_set")
	equal(t, "value", got[0].body["property"].(map[string]any)["value"], float64(2))
	h.ada.want(204, "DELETE", props+"build", "")
	equal(t, "deleted", kinds(h.deliver()), "issue_property_deleted")
}

func TestAppWebhookEnds(t *testing.T) {
	for _, reason := range []string{"disabled", "scope", "deleted", "expired", "deactivated", "membership", "hook expiry"} {
		t.Run(reason, func(t *testing.T) {
			h := newHookSite(t)
			id := h.program()
			app := h.grant(h.mei, id, hookScopes)
			app.want(200, "POST", appHooks, registration(hookTarget, createdHook))
			h.exec("UPDATE webhooks SET url=$1", h.receiver.url)
			h.ada.want(201, "POST", issuePath, newIssueBody("Build"))
			equal(t, "waiting", h.waiting(), 1)
			switch reason {
			case "disabled":
				h.ada.want(200, "PUT", appPrograms+"/"+id, strings.Replace(hookProgram, `"active":true`, `"active":false`, 1))
			case "scope":
				h.ada.want(200, "PUT", appPrograms+"/"+id, strings.Replace(hookProgram, `,"manage:jira-webhook"`, "", 1))
			case "deleted":
				h.ada.want(204, "DELETE", appPrograms+"/"+id, "")
			case "expired":
				h.exec("UPDATE oauth_grants SET touched=now()-interval '91 days'")
			case "deactivated":
				h.ada.want(204, "PUT", "/rest/gidora/1/people/"+h.site.mei, `{"active":false}`)
			case "membership":
				h.ada.want(204, "DELETE", "/rest/gidora/1/project/DEMO/member/"+h.site.mei, "")
			case "hook expiry":
				h.exec("UPDATE webhooks SET expires_at=now()")
			}
			equal(t, "silent", kinds(h.deliver()), "")
			if err := h.hooks.Forget(t.Context()); err != nil {
				t.Fatal(err)
			}
			equal(t, "cleaned", h.waiting(), 0)
		})
	}
}

func TestAppWebhookSprints(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	id := h.program()
	for _, person := range []*client{h.mei, h.signIn("noam@example.com")} {
		app := h.grant(person, id, hookScopes)
		app.want(200, "POST", appHooks, registration(hookTarget, `{"events":["sprint_created","sprint_deleted"],"jqlFilter":""}`))
	}
	h.exec("UPDATE webhooks SET url=$1", h.receiver.url)
	plan := h.ada.planner()
	sprint := plan.create("One")
	equal(t, "member only", kinds(h.deliver()), "sprint_created")
	h.ada.want(204, "DELETE", sprintPath+"/"+sprint, "")
	got := h.deliver()
	equal(t, "deleted", kinds(got), "sprint_deleted")
	equal(t, "only the ID", len(got[0].body["sprint"].(map[string]any)), 1)
	plan.create("Two")
	h.ada.want(204, "POST", demoPath+"/archive", "")
	equal(t, "archive", kinds(h.deliver()), "")
}

func TestAppWebhookCapacity(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	id := h.program()
	app := h.grant(h.mei, id, hookScopes)
	app.want(200, "POST", appHooks, registration(hookTarget, createdHook))
	h.exec(`INSERT INTO webhook_events(webhook_id,kind,actor,about)
 SELECT id,'jira:issue_created',owner,'earlier' FROM webhooks CROSS JOIN generate_series(1,200)`)
	h.hook("/site", "jira:issue_created", "")
	h.ada.want(201, "POST", issuePath, newIssueBody("Over the limit"))
	equal(t, "only site enqueued", h.waiting(), 201)
	// Fill the other slots without making a hundred HTTP requests.
	h.grant(h.ada, id, hookScopes)
	h.exec(`INSERT INTO webhooks(name,url,events,owner,grant_id,expires_at)
 SELECT 'Other',$1,'{jira:issue_created}',account_id,id,now()+interval '1 day'
 FROM oauth_grants CROSS JOIN generate_series(1,99) WHERE account_id=$2`, hookTarget, h.site.ada)
	result := app.want(200, "POST", appHooks, registration(hookTarget, createdHook))
	if result.at("webhookRegistrationResult", 0, "errors", 0) == "" {
		t.Fatal("program limit")
	}
	equal(t, "site total", len(h.ada.want(200, "GET", webhookPath, "").body.([]any)), 1)
}
