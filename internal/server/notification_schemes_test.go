package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/notifications"
)

const (
	noticePath    = "/rest/api/3/notificationscheme"
	usualNotices  = noticePath + "/1"
	demoNotices   = "/rest/api/3/project/DEMO/notificationscheme"
	noticeChoices = "/rest/gidora/1/notification-settings"
)

// tells is an event of a scheme with one recipient. value is empty for those
// that need none.
func tells(event int, kind, value string) string {
	if value != "" {
		value = fmt.Sprintf(`,"parameter":%q`, value)
	}
	return fmt.Sprintf(`{"event":{"id":"%d"},"notifications":[{"notificationType":%q%s}]}`, event, kind, value)
}

func noticeBody(name string, lines ...string) string {
	return fmt.Sprintf(`{"name":%q,"notificationSchemeEvents":[%s]}`, name, strings.Join(lines, ","))
}

// notices gives DEMO a new scheme with these events and returns its address.
func notices(ada *client, lines ...string) string {
	ada.site.t.Helper()
	id := ada.want(201, "POST", noticePath, noticeBody("Ours", lines...)).at("id").(string)
	ada.want(200, "PUT", projectPath+"/DEMO", `{"notificationScheme":`+id+`}`)
	return noticePath + "/" + id
}

// heard lists what someone's notifications are about, newest first.
func (c *client) heard() string {
	c.site.t.Helper()
	got := c.want(200, "GET", inbox, "")
	var out []string
	for _, v := range got.at("values").([]any) {
		n := v.(map[string]any)
		text := fmt.Sprint(n["kind"])
		if n["event"] != nil {
			text = fmt.Sprint(n["event"])
		}
		out = append(out, text)
	}
	return strings.Join(out, ", ")
}

func TestNotificationSchemes(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	s.anonymous().want(401, "GET", noticePath, "")
	mei.want(403, "GET", restPath+"/events", "")
	equal(t, "events", len(ada.want(200, "GET", restPath+"/events", "").body.([]any)), len(notifications.SchemeEvents))

	// Who manages no project sees no scheme, and one that exists is like a missing one.
	equal(t, "nothing for a member", mei.want(200, "GET", noticePath, "").at("total"), 0.0)
	equal(t, "hidden is like missing", fmt.Sprint(mei.want(404, "GET", usualNotices, "").body), fmt.Sprint(mei.want(404, "GET", noticePath+"/999", "").body))
	mei.want(403, "GET", demoNotices, "")
	noam.want(404, "GET", demoNotices, "")
	usual := ada.want(200, "GET", demoNotices+"?expand=all", "")
	equal(t, "usual", usual.at("default"), true)
	equal(t, "usual events", len(usual.at("notificationSchemeEvents").([]any)), 5)

	for _, c := range []*client{mei, noam} {
		c.want(403, "POST", noticePath, noticeBody("Mine"))
		c.want(403, "PUT", usualNotices, `{"name":"Mine"}`)
		c.want(403, "PUT", usualNotices+"/notification", `{"notificationSchemeEvents":[`+tells(1, "Reporter", "")+`]}`)
		c.want(403, "DELETE", usualNotices, "")
		c.want(403, "DELETE", usualNotices+"/notification/1", "")
	}
	for _, bad := range []string{
		`{}`, noticeBody(" "), noticeBody(strings.Repeat("a", 81)), noticeBody("DEFAULT"),
		noticeBody("Bad", tells(5, "Reporter", "")), noticeBody("Bad", tells(1, "CurrentUser", "")),
		noticeBody("Bad", tells(1, "EmailAddress", "someone@example.com")), noticeBody("Bad", tells(1, "Reporter", "x")),
		noticeBody("Bad", tells(1, "User", "")), noticeBody("Bad", tells(1, "User", "nobody")), noticeBody("Bad", tells(1, "ProjectRole", "999")),
		noticeBody("Bad", tells(1, "Group", "nobody")), noticeBody("Bad", tells(1, "UserCustomField", "customfield_1")),
		noticeBody("Bad", tells(1, "Reporter", ""), tells(1, "Reporter", "")),
	} {
		ada.want(400, "POST", noticePath, bad)
	}

	one := notices(ada, tells(1, "ProjectLead", ""), tells(2, "User", s.mei))
	id := one[strings.LastIndex(one, "/")+1:]
	ada.want(204, "PUT", one+"/notification", `{"notificationSchemeEvents":[`+tells(2, "Reporter", "")+`]}`)
	ada.want(400, "PUT", one+"/notification", `{"notificationSchemeEvents":[`+tells(2, "Reporter", "")+`]}`)
	ada.want(400, "PUT", one+"/notification", `{"notificationSchemeEvents":[]}`)
	got := ada.want(200, "GET", one+"?expand=all", "")
	equal(t, "version", got.at("version"), 2.0)
	equal(t, "person", got.at("notificationSchemeEvents", 1, "notifications", 0, "user", "displayName"), "Mei Tanaka")
	line := one + "/notification/" + fmt.Sprint(int64(got.at("notificationSchemeEvents", 1, "notifications", 1, "id").(float64)))
	ada.want(204, "DELETE", line, "")
	ada.want(404, "DELETE", line, "")
	ada.want(409, "PUT", one, `{"version":2,"name":"Late"}`)
	ada.want(204, "PUT", one, `{"version":3,"description":"For us","notificationSchemeEvents":[`+tells(6, "AllWatchers", "")+`]}`)
	got = ada.want(200, "GET", one+"?expand=notificationSchemeEvents", "")
	equal(t, "name stays", got.at("name"), "Ours")
	equal(t, "replaced", len(got.at("notificationSchemeEvents").([]any)), 1)

	// People who manage a project see its scheme, but can't change or choose one.
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Administrator", "")
	equal(t, "theirs", mei.want(200, "GET", demoNotices, "").at("name"), "Ours")
	equal(t, "only theirs", mei.want(200, "GET", noticePath, "").at("total"), 1.0)
	mei.want(404, "GET", usualNotices, "")
	equal(t, "projects", mei.want(200, "GET", noticePath+"/project", "").at("values", 0, "notificationSchemeId"), id)
	mei.want(403, "PUT", one, `{"name":"Mine"}`)
	mei.want(403, "PUT", projectPath+"/DEMO", `{"notificationScheme":1}`)
	ada.want(400, "PUT", projectPath+"/DEMO", `{"notificationScheme":999}`)

	// A scheme in use stays, also for a project in the trash.
	ada.want(400, "DELETE", usualNotices, "")
	ada.want(400, "DELETE", one, "")
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	ada.want(400, "DELETE", one, "")
	ada.want(200, "POST", restorePath(s.trashed("DEMO")), `{}`)
	ada.want(200, "PUT", projectPath+"/DEMO", `{"notificationScheme":1}`)
	ada.want(204, "DELETE", one, "")
	ada.want(404, "GET", one, "")
}

func TestSchemeEvents(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	var lines []string
	for _, e := range notifications.SchemeEvents {
		lines = append(lines, tells(int(e.ID), "User", s.mei), tells(int(e.ID), "User", noamID), tells(int(e.ID), "User", s.ada))
	}
	notices(ada, append(lines, tells(1, "ProjectRole", "2"))...)
	hears := func(what, want string) {
		t.Helper()
		equal(t, what, strings.Split(mei.heard(), ", ")[0], want)
	}

	ada.want(201, "POST", issuePath, newIssueBody("One"))
	hears("created", "created")
	ada.want(204, "PUT", watchedIssue, `{"fields":{"summary":"Two"}}`)
	hears("edited", "updated")
	ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":"`+s.ada+`"}`)
	hears("someone else's", "assigned")
	ada.want(204, "PUT", watchedIssue, `{"fields":{"summary":"Three","assignee":{"accountId":"`+s.mei+`"}}}`)
	hears("own", "assignment")
	comment := addComment(ada, "DEMO-1", "Hello")
	hears("comment", "comment")
	for range 2 {
		ada.want(200, "PUT", watchedIssue+"/comment/"+comment, commentBody("Again"))
		hears("comment edited", "commentEdited")
	}
	ada.want(201, "POST", watchedIssue+"/worklog", `{"timeSpent":"1h"}`)
	hears("work", "workLogged")
	// The usual workflow starts with one step to In progress.
	ada.want(204, "POST", watchedIssue+"/transitions", moveTo(fmt.Sprint(ada.want(200, "GET", watchedIssue+"/transitions", "").at("transitions", 0, "id"))))
	hears("status", "status")
	unread(mei, 9)
	unread(ada, 0)  // the one who did it all
	unread(noam, 0) // named, but can't see the project

	// A kind that is turned off leaves the next one.
	mei.want(204, "PUT", noticeChoices, `{"assignment":"none"}`)
	ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":null}`)
	ada.want(204, "PUT", watchedIssue, `{"fields":{"summary":"Four","assignee":{"accountId":"`+s.mei+`"}}}`)
	hears("without assignments", "updated")
	unread(mei, 11)
	mei.want(204, "PUT", noticeChoices, `{"update":"none"}`)
	ada.want(204, "PUT", watchedIssue, `{"fields":{"summary":"Five"}}`)
	unread(mei, 11)

	// Mentions don't depend on the scheme.
	ada.want(200, "PUT", projectPath+"/DEMO", `{"notificationScheme":1}`)
	mei.want(204, "PUT", noticeChoices, `{"update":"all"}`)
	ada.want(204, "PUT", watchedIssue, describing(mentioning(s.mei)))
	hears("mentioned", "mention")
}

func TestSchemeRecipients(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	field := addField(ada, "userpicker")
	team := newGroup(ada, "Team", noamID)
	ada.want(200, "POST", demoRoles+"/3", viewing(team))
	for _, c := range []*client{mei, noam} {
		c.want(204, "PUT", autoPath, "false")
	}
	one := notices(ada, tells(2, "Reporter", ""))
	version := 1
	only := func(kind, value string) {
		t.Helper()
		ada.want(204, "PUT", one, fmt.Sprintf(`{"version":%d,"notificationSchemeEvents":[%s]}`, version, tells(2, kind, value)))
		version++
	}
	mei.want(201, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"One"}}`)
	meis, noams, n := 0, 0, 0
	edit := func(what string, tellsMei, tellsNoam int) {
		t.Helper()
		n++
		ada.want(204, "PUT", watchedIssue, fmt.Sprintf(`{"fields":{"summary":"Edit %d"}}`, n))
		meis, noams = meis+tellsMei, noams+tellsNoam
		t.Log(what)
		unread(mei, meis)
		unread(noam, noams)
	}
	edit("reporter", 1, 0)
	only("ProjectRole", "2")
	edit("role", 1, 0)
	only("ProjectRole", "3")
	edit("role of a group", 0, 1)
	only("Group", "Team")
	edit("group", 0, 1)
	// Only someone who can edit issues can be in the field. The group hears of it.
	ada.want(200, "POST", demoRoles+"/2", `{"user":["`+noamID+`"]}`)
	ada.want(204, "PUT", watchedIssue, `{"fields":{"`+field+`":{"accountId":"`+noamID+`"}}}`)
	noams++
	only("UserCustomField", field)
	edit("people field", 0, 1)
	only("CurrentAssignee", "")
	edit("nobody assigned", 0, 0)
	only("AllWatchers", "")
	noam.want(204, "POST", watchersPath, `"`+noamID+`"`)
	edit("watchers", 0, 1)
	only("ProjectLead", "")
	edit("the lead did it", 0, 0)

	// Deleting a group removes its lines.
	only("Group", "Team")
	ada.want(200, "DELETE", groupPath+"?groupId="+team, "")
	equal(t, "no lines", s.count("SELECT count(*) FROM notification_lines WHERE scheme_id <> 1"), 0)
}

// Roles and groups together tell up to notifications.MostThrough people, or nobody.
func TestSchemeLimit(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, noamID := newIssueSite(t)
	crowd := newGroup(ada, "Crowd")
	s.crowd(crowd, notifications.MostThrough-2)
	ada.want(200, "POST", demoRoles+"/3", viewing(crowd))
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	// Ada and Mei have roles of their own, so this makes exactly the limit.
	notices(ada, tells(2, "ProjectRole", "1"), tells(2, "ProjectRole", "2"), tells(2, "Group", "Crowd"), tells(2, "User", s.mei))
	told := func() int { return s.count("SELECT count(*) FROM notifications") }
	ada.want(204, "PUT", watchedIssue, `{"fields":{"summary":"Two"}}`)
	equal(t, "at the limit, without the actor", told(), notifications.MostThrough-1)
	ada.want(201, "POST", groupUsers+crowd, person(noamID))
	ada.want(204, "PUT", watchedIssue, `{"fields":{"summary":"Three"}}`)
	equal(t, "one more", told(), notifications.MostThrough)
	unread(mei, 2)
}

// What someone can't see, or no longer sees, never reaches them.
func TestSchemePrivacyOfNews(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	smtp, emails := withMail(l.site)
	allow(l.ada, l.role, "BROWSE_PROJECTS", "ADD_COMMENTS", "EDIT_OWN_COMMENTS", "WORK_ON_ISSUES", "EDIT_OWN_WORKLOGS", "DELETE_OWN_WORKLOGS")
	var lines []string
	for _, event := range []int{2, 6, 10, 14} {
		lines = append(lines, tells(event, "User", l.noamID), tells(event, "User", l.leaID))
	}
	notices(l.ada, lines...)

	secret := l.add(l.mei, quiet)
	l.mei.want(200, "PUT", itsComments+"/"+secret, limitedBody(mentioning(), quiet))
	work := l.mei.want(201, "POST", logsPath, `{"timeSpent":"1h","visibility":`+quiet+`}`).at("id").(string)
	equal(t, "outside the role", l.noam.heard(), "")
	equal(t, "in the role", l.lea.heard(), "workLogged, commentEdited, comment")
	l.mei.want(204, "DELETE", logsPath+"/"+work, "")
	equal(t, "deleted work", l.lea.heard(), "commentEdited, comment")
	deliver(l.site, emails, smtp)

	// Limited later: what others heard goes away, also mail that waits.
	open := addComment(l.mei, "DEMO-1", "Open")
	l.mei.want(200, "PUT", itsComments+"/"+open, commentBody("Still open"))
	work = l.mei.want(201, "POST", logsPath, `{"timeSpent":"1h"}`).at("id").(string)
	equal(t, "open", l.noam.heard(), "workLogged, commentEdited, comment")
	l.mei.want(200, "PUT", itsComments+"/"+open, limitedBody(mentioning(), quiet))
	l.mei.want(200, "PUT", logsPath+"/"+work, `{"visibility":`+quiet+`}`)
	equal(t, "limited", l.noam.heard(), "")
	unread(l.noam, 0)
	deliver(l.site, emails, smtp)
	for _, m := range smtp.Messages() {
		if strings.Contains(fmt.Sprint(m), "noam@example.com") {
			t.Error("Noam got mail about something private")
		}
	}

	_, level := secureDemo(l.ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+l.site.ada+`"}]}`)
	l.ada.want(204, "PUT", oneIssue, `{"fields":{"security":{"id":"`+level+`"}}}`)
	l.ada.want(204, "PUT", oneIssue, `{"fields":{"summary":"Hidden"}}`)
	equal(t, "hidden issue", l.lea.heard(), "")
	equal(t, "never written", l.count("SELECT count(*) FROM notifications WHERE event = 'updated' AND recipient <> (SELECT account_id FROM users WHERE email = 'ada@example.com')"), 0)
}

func TestSchemeWithBulkAndRules(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	notices(r.ada, tells(2, "User", r.site.mei), tells(2, "User", r.site.ada))
	one, two := r.issue("One"), r.issue("Two")
	r.ada.want(201, "POST", bulkPath+"issues/fields", `{"selectedIssueIdsOrKeys":["`+one+`","`+two+`"],"selectedActions":["labels"],"editedFieldsInput":{"labelsFields":[{"fieldId":"labels","bulkEditMultiSelectFieldOption":"ADD","labels":[{"name":"review"}]}]}}`)
	bulkStep(t, r.site)
	bulkStep(t, r.site)
	got := r.mei.want(200, "GET", inbox, "")
	equal(t, "one summary", len(got.at("values").([]any)), 1)
	equal(t, "of both", len(got.at("values", 0, "bulkIds").([]any)), 2)
	equal(t, "kind", got.at("values", 0, "kind"), "update")

	// A rule acts as its owner, who therefore isn't told.
	r.rule(r.mei, "created", "", labelled("seen"))
	before := r.count("SELECT count(*) FROM notifications WHERE event = 'updated' AND actor = (SELECT account_id FROM users WHERE email = 'mei@example.com')")
	equal(t, "nothing by Mei", before, 0)
	r.issue("Three")
	r.run()
	equal(t, "by the owner of the rule", strings.Split(r.ada.heard(), ", ")[0], "updated")
	unread(r.mei, 1)
}

func TestTellPeople(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	smtp, emails := withMail(s)
	const path = watchedIssue + "/notify"
	to := func(who, more string) string {
		return `{"textBody":"Please look <b>here</b>","to":{` + who + `}` + more + `}`
	}
	users := func(ids ...string) string {
		var list []string
		for _, id := range ids {
			list = append(list, person(id))
		}
		return `"users":[` + strings.Join(list, ",") + `]`
	}
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	s.anonymous().want(401, "POST", path, to(users(s.mei), ""))
	hidden := noam.want(404, "POST", path, to(users(s.mei), ""))
	missing := noam.want(404, "POST", issuePath+"/DEMO-99/notify", to(users(s.mei), ""))
	equal(t, "hidden is like missing", fmt.Sprint(hidden.body), fmt.Sprint(missing.body))
	for _, bad := range []string{
		`{}`, `{"textBody":"Hi"}`, `{"textBody":" ","to":{"reporter":true}}`, `{"htmlBody":"<p>Hi</p>","to":{"reporter":true}}`,
		to(`"assignee":true`, ""), to(users("nobody"), ""), to(users(s.ada), ""), to(`"groupIds":["nothing"]`, ""),
		to(users(s.mei), `,"subject":"a\nb"`), to(users(s.mei), `,"restrict":{"permissions":[{"key":"BROWSE"}]}`),
		`{"textBody":"` + strings.Repeat("a", 1001) + `","to":{"reporter":true}}`,
	} {
		ada.want(400, "POST", path, bad)
	}
	equal(t, "nothing used", s.count("SELECT count(*) FROM message_usage"), 0)

	// Noam can't see the issue, and the answer doesn't say so.
	ada.want(204, "POST", path, to(users(s.mei, noamID), `,"subject":"Before noon"`))
	unread(noam, 0)
	got := mei.want(200, "GET", inbox, "")
	equal(t, "kind", got.at("values", 0, "kind"), "message")
	equal(t, "text", got.at("values", 0, "message"), "Before noon\nPlease look <b>here</b>")
	equal(t, "mail", deliver(s, emails, smtp), 1)
	if data := strings.ReplaceAll(smtp.Messages()[0].Data, "=\r\n", ""); !strings.Contains(data, "&lt;b&gt;here&lt;/b&gt;") {
		t.Error("the message isn't quoted as text")
	}
	mei.want(204, "PUT", noticeChoices, `{"message":"none"}`)
	ada.want(204, "POST", path, to(users(s.mei), ""))
	unread(mei, 1)

	// Whoever only reads can't write to people.
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Viewer", "")
	noam.want(403, "POST", path, to(users(s.mei), ""))
	team := newGroup(ada, "Team", noamID)
	ada.want(400, "POST", path, to(`"groupIds":["`+team+`"]`, ""))
	ada.want(200, "POST", demoRoles+"/3", viewing(team))
	ada.want(204, "POST", path, to(`"groupIds":["`+team+`"]`, ""))
	unread(noam, 1)

	for range 27 {
		ada.want(204, "POST", path, to(users(s.mei), ""))
	}
	ada.want(429, "POST", path, to(users(s.mei), ""))
	mei.want(204, "POST", path, to(`"reporter":true`, ""))
	s.exec("UPDATE message_usage SET used_at = used_at - interval '2 hours'")
	ada.want(204, "POST", path, to(users(s.mei), ""))
}
