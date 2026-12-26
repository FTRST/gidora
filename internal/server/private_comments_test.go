package server

import (
	"fmt"
	"strings"
	"testing"
)

// limitedSite adds an issue by Noam, a member, and gives Mei and Lea the role
// Quiet. Mei writes the comments and is the only one in the group Team.
type limitedSite struct {
	*site
	ada, mei, noam, lea *client
	noamID, leaID       string
	role, team          string // IDs
}

const (
	oneIssue     = issuePath + "/DEMO-1"
	itsComments  = oneIssue + "/comment"
	quiet        = `{"type":"role","value":"Quiet"}`
	readerChoice = "/rest/gidora/1/issue/DEMO-1/comment-visibility"
)

func newLimitedSite(t *testing.T) limitedSite {
	t.Helper()
	s, ada, mei, noam, noamID := newIssueSite(t)
	l := limitedSite{site: s, ada: ada, mei: mei, noam: noam, noamID: noamID}
	l.leaID = s.addUser("lea@example.com", "Lea Moreau", false)
	l.lea = s.signIn("lea@example.com")
	l.role = fmt.Sprint(ada.want(200, "POST", restPath+"/role", `{"name":"Quiet"}`).at("id"))
	allow(ada, l.role, "BROWSE_PROJECTS", "ADD_COMMENTS", "EDIT_OWN_COMMENTS", "DELETE_OWN_COMMENTS", "DELETE_ALL_COMMENTS", "TRANSITION_ISSUES", "EDIT_ISSUES")
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Quiet", "")
	ada.want(204, "PUT", demoMembers+"/"+l.leaID+"?role=Quiet", "")
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Member", "")
	l.team = ada.want(201, "POST", groupPath, `{"name":"Team"}`).at("groupId").(string)
	ada.want(201, "POST", groupUsers+l.team, person(s.mei))
	noam.want(201, "POST", issuePath, newIssueBody("One"))
	return l
}

func limitedBody(document, visibility string) string {
	return `{"body":` + document + `,"visibility":` + visibility + `}`
}

func (l limitedSite) add(c *client, visibility string, mentions ...string) string {
	l.t.Helper()
	return c.want(201, "POST", itsComments, limitedBody(mentioning(mentions...), visibility)).at("id").(string)
}

// sees checks the list, its total and the single comment.
func (l limitedSite) sees(what string, c *client, id string, want bool) {
	l.t.Helper()
	list := c.want(200, "GET", itsComments+"?maxResults=100", "")
	found := false
	all := list.at("comments").([]any)
	for i := range all {
		found = found || list.at("comments", i, "id") == id
	}
	equal(l.t, what+": listed", found, want)
	equal(l.t, what+": total", list.at("total"), float64(len(all)))
	status := 404
	if want {
		status = 200
	}
	c.want(status, "GET", itsComments+"/"+id, "")
}

// news lists the kinds of someone's messages, and checks that the count agrees.
func (l limitedSite) news(c *client) string {
	l.t.Helper()
	list := c.want(200, "GET", inbox, "")
	unread(c, len(list.at("values").([]any)))
	return list.texts(list.at("values"), "kind")
}

func (l limitedSite) updated() any {
	l.t.Helper()
	return l.ada.want(200, "GET", oneIssue, "").at("fields", "updated")
}

func TestLimitedCommentReaders(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	outsider := l.addUser("outsider@example.com", "Outsider", false)
	out := l.signIn("outsider@example.com")
	// Project administrators have no exception.
	lead := l.addUser("lead@example.com", "Project Lead", false)
	l.ada.want(204, "PUT", demoMembers+"/"+lead+"?role=Administrator", "")
	admin := l.signIn("lead@example.com")

	before := l.updated()
	id := l.add(l.mei, quiet, l.noamID, l.leaID, outsider)
	shown := l.mei.want(200, "GET", itsComments+"/"+id, "")
	equal(t, "type", shown.at("visibility", "type"), "role")
	equal(t, "value", shown.at("visibility", "value"), "Quiet")
	equal(t, "identifier", shown.at("visibility", "identifier"), "Quiet")
	l.sees("author", l.mei, id, true)
	l.sees("holder", l.lea, id, true)
	l.sees("server administrator", l.ada, id, true)
	l.sees("member", l.noam, id, false)
	l.sees("project administrator", admin, id, false)
	out.want(404, "GET", itsComments, "")
	out.want(404, "GET", itsComments+"/"+id, "")
	equal(t, "updated", l.updated(), before)

	// Hidden and missing look the same for every request.
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		body := ""
		if method == "PUT" {
			body = limitedBody(mentioning(), "null")
		}
		for name, c := range map[string]*client{"member": l.noam, "project administrator": admin} {
			hidden := c.want(404, method, itsComments+"/"+id, body)
			missing := c.want(404, method, itsComments+"/999999", body)
			equal(t, method+" by "+name, fmt.Sprint(hidden.body), fmt.Sprint(missing.body))
		}
	}
	l.sees("still there", l.mei, id, true)

	// Only those who see the comment hear of it or start to watch.
	equal(t, "holder", l.news(l.lea), "mention")
	equal(t, "member", l.news(l.noam), "")
	watchers := l.ada.want(200, "GET", oneIssue+"/watchers", "")
	names := watchers.texts(watchers.at("watchers"), "displayName")
	equal(t, "watchers", names, "Lea Moreau, Mei Tanaka, Noam Levy")

	// Pages have no holes.
	addComment(l.noam, "DEMO-1", "Open")
	page := l.noam.want(200, "GET", itsComments+"?maxResults=1", "")
	equal(t, "first page", len(page.at("comments").([]any)), 1)
	equal(t, "total", page.at("total"), 1.0)
	page = l.noam.want(200, "GET", itsComments+"?maxResults=1&orderBy=-created", "")
	equal(t, "last page", page.at("total"), 1.0)

	// A search and the issue itself don't have it.
	for _, c := range []*client{l.noam, admin} {
		for _, path := range []string{oneIssue + "?fields=*all", oneIssue + "/changelog", restPath + "/search/jql?jql=project%3DDEMO&fields=*all"} {
			if got := c.want(200, "GET", path, ""); strings.Contains(fmt.Sprint(got.body), "Quiet") {
				t.Errorf("%s shows the limit", path)
			}
		}
	}

	// Leaving the role ends access at once, but not for the author.
	l.ada.want(204, "PUT", demoMembers+"/"+l.leaID+"?role=Member", "")
	l.sees("left", l.lea, id, false)
	equal(t, "messages after leaving", l.news(l.lea), "comment")
	l.ada.want(204, "PUT", demoMembers+"/"+l.site.mei+"?role=Member", "")
	l.sees("author who left", l.mei, id, true)
	again := l.mei.want(200, "PUT", itsComments+"/"+id, limitedBody(mentioning(), quiet))
	equal(t, "kept", again.at("visibility", "value"), "Quiet")
	l.mei.want(400, "POST", itsComments, limitedBody(mentioning(), quiet))
}

func TestLimitedCommentChoices(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	choices := l.mei.want(200, "GET", readerChoice, "")
	equal(t, "choices", choices.texts(choices.body, "value"), "Quiet, gidora-users, Team")
	choices = l.ada.want(200, "GET", readerChoice, "")
	equal(t, "of an administrator", choices.texts(choices.body, "value"), "Administrator, gidora-administrators, gidora-users")
	l.addUser("outsider@example.com", "Outsider", false)
	l.signIn("outsider@example.com").want(404, "GET", readerChoice, "")
	l.anonymous().want(401, "GET", readerChoice, "")

	id := l.add(l.mei, `{"type":"group","identifier":"`+l.team+`"}`)
	for _, bad := range []string{
		`{"type":"role","value":"Administrator"}`, `{"type":"role","value":"Missing"}`,
		`{"type":"group","value":"gidora-administrators"}`, `{"type":"group","identifier":"missing"}`,
		`{"type":"user","value":"Quiet"}`, `{"type":"role"}`, `{"value":"Quiet"}`, `{}`, `[]`, `"Quiet"`,
		`{"type":"role","value":5}`, `{"type":"role","value":"Quiet","identifier":"Member"}`,
		`{"type":"role","value":"Quiet","extra":true}`, `{"type":"role","value":"\u0000"}`,
	} {
		body := limitedBody(mentioning(), bad)
		for _, r := range [][2]string{{"POST", itsComments}, {"PUT", itsComments + "/" + id}} {
			if l.mei.want(400, r[0], r[1], body).at("errors", "visibility") == nil {
				t.Errorf("%s %s: no error for the field", r[0], bad)
			}
		}
		move := l.mei.want(400, "POST", oneIssue+"/transitions", moveWith("2", `,"update":{"comment":[{"add":`+body+`}]}`))
		if move.at("errors", "comment") == nil {
			t.Errorf("move %s: no error for the comment", bad)
		}
	}
	equal(t, "none added", l.ada.want(200, "GET", itsComments, "").at("total"), 1.0)
	equal(t, "not moved", l.ada.want(200, "GET", oneIssue, "").at("fields", "status", "id"), "1")
	// Administrators have no exception when they choose either.
	l.ada.want(400, "POST", itsComments, limitedBody(mentioning(), quiet))
}

func TestChangeCommentReaders(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	put := func(id, body string) reply {
		t.Helper()
		return l.mei.want(200, "PUT", itsComments+"/"+id, body)
	}
	everyone := []string{l.noamID, l.leaID}
	before := l.updated()
	id := l.add(l.mei, quiet, everyone...)
	kept := put(id, `{"body":`+mentioning(everyone...)+`}`)
	equal(t, "kept", kept.at("visibility", "value"), "Quiet")
	equal(t, "a hidden edit", l.updated(), before)

	// Those who can read it now don't hear of what is old.
	put(id, limitedBody(mentioning(everyone...), "null"))
	l.sees("open", l.noam, id, true)
	equal(t, "no old news", l.news(l.noam), "")
	if l.updated() == before {
		t.Error("opening a comment is a change that everyone sees")
	}

	// Messages go away with the access, and stay away.
	open := l.mei.want(201, "POST", itsComments, `{"body":`+mentioning(everyone...)+`}`).at("id").(string)
	equal(t, "news", l.news(l.noam), "mention")
	team := `{"type":"group","value":"team"}`
	equal(t, "group", put(open, limitedBody(mentioning(everyone...), team)).at("visibility", "identifier"), l.team)
	l.sees("narrowed", l.noam, open, false)
	equal(t, "gone", l.news(l.noam), "")
	l.ada.want(201, "POST", groupUsers+l.team, person(l.noamID))
	l.sees("joined", l.noam, open, true)
	put(open, limitedBody(mentioning(everyone...), "null"))
	equal(t, "still gone", l.news(l.noam), "")

	// Deleting shows only if the comment did.
	hidden := l.add(l.mei, quiet)
	at := l.updated()
	l.lea.want(204, "DELETE", itsComments+"/"+hidden, "")
	equal(t, "deleted unseen", l.updated(), at)
	l.lea.want(204, "DELETE", itsComments+"/"+open, "")
	if l.updated() == at {
		t.Error("deleting an open comment is a change")
	}
}

func TestLimitedCommentOnMove(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	l.lea.want(204, "POST", oneIssue+"/watchers", `"`+l.leaID+`"`)
	comment := `,"update":{"comment":[{"add":` + limitedBody(mentioning(l.noamID), quiet) + `}]}`
	l.mei.want(204, "POST", oneIssue+"/transitions", moveWith("2", comment))
	list := l.mei.want(200, "GET", itsComments, "")
	equal(t, "limit", list.at("comments", 0, "visibility", "value"), "Quiet")
	id := list.at("comments", 0, "id").(string)
	l.sees("holder", l.lea, id, true)
	l.sees("member", l.noam, id, false)
	// Noam reported the issue, so they hear of the move, but not of the mention.
	equal(t, "news", l.news(l.noam), "status")
	if _, there := l.noam.want(200, "GET", inbox, "").at("values", 0).(map[string]any)["commentId"]; there {
		t.Error("the message names the comment")
	}
}

func TestDeleteCommentReaders(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	inRole, inTeam := l.add(l.mei, quiet), l.add(l.mei, `{"type":"group","value":"Team"}`)
	l.ada.want(201, "POST", groupUsers+l.team, person(l.leaID))
	l.sees("role", l.lea, inRole, true)
	l.sees("group", l.lea, inTeam, true)

	// Replacements take over access to projects, but not the comments.
	l.ada.want(204, "DELETE", restPath+"/role/"+l.role+"?swap=2", "")
	l.ada.want(200, "DELETE", groupPath+"?groupId="+l.team+"&swapGroup=gidora-users", "")
	for _, id := range []string{inRole, inTeam} {
		l.sees("author", l.mei, id, true)
		l.sees("server administrator", l.ada, id, true)
		l.sees("former reader", l.lea, id, false)
		l.sees("member", l.noam, id, false)
	}
	closed := l.mei.want(200, "GET", itsComments+"/"+inRole, "")
	equal(t, "type", closed.at("visibility", "type"), "role")
	equal(t, "value", closed.at("visibility", "value"), "")
	equal(t, "identifier", closed.at("visibility", "identifier"), nil)
	l.mei.want(200, "PUT", itsComments+"/"+inRole, `{"body":`+mentioning()+`}`)
	l.sees("after an edit", l.lea, inRole, false)

	// A new role or group with the old name has nothing to do with them.
	l.ada.want(200, "POST", restPath+"/role", `{"name":"Quiet"}`)
	again := l.ada.want(201, "POST", groupPath, `{"name":"Team"}`).at("groupId").(string)
	l.ada.want(201, "POST", groupUsers+again, person(l.leaID))
	l.sees("same name", l.lea, inTeam, false)
}

func TestLimitedCommentEmails(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	smtp, emails := withMail(l.site)
	for name, change := range map[string]func(id string){
		"narrower": func(id string) {
			l.mei.want(200, "PUT", itsComments+"/"+id, limitedBody(mentioning(l.leaID), `{"type":"group","value":"Team"}`))
		},
		"leaving": func(string) { l.ada.want(204, "PUT", demoMembers+"/"+l.leaID+"?role=Member", "") },
	} {
		id := l.add(l.mei, quiet, l.leaID, l.noamID)
		change(id)
		equal(t, name, deliver(l.site, emails, smtp), 0)
		l.ada.want(204, "PUT", demoMembers+"/"+l.leaID+"?role=Quiet", "")
	}
	l.add(l.mei, quiet, l.leaID, l.noamID)
	equal(t, "one", deliver(l.site, emails, smtp), 1)
	all := smtp.Messages()
	equal(t, "to", all[len(all)-1].To, "lea@example.com")
}

func TestLimitedCommentVersion2(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	const path = "/rest/api/2/issue/DEMO-1/comment"
	id := l.mei.want(201, "POST", path, `{"body":"Hello","visibility":`+quiet+`}`).at("id").(string)
	l.sees("holder", l.lea, id, true)
	l.sees("member", l.noam, id, false)
	l.mei.want(400, "POST", path, `{"body":"Hello","visibility":{"type":"role","value":"Administrator"}}`)
}

// Someone who leaves while they write either still counts or is refused.
func TestLeaveDuringLimitedComment(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	ctx := t.Context()
	tx, err := l.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, "SELECT FROM groups WHERE id::text = $1 FOR UPDATE", l.team); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "DELETE FROM group_members WHERE group_id::text = $1", l.team); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		status, err := l.mei.send("POST", itsComments, limitedBody(mentioning(), `{"type":"group","value":"Team"}`))
		if err != nil {
			t.Error(err)
		}
		done <- status
	}()
	for waiting := false; !waiting; {
		select {
		case code := <-done:
			t.Fatalf("the comment did not wait, got %d", code)
		default:
		}
		if err := l.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock')`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	equal(t, "refused", <-done, 400)
	equal(t, "none", l.ada.want(200, "GET", itsComments, "").at("total"), 0.0)
}
