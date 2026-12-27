package server

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/oauth2"
)

const development = "/rest/gidora/1/issue/DEMO-1/development"
const buildPath = "/rest/builds/0.1/"
const buildData = `{"properties":{"team":"red"},"builds":[{"pipelineId":"main","buildNumber":2,"updateSequenceNumber":4,"displayName":"Package","state":"successful","lastUpdated":"2026-12-01T10:00:00Z","url":"https://example.org/run","issueKeys":["DEMO-1","NONE-5","MÜLL-7"]}]}`

func sender(t *testing.T, admin, person *client, scope string) (*client, string) {
	t.Helper()
	back := "https://example.org/back"
	id := admin.want(201, "POST", "/rest/gidora/1/oauth/apps", fmt.Sprintf(`{"name":"Builder","redirects":[%q],"scopes":[%q],"active":true}`, back, scope)).at("id").(string)
	verifier := oauth2.GenerateVerifier()
	q := url.Values{"response_type": {"code"}, "client_id": {id}, "redirect_uri": {back}, "scope": {scope}, "code_challenge_method": {"S256"}, "code_challenge": {oauth2.S256ChallengeFromVerifier(verifier)}}
	const consent = "/rest/gidora/1/oauth/consent"
	revision := person.want(200, "POST", consent, fmt.Sprintf(`{"query":%q}`, q.Encode())).at("revision")
	got := person.want(200, "POST", consent, fmt.Sprintf(`{"query":%q,"decision":"allow","revision":%q}`, q.Encode(), revision))
	dest, err := url.Parse(got.at("location").(string))
	if err != nil {
		t.Fatal(err)
	}
	exchange := admin.site.anonymous()
	exchange.header.Set("Content-Type", "application/x-www-form-urlencoded")
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {id}, "redirect_uri": {back}, "code_verifier": {verifier}, "code": {dest.Query().Get("code")}}
	token := exchange.want(200, "POST", "/oauth/token", form.Encode()).at("access_token").(string)
	c := admin.site.anonymous()
	c.header.Set("Authorization", "Bearer "+token)
	return c, id
}

func TestDevelopment(t *testing.T) {
	_, ada, mei, noam, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Private"))
	const submit = buildPath + "bulk"
	const get = buildPath + "pipelines/main/builds/2"
	ada.want(403, "POST", submit, buildData)
	ordinary, _ := sender(t, ada, mei, "write:jira-work")
	ordinary.want(403, "POST", submit, buildData)
	a, id := sender(t, ada, mei, "send:gidora-development")
	b, _ := sender(t, ada, noam, "send:gidora-development")
	empty := func() { equal(t, "builds", len(mei.want(200, "GET", development, "").at("builds").([]any)), 0) }
	hidden := b.want(202, "POST", submit, buildData)
	empty()
	b.want(202, "DELETE", get, "")
	visible := a.want(202, "POST", submit, buildData)
	equal(t, "same reply", fmt.Sprint(hidden.body), fmt.Sprint(visible.body))
	equal(t, "unknown", fmt.Sprint(visible.at("unknownIssueKeys")), "[]")
	noam.want(404, "GET", development, "")
	mei.want(404, "GET", strings.Replace(development, "DEMO", "NONE", 1), "")
	a.want(403, "GET", development, "")
	b.want(404, "GET", get, "")
	b.want(202, "DELETE", get, "")
	for _, n := range []int{3, 4} {
		a.want(202, "POST", submit, strings.Replace(strings.Replace(buildData, "successful", "failed", 1), ":4,", fmt.Sprintf(":%d,", n), 1))
	}
	a.want(202, "DELETE", get+"?_updateSequenceNumber=3", "")
	equal(t, "state", a.want(200, "GET", get, "").at("state"), "successful")
	equal(t, "title", mei.want(200, "GET", development, "").at("builds", 0, "title"), "Package")
	a.want(400, "DELETE", buildPath+"bulkByProperties", "")
	a.want(400, "POST", submit, strings.Replace(buildData, "Package", `A\u0000B`, 1))
	bad := strings.Replace(buildData, "https://example.org/run", "javascript:alert(1)", 1)
	equal(t, "rejected", a.want(202, "POST", submit, bad).at("rejectedBuilds", 0, "key", "pipelineId"), "main")
	mei.want(204, "DELETE", "/rest/gidora/1/oauth/grants/"+id, "")
	a.want(401, "GET", get, "")
	equal(t, "retained", mei.want(200, "GET", development, "").at("builds", 0, "title"), "Package")
	ada.want(204, "DELETE", "/rest/gidora/1/oauth/apps/"+id, "")
	empty()
}

func TestDevelopmentRepository(t *testing.T) {
	_, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Review"))
	c, _ := sender(t, ada, mei, "send:gidora-development")
	const root = "/rest/devinfo/0.10/"
	const repo = root + "repository/demo"
	const data = `{"repositories":[{"id":"demo","name":"Source","url":"https://example.org","updateSequenceId":1,"commits":[{"id":"abc","displayId":"abc","author":{"name":"Ada Bello","email":"author@example.org"},"authorTimestamp":"2026-12-01T10:00:00Z","message":"First","fileCount":1,"updateSequenceId":2,"url":"https://example.org/abc","associations":[{"associationType":"issueKeys","values":["DEMO-1"]}]}]}],"properties":{"team":"red","part":"app"}}`
	c.want(202, "POST", root+"bulk", data)
	equal(t, "email", c.want(200, "GET", repo, "").at("commits", 0, "author", "email"), nil)
	equal(t, "exists", c.want(200, "GET", root+"existsByProperties?team=red", "").at("hasDataMatchingProperties"), true)
	c.want(202, "DELETE", repo+"/commit/abc?_updateSequenceId=1", "")
	equal(t, "count", mei.want(200, "GET", development, "").at("totalCommits"), float64(1))
	c.want(202, "DELETE", root+"bulkByProperties?team=red&part=other", "")
	c.want(200, "GET", repo, "")
	c.want(202, "DELETE", root+"bulkByProperties?team=red", "")
	c.want(404, "GET", repo, "")
	equal(t, "count", mei.want(200, "GET", development, "").at("totalCommits"), float64(0))
}

func TestDevelopmentDeployment(t *testing.T) {
	_, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Release"))
	c, _ := sender(t, ada, mei, "send:gidora-development")
	const root = "/rest/deployments/0.1/"
	const get = root + "pipelines/app/environments/test/deployments/1"
	const data = `{"deployments":[{"pipeline":{"id":"app","displayName":"App","url":"https://example.org"},"environment":{"id":"test","displayName":"Testing","type":"testing"},"deploymentSequenceNumber":1,"updateSequenceNumber":3,"description":"Notes","displayName":"Release","url":"https://example.org/1","state":"pending","lastUpdated":"2026-12-01T10:00:00Z","issueKeys":["DEMO-1"]}]}`
	c.want(202, "POST", root+"bulk", data)
	equal(t, "gate", c.want(200, "GET", get+"/gating-status", "").at("gatingStatus"), "allowed")
	equal(t, "environment", mei.want(200, "GET", development, "").at("deployments", 0, "detail"), "Testing")
	c.want(202, "DELETE", get+"?_updateSequenceNumber=3", "")
	c.want(404, "GET", get+"/gating-status", "")
}

func TestDevelopmentLimit(t *testing.T) {
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Busy"))
	c, id := sender(t, ada, mei, "send:gidora-development")
	if _, err := s.db.Exec(t.Context(), `INSERT INTO development(client,kind,repository,entity,environment,run,version,updated,properties,data)
 SELECT $1,'builds','','old','',n,1,'2026-01-01'::timestamptz+n*interval '1 minute','{}','{}' FROM generate_series(1,10000) n`, id); err != nil {
		t.Fatal(err)
	}
	c.want(202, "POST", buildPath+"bulk", buildData)
	equal(t, "newest", mei.want(200, "GET", development, "").at("builds", 0, "title"), "Package")
	c.want(404, "GET", buildPath+"pipelines/old/builds/1", "")
	c.want(200, "GET", buildPath+"pipelines/old/builds/2", "")
}
