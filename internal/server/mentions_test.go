package server

import (
	"fmt"
	"testing"
)

// mentioning is a document that mentions these accounts.
func mentioning(accounts ...string) string {
	text := `{"type":"text","text":"See"}`
	for _, id := range accounts {
		text += fmt.Sprintf(`,{"type":"mention","attrs":{"id":%q,"text":"@Someone"}}`, id)
	}
	return `{"type":"doc","version":1,"content":[{"type":"blockquote","content":[{"type":"paragraph","content":[` + text + `]}]}]}`
}

func TestMentions(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	kinds := func(c *client) string {
		t.Helper()
		got := c.want(200, "GET", inbox, "")
		return got.texts(got.at("values"), "kind")
	}
	watching := func(c *client) any {
		t.Helper()
		return c.want(200, "GET", watchersPath, "").at("isWatching")
	}
	describe := func(accounts ...string) {
		t.Helper()
		ada.want(204, "PUT", watchedIssue, `{"fields":{"description":`+mentioning(accounts...)+`}}`)
	}
	const start = `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"First","description":`

	// Noam has no access, so the text is saved and nobody tells them.
	ada.want(201, "POST", issuePath, start+mentioning(s.mei, s.mei, s.ada, noamID, "nobody")+`}}`)
	equal(t, "on creation", kinds(mei), "mention")
	equal(t, "watching", watching(mei), true)
	unread(ada, 0)
	unread(noam, 0)

	// Only a new mention counts, also for someone who stopped watching.
	mei.want(204, "DELETE", watchersPath+"?accountId="+s.mei, "")
	describe(s.mei)
	unread(mei, 1)
	describe()
	describe(s.mei)
	unread(mei, 2)
	equal(t, "still stopped", watching(mei), false)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+noamID+"?role=Viewer", "")
	unread(noam, 0)

	// A comment tells a person once, and an edit that mentions them once more.
	comment := func(accounts ...string) string { return `{"body":` + mentioning(accounts...) + `}` }
	id := ada.want(201, "POST", watchedIssue+"/comment", comment(s.mei)).at("id").(string)
	equal(t, "comment", kinds(mei), "mention, mention, mention")
	equal(t, "comment ID", mei.want(200, "GET", inbox, "").at("values", 0, "commentId"), id)
	mei.want(204, "POST", watchersPath, `"`+s.mei+`"`)
	id = ada.want(201, "POST", watchedIssue+"/comment", comment()).at("id").(string)
	unread(mei, 4)
	first := mei.want(200, "GET", inbox, "").at("values", 0, "id").(string)
	mei.want(204, "PUT", inbox+"/"+first, `{"read":true}`)
	path := watchedIssue + "/comment/" + id
	ada.want(200, "PUT", path, comment(noamID))
	unread(mei, 3)
	equal(t, "mentioned later", kinds(noam), "mention")
	equal(t, "now watching", watching(noam), true)
	for range 2 {
		ada.want(200, "PUT", path, comment(s.mei))
		ada.want(200, "PUT", path, comment())
	}
	unread(mei, 4)
	equal(t, "one row", kinds(mei), "mention, mention, mention, mention")

	// Being assigned says more than being mentioned.
	ada.want(204, "PUT", watchedIssue, `{"fields":{"assignee":{"accountId":"`+s.mei+`"},"description":`+mentioning(noamID)+`}}`)
	describe()
	ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":null}`)
	ada.want(204, "PUT", watchedIssue, `{"fields":{"assignee":{"accountId":"`+s.mei+`"},"description":`+mentioning(s.mei)+`}}`)
	equal(t, "assigned", kinds(mei), "assignment, assignment, mention, mention, mention, mention")
}

func TestPeopleToMention(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("First"))
	const search = "/user/viewissue/search?"
	equal(t, "by issue", mei.names(search+"issueKey=DEMO-1&query="), "Ada Bello, Mei Tanaka")
	equal(t, "by project", mei.names(search+"projectKey=DEMO&query=mei"), "Mei Tanaka")
	mei.want(400, "GET", "/rest/api/3"+search+"query=mei", "")
	noam.want(404, "GET", "/rest/api/3"+search+"issueKey=DEMO-1", "")
	noam.want(404, "GET", "/rest/api/3"+search+"projectKey=DEMO", "")
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+noamID+"?role=Viewer", "")
	equal(t, "a Viewer", mei.names(search+"issueKey=DEMO-1&accountId="+noamID), "Noam Levy")
	ada.want(204, "DELETE", "/rest/gidora/1/project/DEMO/member/"+noamID, "")

	const bulk = "/rest/api/3/user/bulk"
	mei.want(400, "GET", bulk, "")
	s.anonymous().want(401, "GET", bulk+"?accountId="+s.ada, "")
	got := mei.want(200, "GET", bulk+"?accountId="+s.ada+"&accountId="+noamID+"&accountId=nobody", "")
	equal(t, "only people Mei can see", got.texts(got.at("values"), "displayName"), "Ada Bello")
	equal(t, "last", got.at("isLast"), true)
	got = ada.want(200, "GET", bulk+"?maxResults=1&startAt=1&accountId="+s.ada+"&accountId="+s.mei, "")
	equal(t, "total", got.at("total"), float64(2))
	equal(t, "one person", len(got.at("values").([]any)), 1)
}
