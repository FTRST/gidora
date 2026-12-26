package server

import "testing"

func TestNotificationSettings(t *testing.T) {
	t.Parallel()
	const path = "/rest/gidora/1/notification-settings"
	s, ada, mei, _, _ := newIssueSite(t)
	smtp, emails := withMail(s)
	s.anonymous().want(401, "GET", path, "")
	equal(t, "usual", mei.want(200, "GET", path, "").at("status"), "all")
	for _, body := range []string{"null", `[]`, `{"status":"sometimes"}`, `{"status":null}`, `{"other":"all"}`, `{"status":"none","other":"all"}`} {
		mei.want(400, "PUT", path, body)
	}
	equal(t, "still usual", mei.want(200, "GET", path, "").at("status"), "all")

	ada.want(201, "POST", issuePath, newIssueBody("Broken"))
	mei.want(204, "POST", watchersPath, `"`+s.mei+`"`)
	mei.want(204, "PUT", path, `{"comment":"none","mention":"app"}`)
	addComment(ada, "DEMO-1", "Quiet")
	unread(mei, 0)
	id := ada.want(201, "POST", watchedIssue+"/comment", `{"body":`+mentioning(s.mei)+`}`).at("id").(string)
	unread(mei, 1)
	equal(t, "only in the app", deliver(s, emails, smtp), 0)

	// Someone who doesn't want mentions still hears about the comment.
	mei.want(204, "PUT", path, `{"comment":"all","mention":"none"}`)
	ada.want(201, "POST", watchedIssue+"/comment", `{"body":`+mentioning(s.mei)+`}`)
	unread(mei, 2)
	equal(t, "kind", mei.want(200, "GET", inbox, "").at("values", 0, "kind"), "comment")
	equal(t, "by email", deliver(s, emails, smtp), 1)

	// An edit only tells about mentions, and there is no wish for those.
	ada.want(200, "PUT", watchedIssue+"/comment/"+id, commentBody("Nobody"))
	ada.want(200, "PUT", watchedIssue+"/comment/"+id, `{"body":`+mentioning(s.mei)+`}`)
	unread(mei, 2)

	// A choice also applies to emails that wait.
	ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":"`+s.mei+`"}`)
	mei.want(204, "PUT", path, `{"assignment":"app"}`)
	equal(t, "held back", deliver(s, emails, smtp), 0)
	unread(mei, 3)

	saved := mei.want(200, "GET", path, "")
	for kind, want := range map[string]string{"assignment": "app", "mention": "none", "status": "all", "comment": "all"} {
		equal(t, kind, saved.at(kind), want)
	}
	equal(t, "only mine", ada.want(200, "GET", path, "").at("mention"), "all")
}
