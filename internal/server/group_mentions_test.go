package server

import (
	"fmt"
	"testing"

	"github.com/occupysaas/gidora/internal/notifications"
)

// groupsToMention lists the groups that a text can mention. The place follows.
const groupsToMention = "/rest/gidora/1/group/mention/search?"

// viewing gives groups the role Viewer in DEMO, for a request.
func viewing(groups ...string) string {
	list := ""
	for n, id := range groups {
		if n > 0 {
			list += ","
		}
		list += `"` + id + `"`
	}
	return `{"groupId":[` + list + `]}`
}

// firstIssue adds DEMO-1 with a description that mentions these people and groups.
func firstIssue(c *client, ids ...string) {
	c.site.t.Helper()
	c.want(201, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"First","description":`+mentioning(ids...)+`}}`)
}

// redescribe gives DEMO-1 a description that mentions these people and groups.
func redescribe(c *client, ids ...string) {
	c.site.t.Helper()
	c.want(204, "PUT", watchedIssue, describing(mentioning(ids...)))
}

// crowd adds this many people to a group. They have no password, because
// hashing one takes long.
func (s *site) crowd(group string, people int) {
	s.t.Helper()
	s.exec(`WITH added AS (
			INSERT INTO users (email, display_name, password_hash)
			SELECT gen_random_uuid() || '@example.com', 'Crowd ' || n, '' FROM generate_series(1, $2::int) n
			RETURNING account_id)
		INSERT INTO group_members (group_id, account_id) SELECT $1::uuid, account_id FROM added`, group, people)
}

// mentions counts the notifications of the kind mention, whoever they are for.
func (s *site) mentions() int {
	s.t.Helper()
	return s.count("SELECT count(*) FROM notifications WHERE kind = 'mention'")
}

func TestGroupMentions(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	leaID := s.addUser("lea@example.com", "Lea Moreau", false)
	lea := s.signIn("lea@example.com")
	ada.want(204, "PUT", demoMembers+"/"+leaID+"?role=Viewer", "")
	team := newGroup(ada, "Team", s.mei, noamID)
	ada.want(200, "POST", demoRoles+"/3", viewing(team))

	// The people who are in the group now hear of it, as a mention.
	firstIssue(ada, team)
	equal(t, "a member of the project", mei.kinds(), "mention")
	equal(t, "a member through the group", noam.kinds(), "mention")
	unread(lea, 0)
	unread(ada, 0)

	// Nobody starts to watch: the list would show who is in the group.
	equal(t, "Mei watches", mei.watching(), false)
	equal(t, "Noam watches", noam.watching(), false)
	list := ada.want(200, "GET", watchersPath, "")
	equal(t, "watchers", list.texts(list.at("watchers"), "displayName"), "Ada Bello")

	// Someone who joins later hears nothing of a mention that an edit keeps. An
	// ID that is neither a person nor a group is saved, and that is all.
	ada.want(201, "POST", groupUsers+team, person(leaID))
	redescribe(ada, team, "nobody")
	unread(lea, 0)
	unread(mei, 1)
	unread(noam, 1)

	// A mention that an edit adds counts again, also when the group has another
	// name by now: the saved name is only text. By name and through the group is
	// one notification, and only the name starts a watch.
	redescribe(ada)
	ada.want(204, "PUT", ownGroups+"/"+team, `{"name":"Crew"}`)
	redescribe(ada, team, s.mei)
	equal(t, "by name and through the group", mei.kinds(), "mention, mention")
	equal(t, "named", mei.watching(), true)
	equal(t, "in the group by now", lea.kinds(), "mention")
	equal(t, "not named", lea.watching(), false)
	unread(noam, 2)

	// Each member's own choice for mentions applies, and inactive people are in
	// no group.
	lea.want(204, "PUT", "/rest/gidora/1/notification-settings", `{"mention":"none"}`)
	s.deactivate(noamID)
	redescribe(ada)
	redescribe(ada, team)
	unread(lea, 1)
	unread(mei, 3)
	equal(t, "for all", s.mentions(), 6)
}

// A mention tells at most notifications.MostTold people, and counts only the
// members who can see the text.
func TestGroupMentionLimit(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	crowd := newGroup(ada, "Crowd", s.mei)
	s.crowd(crowd, notifications.MostTold-1)
	ada.want(200, "POST", demoRoles+"/3", viewing(crowd))
	// What the list of groups to mention says about it, for the issue or the project.
	tooLarge := func(place string) any {
		t.Helper()
		return mei.want(200, "GET", groupsToMention+place, "").at(0, "tooLarge")
	}

	// A group with exactly as many members as a mention may tell hears of it.
	firstIssue(ada, crowd)
	equal(t, "at the limit", s.mentions(), notifications.MostTold)
	equal(t, "listed at the limit", tooLarge("issueKey=DEMO-1"), false)
	equal(t, "in the project", tooLarge("projectKey=DEMO"), false)
	unread(mei, 1)

	// With one more it tells nobody. The text is saved all the same.
	ada.want(201, "POST", groupUsers+crowd, person(noamID))
	redescribe(ada)
	redescribe(ada, crowd)
	equal(t, "over the limit", s.mentions(), notifications.MostTold)
	equal(t, "listed over the limit", tooLarge("issueKey=DEMO-1"), true)
	equal(t, "in the project", tooLarge("projectKey=DEMO"), true)
	saved := ada.want(200, "GET", watchedIssue, "").at("fields", "description", "content", 0, "content", 0, "content", 1, "attrs", "id")
	equal(t, "saved", saved, crowd)

	// Members who can't see the issue don't count, and hear nothing.
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+s.mei+`"},{"type":"user","parameter":"`+noamID+`"}]}`)
	ada.want(204, "PUT", watchedIssue, `{"fields":{"security":{"id":"`+level+`"}}}`)
	equal(t, "listed for the issue that few can see", tooLarge("issueKey=DEMO-1"), false)
	equal(t, "and for its project", tooLarge("projectKey=DEMO"), true)
	redescribe(ada)
	redescribe(ada, crowd)
	equal(t, "two can see the issue", s.mentions(), notifications.MostTold+2)
	equal(t, "one of them", noam.kinds(), "mention")
	unread(mei, 2)

	// In a comment, only the members who can read it count.
	ada.want(204, "PUT", watchedIssue, `{"fields":{"security":null}}`)
	newGroup(ada, "Pair", s.mei, noamID)
	pair := `{"type":"group","value":"Pair"}`
	mei.want(201, "POST", watchedIssue+"/comment", limitedBody(mentioning(crowd), pair))
	equal(t, "one other reader", s.mentions(), notifications.MostTold+3)
	equal(t, "the reader", noam.kinds(), "mention, mention")
	mei.want(201, "POST", watchedIssue+"/comment", `{"body":`+mentioning(crowd)+`}`)
	equal(t, "too many readers", s.mentions(), notifications.MostTold+3)
}

// Only the members who can read a limited comment hear of a mention in it.
func TestGroupMentionInLimitedComment(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	all := newGroup(l.ada, "All", l.site.mei, l.leaID, l.noamID)
	l.ada.want(200, "POST", demoRoles+"/3", viewing(all))

	// Lea has the role Quiet and Noam doesn't.
	id := l.add(l.mei, quiet, all)
	equal(t, "reader", l.news(l.lea), "mention")
	equal(t, "comment", l.lea.want(200, "GET", inbox, "").at("values", 0, "commentId"), id)
	equal(t, "member who can't read it", l.news(l.noam), "")
	equal(t, "Lea watches", l.lea.want(200, "GET", oneIssue+"/watchers", "").at("isWatching"), false)

	// Only Mei, who writes it, is in the group Team.
	l.add(l.mei, `{"type":"group","value":"Team"}`, all)
	equal(t, "not in the group", l.news(l.lea), "mention")
	equal(t, "nor is Noam", l.news(l.noam), "")

	// Everyone in the group can read an open comment.
	l.add(l.mei, "null", all)
	equal(t, "open: Lea", l.news(l.lea), "mention, mention")
	equal(t, "open: Noam", l.news(l.noam), "mention")
}

func TestGroupsThatTellNobody(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	const everyone = "b8b30fb4-69f9-4f8a-9425-ff97a5c96037"
	ada.want(200, "POST", demoRoles+"/3", `{"group":["gidora-users"]}`)
	elsewhere, gone := newGroup(ada, "Elsewhere", s.mei), newGroup(ada, "Gone", s.mei)
	ada.want(200, "POST", demoRoles+"/3", viewing(gone))
	firstIssue(ada, gone)
	unread(mei, 1)
	ada.want(200, "DELETE", groupPath+"?groupId="+gone, "")

	// The group that everyone is in, one without a role in the project and one
	// that was deleted tell nobody. Nothing is refused.
	redescribe(ada, everyone, elsewhere)
	ada.want(201, "POST", watchedIssue+"/comment", `{"body":`+mentioning(everyone, elsewhere, gone)+`}`)
	unread(mei, 1)
	equal(t, "for all", s.mentions(), 1)

	// Someone in two mentioned groups hears of the change once.
	one, two := newGroup(ada, "One", s.mei), newGroup(ada, "Two", s.mei)
	ada.want(200, "POST", demoRoles+"/3", viewing(one, two))
	redescribe(ada, one, two)
	equal(t, "through two groups", mei.kinds(), "mention, mention")
	equal(t, "watches", mei.watching(), false)
}

func TestGroupMentionsInOtherTexts(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	team := newGroup(ada, "Team", s.mei)
	ada.want(200, "POST", demoRoles+"/3", viewing(team))
	notes := addField(ada, "textarea")
	ada.want(201, "POST", issuePath, newIssueBody("One"))

	// A long text field counts like the description.
	ada.want(204, "PUT", watchedIssue, `{"fields":{`+mentionIn(notes, team)+`}}`)
	equal(t, "in a field", mei.kinds(), "mention")

	// The comment of a move tells the group once, and the message names the comment.
	ada.want(204, "POST", watchedIssue+"/transitions", moveWith("2", addingComment(mentioning(team))))
	equal(t, "in the comment of a move", mei.kinds(), "mention, mention")
	comment := ada.want(200, "GET", watchedIssue+"/comment", "").at("comments", 0, "id")
	equal(t, "the comment", mei.want(200, "GET", inbox, "").at("values", 0, "commentId"), comment)

	// An edit of a comment tells the group of a mention that it adds, once.
	path := watchedIssue + "/comment/" + addComment(ada, "DEMO-1", "Plain")
	for range 2 {
		ada.want(200, "PUT", path, `{"body":`+mentioning(team)+`}`)
	}
	equal(t, "added to a comment", mei.kinds(), "mention, mention, mention")
	equal(t, "watches", mei.watching(), false)
}

func TestGroupsToMention(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("First"))
	ada.want(201, "POST", restPath+"/project", `{"key":"SHOP","name":"Shop"}`)
	team, support := newGroup(ada, "Team", noamID), newGroup(ada, "Support")
	newGroup(ada, "Elsewhere", s.mei)
	names := func(c *client, place string) string {
		t.Helper()
		got := c.want(200, "GET", groupsToMention+place, "")
		return got.texts(got.body, "name")
	}

	// Only people who can see the place get an answer.
	s.anonymous().want(401, "GET", groupsToMention+"projectKey=DEMO", "")
	mei.want(400, "GET", groupsToMention+"query=team", "")
	for _, place := range []string{"projectKey=DEMO", "issueKey=DEMO-1"} {
		noam.want(404, "GET", groupsToMention+place, "")
	}
	mei.want(404, "GET", groupsToMention+"projectKey=SHOP", "")
	equal(t, "no group has a role", names(mei, "projectKey=DEMO"), "")

	// The groups with a role in the project, by a part of their name. Noam sees
	// the project through one of them, which is enough to ask.
	ada.want(200, "POST", demoRoles+"/3", viewing(team, support))
	equal(t, "by project", names(mei, "projectKey=DEMO"), "Support, Team")
	equal(t, "by issue and name", names(noam, "issueKey=DEMO-1&query=EA"), "Team")
	equal(t, "at most", names(mei, "projectKey=DEMO&maxResults=1"), "Support")
	mei.want(400, "GET", groupsToMention+"projectKey=DEMO&maxResults=many", "")
	equal(t, "of that project only", names(ada, "projectKey=SHOP"), "")

	// It says nothing about who is in a group, or how many.
	got := mei.want(200, "GET", groupsToMention+"issueKey=DEMO-1&query=team", "")
	equal(t, "ID", got.at(0, "groupId"), team)
	equal(t, "too large", got.at(0, "tooLarge"), false)
	equal(t, "nothing more", len(got.at(0).(map[string]any)), 3)

	// The group that everyone is in can't be mentioned, with a role or without.
	ada.want(200, "POST", demoRoles+"/3", `{"group":["gidora-users"]}`)
	equal(t, "without everyone", names(mei, "projectKey=DEMO"), "Support, Team")

	// A hidden issue is like one that doesn't exist.
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+noamID+`"}]}`)
	ada.want(204, "PUT", watchedIssue, `{"fields":{"security":{"id":"`+level+`"}}}`)
	hidden := mei.want(404, "GET", groupsToMention+"issueKey=DEMO-1", "")
	missing := mei.want(404, "GET", groupsToMention+"issueKey=DEMO-99", "")
	equal(t, "hidden and missing", fmt.Sprint(hidden.body), fmt.Sprint(missing.body))
	equal(t, "its project", names(mei, "projectKey=DEMO"), "Support, Team")
	equal(t, "for someone who sees it", names(noam, "issueKey=DEMO-1"), "Support, Team")

	// A renamed group is found by its new name.
	ada.want(204, "PUT", ownGroups+"/"+team, `{"name":"Crew"}`)
	equal(t, "renamed", names(noam, "issueKey=DEMO-1&query=cre"), "Crew")
}
