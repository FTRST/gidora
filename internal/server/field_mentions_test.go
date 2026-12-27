package server

import (
	"fmt"
	"strings"
	"testing"
)

// mentionIn writes a long text field that mentions these accounts, for a request.
func mentionIn(field string, accounts ...string) string {
	return `"` + field + `":` + mentioning(accounts...)
}

// kinds lists what the person's notifications are about, newest first.
func (c *client) kinds() string {
	c.site.t.Helper()
	got := c.want(200, "GET", inbox, "")
	return got.texts(got.at("values"), "kind")
}

// watching says whether the person watches DEMO-1.
func (c *client) watching() any {
	c.site.t.Helper()
	return c.want(200, "GET", watchersPath, "").at("isWatching")
}

func TestMentionsInLongTextFields(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	notes := addField(ada, "textarea")
	edit := func(accounts ...string) {
		t.Helper()
		ada.want(204, "PUT", watchedIssue, `{"fields":{`+mentionIn(notes, accounts...)+`}}`)
	}
	const start = `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"First",`

	// Noam has no access, so the text is saved and nobody tells them.
	ada.want(201, "POST", issuePath, start+mentionIn(notes, s.mei, s.mei, s.ada, noamID, "nobody")+`}}`)
	equal(t, "on creation", mei.kinds(), "mention")
	equal(t, "watching", mei.watching(), true)
	unread(ada, 0)
	unread(noam, 0)
	saved := ada.want(200, "GET", watchedIssue, "").at("fields", notes, "content", 0, "content", 0, "content")
	equal(t, "saved as it is", len(saved.([]any)), 6)

	// Only a mention that the field didn't have before counts, also for someone
	// who stopped watching.
	edit(s.mei, noamID)
	unread(mei, 1)
	mei.want(204, "DELETE", watchersPath+"?accountId="+s.mei, "")
	edit()
	edit(s.mei)
	unread(mei, 2)
	equal(t, "still stopped", mei.watching(), false)

	// Getting access later doesn't send old mentions. A new one does.
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Viewer", "")
	unread(noam, 0)
	edit(s.mei, noamID)
	equal(t, "mentioned later", noam.kinds(), "mention")
	equal(t, "now watching", noam.watching(), true)
	unread(mei, 2)
}

func TestMentionsInSeveralTexts(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	notes, more, short := addField(ada, "textarea"), addField(ada, "textarea"), addField(ada, "textfield")
	ada.want(201, "POST", issuePath, newIssueBody("First"))
	edit := func(fields ...string) {
		t.Helper()
		ada.want(204, "PUT", watchedIssue, `{"fields":{`+strings.Join(fields, ",")+`}}`)
	}
	description := func(accounts ...string) string { return `"description":` + mentioning(accounts...) }

	// One change tells a person once, however many of its texts mention them.
	edit(mentionIn(notes, s.mei), mentionIn(more, s.mei))
	equal(t, "two fields", mei.kinds(), "mention")
	edit(mentionIn(notes), mentionIn(more))
	edit(description(s.mei), mentionIn(notes, s.mei), mentionIn(more, s.mei))
	equal(t, "the description and two fields", mei.kinds(), "mention, mention")

	// Each text is compared with what it had itself.
	edit(mentionIn(more))
	edit(mentionIn(more, s.mei))
	unread(mei, 3)

	// Being assigned says more than being mentioned in a field.
	edit(mentionIn(notes))
	edit(`"assignee":{"accountId":"`+s.mei+`"}`, mentionIn(notes, s.mei))
	equal(t, "assigned", mei.kinds(), "assignment, mention, mention, mention")

	// A short text is only text, also when it reads like a document.
	text := fmt.Sprintf(`{"type":"doc","version":1,"content":[{"type":"mention","attrs":{"id":%q}}]}`, s.ada)
	mei.want(204, "PUT", watchedIssue, fmt.Sprintf(`{"fields":{%q:%q}}`, short, text))
	equal(t, "kept as text", ada.want(200, "GET", watchedIssue, "").at("fields", short), text)
	unread(ada, 0)
}

// A move that asks for a long text field counts its mentions like an edit.
func TestMentionInAFieldOnAMove(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	notes := addField(ada, "textarea")
	finish := moveScreen(ada, moveField(notes, true))
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	const moves = watchedIssue + "/transitions"
	if ada.want(400, "POST", moves, moveTo(finish)).at("errors", notes) == nil {
		t.Error("no error for the required field")
	}
	ada.want(204, "POST", moves, moveWith(finish, `,"fields":{`+mentionIn(notes, s.mei)+`}`))
	equal(t, "once, as a mention", mei.kinds(), "mention")
	equal(t, "watching", mei.watching(), true)

	// The move back keeps the text, so its mention isn't new.
	ada.want(204, "POST", moves, moveTo("7"))
	equal(t, "as a watcher", mei.kinds(), "status, mention")
}

// Screens only change forms. A field that the project's screen leaves out still
// counts when a move fills it.
func TestMentionInAHiddenField(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	notes := addField(ada, "textarea")
	finish := moveScreen(ada, moveField(notes, false))
	version := ada.want(200, "GET", moveScreens, "").at("version")
	ada.want(204, "POST", moveScreens, fmt.Sprintf(`{"version":%v,"action":"update","id":"1","fields":[
 {"key":"description","create":true,"edit":true,"page":true,"required":false}]}`, version))
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	equal(t, "on the form", ada.want(200, "GET", watchedIssue+"/editmeta", "").at("fields", notes), nil)
	fields := `"fields":{` + mentionIn(notes, s.mei) + `}`
	if ada.want(400, "PUT", watchedIssue, `{`+fields+`}`).at("errors", notes) == nil {
		t.Error("no error for a field that isn't on the form")
	}
	unread(mei, 0)
	ada.want(204, "POST", watchedIssue+"/transitions", moveWith(finish, `,`+fields))
	equal(t, "told", mei.kinds(), "mention")
	equal(t, "watching", mei.watching(), true)
}

// What the dialog of a move and its actions save in a field is one change.
func TestMentionsAndMoveActions(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	notes := addField(ada, "textarea")
	screen := moveScreenID(ada, moveField(notes, false))
	flow := strings.Replace(acting("Flow", "", updateField(notes, "append", "Shipped")),
		`"id":"42"`, `"transitionScreen":{"ruleKey":"system:transition-screen","parameters":{"screenId":"`+screen+`"}},"id":"42"`, 1)
	id := ada.want(200, "POST", flows+"/create", flow).at("workflows", 0, "id").(string)
	ada.want(204, "PUT", projectFlow, `{"workflowId":"`+id+`"}`)
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	const moves = watchedIssue + "/transitions"
	paragraphs := func() int {
		t.Helper()
		return len(ada.want(200, "GET", watchedIssue, "").at("fields", notes, "content").([]any))
	}
	ada.want(204, "POST", moves, moveWith("42", `,"fields":{`+mentionIn(notes, s.mei)+`}`))
	equal(t, "once", mei.kinds(), "mention")
	equal(t, "with what the action added", paragraphs(), 2)

	// The action adds to the text again. The mention in it is no longer new.
	ada.want(204, "POST", moves, moveTo("7"))
	ada.want(204, "POST", moves, moveTo("42"))
	equal(t, "as a watcher", mei.kinds(), "status, status, mention")
	equal(t, "added again", paragraphs(), 3)
}
