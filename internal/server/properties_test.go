package server

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

const (
	issueProperties   = issuePath + "/DEMO-1/properties"
	projectProperties = restPath + "/project/DEMO/properties"
	userProperties    = restPath + "/user/properties"
)

func issueTypeProperties(id string) string { return restPath + "/issuetype/" + id + "/properties" }

func boardProperties(id any) string { return fmt.Sprintf("%s/%v/properties", boardPath, id) }

func sprintProperties(id string) string { return sprintPath + "/" + id + "/properties" }

// inboxCount is how many notifications a person has.
func inboxCount(c *client) int {
	c.site.t.Helper()
	return len(c.want(200, "GET", inbox, "").at("values").([]any))
}

// issueState is what a property change must leave alone.
type issueState struct {
	updated, history string
	inbox            int
}

func stateOf(c *client, key string) issueState {
	c.site.t.Helper()
	one := issuePath + "/" + key
	return issueState{
		updated: fmt.Sprint(c.want(200, "GET", one, "").at("fields", "updated")),
		history: fmt.Sprint(c.want(200, "GET", one+"/changelog", "").at("total")),
		inbox:   inboxCount(c),
	}
}

func TestIssueProperties(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))

	// Signed-out requests are refused, and a missing thing looks like a missing key.
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		s.anonymous().want(401, method, issueProperties+"/example", `{"a":1}`)
	}
	s.anonymous().want(401, "GET", issueProperties, "")
	mei.want(404, "GET", issuePath+"/NOPE/properties", "")
	mei.want(404, "GET", issueProperties+"/example", "")

	before := stateOf(mei, "DEMO-1")
	created := mei.want(201, "PUT", issueProperties+"/example", `{"owner": "admin", "weight": 50}`)
	equal(t, "key", created.at("key"), "example")
	equal(t, "owner", created.at("value", "owner"), "admin")
	equal(t, "weight", created.at("value", "weight"), 50.0)
	replaced := mei.want(200, "PUT", issueProperties+"/example", `{"owner":"me","weight":60}`)
	equal(t, "new weight", replaced.at("value", "weight"), 60.0)
	got := mei.want(200, "GET", issueProperties+"/example", "")
	equal(t, "got key", got.at("key"), "example")
	equal(t, "got owner", got.at("value", "owner"), "me")
	mei.want(201, "PUT", issueProperties+"/alpha", `1`)
	mei.want(201, "PUT", issueProperties+"/zeta", `[1,2]`)
	list := mei.want(200, "GET", issueProperties, "")
	equal(t, "sorted keys", list.texts(list.at("keys"), "key"), "alpha, example, zeta")
	equal(t, "self", strings.HasSuffix(list.at("keys", 0, "self").(string), issueProperties+"/alpha"), true)
	mei.want(204, "DELETE", issueProperties+"/example", "")
	mei.want(404, "GET", issueProperties+"/example", "")
	mei.want(404, "DELETE", issueProperties+"/example", "")

	// Property changes leave the issue, its history and notifications alone.
	after := stateOf(mei, "DEMO-1")
	equal(t, "updated", after.updated, before.updated)
	equal(t, "history", after.history, before.history)
	equal(t, "inbox", after.inbox, before.inbox)

	// A viewer without Edit issues reads them but can't change them.
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Viewer", "")
	equal(t, "viewer reads", mei.want(200, "GET", issueProperties+"/alpha", "").at("value"), 1.0)
	mei.want(403, "PUT", issueProperties+"/mine", `{"a":1}`)
	mei.want(403, "DELETE", issueProperties+"/alpha", "")
	equal(t, "still there", mei.want(200, "GET", issueProperties+"/alpha", "").at("value"), 1.0)
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Member", "")
	mei.want(201, "PUT", issueProperties+"/mine", `{"a":1}`)

	// People who can't see the issue get the same 404 as for a missing one.
	noam.want(404, "GET", issueProperties, "")
	noam.want(404, "GET", issueProperties+"/mine", "")
	noam.want(404, "PUT", issueProperties+"/mine", `2`)
	noam.want(404, "DELETE", issueProperties+"/mine", "")
}

func TestIssuePropertySecurity(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	// Noam can't see the project, so only Mei and Ada are members of the level.
	id, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+meiID(mei)+`"}]}`)
	mei.want(201, "POST", issuePath, newIssueBody("Guarded"))
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"security":{"id":"`+level+`"}}}`)
	mei.want(201, "PUT", issueProperties+"/example", `{"a":1}`)
	mei.want(200, "GET", issueProperties+"/example", "")
	noam.want(404, "GET", issueProperties, "")
	noam.want(404, "GET", issueProperties+"/example", "")
	noam.want(404, "PUT", issueProperties+"/example", `2`)
	noam.want(404, "DELETE", issueProperties+"/example", "")

	// When the level no longer lets Mei in, its properties disappear with it.
	body := `{"schemeId":` + id + `,"version":1,"levels":[{"id":"` + level + `","name":"Secret","members":[{"type":"projectLead"}]}]}`
	ada.want(204, "PUT", saveSecurity, body)
	mei.want(404, "GET", issueProperties, "")
	mei.want(404, "GET", issueProperties+"/example", "")
	mei.want(404, "PUT", issueProperties+"/example", `2`)
	mei.want(404, "DELETE", issueProperties+"/example", "")
	equal(t, "lead reads", ada.want(200, "GET", issueProperties+"/example", "").at("value", "a"), 1.0)
}

// meiID is Mei's account ID, read from the issue she creates.
func meiID(c *client) string {
	c.site.t.Helper()
	id := c.want(200, "GET", "/rest/api/3/myself", "").at("accountId").(string)
	return id
}

func TestCommentProperties(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	l.addUser("outsider@example.com", "Outsider", false)
	out := l.signIn("outsider@example.com")

	// A limited comment is read by its author, the role's holders and server
	// administrators only.
	private := l.add(l.mei, quiet, l.noamID)
	base := "/rest/api/3/comment/" + private + "/properties"
	for _, c := range []*client{l.mei, l.lea, l.ada} {
		c.want(200, "GET", base, "")
		c.want(404, "GET", base+"/example", "")
	}
	for _, c := range []*client{l.noam, out} {
		c.want(404, "GET", base, "")
		c.want(404, "GET", base+"/example", "")
		c.want(404, "PUT", base+"/example", `{"a":1}`)
		c.want(404, "DELETE", base+"/example", "")
	}
	l.site.anonymous().want(401, "GET", base, "")
	l.site.anonymous().want(401, "PUT", base+"/example", `1`)
	l.mei.want(201, "PUT", base+"/example", `{"a":1}`)
	equal(t, "role holder reads", l.lea.want(200, "GET", base+"/example", "").at("value", "a"), 1.0)
	l.lea.want(403, "PUT", base+"/example", `{"a":2}`)
	l.ada.want(403, "PUT", base+"/example", `{"a":2}`)
	equal(t, "unchanged", l.mei.want(200, "GET", base+"/example", "").at("value", "a"), 1.0)

	// A group-limited comment is read by the group's members.
	grouped := l.add(l.mei, `{"type":"group","value":"Team"}`)
	groupBase := "/rest/api/3/comment/" + grouped + "/properties"
	l.lea.want(404, "GET", groupBase, "")
	l.ada.want(201, "POST", groupUsers+l.team, person(l.leaID))
	l.lea.want(200, "GET", groupBase, "")
	l.noam.want(404, "GET", groupBase, "")
	l.mei.want(201, "PUT", groupBase+"/example", `{"g":1}`)
	equal(t, "group member reads", l.lea.want(200, "GET", groupBase+"/example", "").at("value", "g"), 1.0)
	l.lea.want(403, "PUT", groupBase+"/example", `{"g":2}`)

	// A public comment is read by every member of the project.
	open := addComment(l.mei, "DEMO-1", "Open")
	openBase := "/rest/api/3/comment/" + open + "/properties"
	l.noam.want(200, "GET", openBase, "")
	out.want(404, "GET", openBase, "")
	before := stateOf(l.mei, "DEMO-1")
	created := l.mei.want(201, "PUT", openBase+"/zeta", `{"n":1}`)
	equal(t, "key", created.at("key"), "zeta")
	l.mei.want(201, "PUT", openBase+"/alpha", `2`)
	list := l.noam.want(200, "GET", openBase, "")
	equal(t, "sorted keys", list.texts(list.at("keys"), "key"), "alpha, zeta")
	equal(t, "self", strings.HasSuffix(list.at("keys", 0, "self").(string), openBase+"/alpha"), true)
	// Only the author sets. Deleting follows the comment's own grants.
	l.noam.want(403, "PUT", openBase+"/mine", `3`)
	l.lea.want(403, "PUT", openBase+"/mine", `3`)
	l.ada.want(403, "PUT", openBase+"/mine", `3`)
	l.noam.want(403, "DELETE", openBase+"/alpha", "")
	l.lea.want(204, "DELETE", openBase+"/alpha", "")
	l.mei.want(201, "PUT", openBase+"/alpha", `4`)
	l.ada.want(204, "DELETE", openBase+"/alpha", "")
	l.mei.want(204, "DELETE", openBase+"/zeta", "")
	l.mei.want(404, "DELETE", openBase+"/zeta", "")
	after := stateOf(l.mei, "DEMO-1")
	equal(t, "updated", after.updated, before.updated)
	equal(t, "history", after.history, before.history)
	equal(t, "inbox", after.inbox, before.inbox)

	// Missing comments answer like hidden ones.
	l.mei.want(404, "GET", "/rest/api/3/comment/999999/properties", "")
	l.mei.want(404, "GET", "/rest/api/3/comment/nope/properties", "")
	l.mei.want(404, "GET", openBase+"/missing", "")
}

func TestProjectBoardSprintProperties(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	p := ada.planner()
	bp := boardProperties(p.id)

	// Projects: readers see, administrators change.
	noam.want(404, "GET", projectProperties, "")
	noam.want(404, "PUT", projectProperties+"/example", `1`)
	empty := mei.want(200, "GET", projectProperties, "")
	equal(t, "empty", empty.texts(empty.at("keys"), "key"), "")
	mei.want(403, "PUT", projectProperties+"/example", `{"a":1}`)
	created := ada.want(201, "PUT", projectProperties+"/example", `{"a":1}`)
	equal(t, "key", created.at("key"), "example")
	equal(t, "member reads", mei.want(200, "GET", projectProperties+"/example", "").at("value", "a"), 1.0)
	mei.want(403, "DELETE", projectProperties+"/example", "")
	ada.want(200, "PUT", projectProperties+"/example", `{"a":2}`)
	lead := s.addUser("lead@example.com", "Project Lead", false)
	ada.want(204, "PUT", demoMembers+"/"+lead+"?role=Administrator", "")
	admin := s.signIn("lead@example.com")
	admin.want(200, "PUT", projectProperties+"/example", `{"a":3}`)
	admin.want(204, "DELETE", projectProperties+"/example", "")
	ada.want(404, "GET", projectProperties+"/example", "")
	ada.want(404, "GET", restPath+"/project/NOPE/properties", "")

	// Boards: the project's readers see them, its administrators change them.
	noam.want(404, "GET", bp, "")
	noam.want(404, "PUT", bp+"/example", `1`)
	mei.want(403, "PUT", bp+"/example", `{"a":1}`)
	ada.want(201, "PUT", bp+"/example", `{"a":1}`)
	equal(t, "board read", mei.want(200, "GET", bp+"/example", "").at("value", "a"), 1.0)
	mei.want(403, "DELETE", bp+"/example", "")
	admin.want(200, "PUT", bp+"/example", `{"a":2}`)
	admin.want(204, "DELETE", bp+"/example", "")
	ada.want(404, "GET", boardPath+"/999999/properties", "")

	// Sprints: the project's readers see them, holders of MANAGE_SPRINTS change them.
	sid := p.create("Week 1")
	sp := sprintProperties(sid)
	noam.want(404, "GET", sp, "")
	noam.want(404, "PUT", sp+"/example", `1`)
	mei.want(201, "PUT", sp+"/example", `{"s":1}`)
	equal(t, "sprint read", mei.want(200, "GET", sp+"/example", "").at("value", "s"), 1.0)
	ada.want(200, "PUT", sp+"/example", `{"s":2}`)
	ada.want(204, "DELETE", sp+"/example", "")
	mei.want(404, "GET", sp+"/example", "")
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Viewer", "")
	equal(t, "viewer reads", mei.want(200, "GET", sp, "").at("keys") != nil, true)
	mei.want(403, "PUT", sp+"/example", `{"s":3}`)
	ada.want(404, "GET", sprintProperties("999999"), "")
}

func TestUserProperties(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)

	// Without accountId the caller is meant; userKey and username are ignored.
	created := mei.want(201, "PUT", userProperties+"/example?userKey=ignored&username=ignored", `{"a":1}`)
	equal(t, "key", created.at("key"), "example")
	equal(t, "self read", mei.want(200, "GET", userProperties+"/example", "").at("value", "a"), 1.0)
	equal(t, "named read", ada.want(200, "GET", userProperties+"/example?accountId="+s.mei, "").at("value", "a"), 1.0)
	ada.want(404, "GET", userProperties+"/example?accountId="+s.ada, "")

	// People are seen by themselves, server administrators and project mates.
	noam.want(404, "GET", userProperties+"?accountId="+s.mei, "")
	noam.want(404, "PUT", userProperties+"/mine?accountId="+s.mei, `2`)
	noam.want(404, "DELETE", userProperties+"/example?accountId="+s.mei, "")
	noam.want(404, "GET", userProperties+"/example?accountId=missing", "")
	noam.want(200, "GET", userProperties, "")
	noam.want(201, "PUT", userProperties+"/mine", `{"n":1}`)
	equal(t, "own read", noam.want(200, "GET", userProperties+"/mine", "").at("value", "n"), 1.0)
	noam.want(204, "DELETE", userProperties+"/mine", "")

	// Project mates read but don't change; the person and administrators change.
	mei.want(200, "GET", userProperties+"?accountId="+s.ada, "")
	mei.want(403, "PUT", userProperties+"/mine?accountId="+s.ada, `2`)
	mei.want(403, "DELETE", userProperties+"/example?accountId="+s.ada, "")
	mei.want(404, "GET", userProperties+"?accountId="+noamID, "")
	mei.want(404, "PUT", userProperties+"/mine?accountId="+noamID, `2`)
	ada.want(201, "PUT", userProperties+"/example?accountId="+noamID, `{"b":2}`)
	equal(t, "admin reads", ada.want(200, "GET", userProperties+"/example?accountId="+noamID, "").at("value", "b"), 2.0)
	ada.want(204, "DELETE", userProperties+"/example?accountId="+noamID, "")
	noam.want(404, "GET", userProperties+"/example", "")

	mei.want(204, "DELETE", userProperties+"/example", "")
	s.anonymous().want(401, "GET", userProperties, "")
	s.anonymous().want(401, "PUT", userProperties+"/example", `1`)
}

func TestIssueTypeProperties(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	tp := issueTypeProperties("1")

	// Whoever can see the type reads its properties; only server administrators change them.
	noam.want(404, "GET", tp, "")
	noam.want(404, "PUT", tp+"/example", `1`)
	empty := mei.want(200, "GET", tp, "")
	equal(t, "empty", empty.texts(empty.at("keys"), "key"), "")
	mei.want(403, "PUT", tp+"/example", `{"a":1}`)
	created := ada.want(201, "PUT", tp+"/example", `{"a":1}`)
	equal(t, "key", created.at("key"), "example")
	equal(t, "read", mei.want(200, "GET", tp+"/example", "").at("value", "a"), 1.0)
	mei.want(403, "DELETE", tp+"/example", "")
	ada.want(200, "PUT", tp+"/example", `{"a":2}`)
	ada.want(204, "DELETE", tp+"/example", "")
	ada.want(404, "GET", tp+"/example", "")
	ada.want(404, "GET", issueTypeProperties("999999"), "")
	ada.want(404, "GET", issueTypeProperties("nope"), "")
	s.anonymous().want(401, "GET", tp, "")
	s.anonymous().want(401, "PUT", tp+"/example", `1`)
}

func TestPropertyLimits(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("Limits"))

	// Keys are 1 to 255 characters without control characters.
	for _, key := range []string{strings.Repeat("a", 256), "a%01b", "a%7fb"} {
		ada.want(400, "PUT", issueProperties+"/"+key, `1`)
		ada.want(400, "GET", issueProperties+"/"+key, "")
		ada.want(400, "DELETE", issueProperties+"/"+key, "")
	}
	long := strings.Repeat("k", 255)
	ada.want(201, "PUT", issueProperties+"/"+long, `1`)
	ada.want(204, "DELETE", issueProperties+"/"+long, "")
	// Keys are case-sensitive.
	ada.want(201, "PUT", issueProperties+"/Key", `1`)
	ada.want(201, "PUT", issueProperties+"/key", `2`)
	equal(t, "both keys", len(ada.want(200, "GET", issueProperties, "").at("keys").([]any)), 2)
	equal(t, "Key", ada.want(200, "GET", issueProperties+"/Key", "").at("value"), 1.0)
	equal(t, "key", ada.want(200, "GET", issueProperties+"/key", "").at("value"), 2.0)

	// Values are any JSON except null, up to 32768 bytes compact.
	for _, bad := range []string{"null", `"` + strings.Repeat("a", 32767) + `"`, `{"a":`, `[1,2`} {
		ada.want(400, "PUT", issueProperties+"/value", bad)
	}
	big := `"` + strings.Repeat("a", 32766) + `"`
	ada.want(201, "PUT", issueProperties+"/value", big)
	equal(t, "bytes", len(ada.want(200, "GET", issueProperties+"/value", "").at("value").(string)), 32766)
	ada.want(201, "PUT", issueProperties+"/spaced", ` { "a" : 1 } `)
	ada.want(204, "DELETE", issueProperties+"/value", "")
	ada.want(204, "DELETE", issueProperties+"/spaced", "")
	ada.want(204, "DELETE", issueProperties+"/Key", "")
	ada.want(204, "DELETE", issueProperties+"/key", "")

	// At most 100 keys per thing.
	for i := range 100 {
		ada.want(201, "PUT", issueProperties+"/k"+strconv.Itoa(i), `1`)
	}
	ada.want(400, "PUT", issueProperties+"/over", `1`)
	ada.want(200, "PUT", issueProperties+"/k0", `2`) // replacing one still fits
	ada.want(204, "DELETE", issueProperties+"/k0", "")
	ada.want(201, "PUT", issueProperties+"/over", `1`)
}

// numericID parses the string ID that an answer gives.
func numericID(t *testing.T, id any) int64 {
	t.Helper()
	n, err := strconv.ParseInt(fmt.Sprint(id), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// jsonIDs is a JSON list of issue IDs.
func jsonIDs(ids ...int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return "[" + strings.Join(parts, ",") + "]"
}
