package server

import (
	"fmt"
	"strings"
	"testing"
)

// moveScreen gives DEMO a workflow in which move 42 finishes an issue with a
// screen of these fields, and move 7 reopens it. It returns the ID of the first.
func moveScreen(ada *client, fields string) string {
	t := ada.site.t
	t.Helper()
	version := int(ada.want(200, "GET", moveScreens, "").at("version").(float64))
	ada.want(204, "POST", moveScreens, fmt.Sprintf(`{"version":%d,"action":"create","name":"Finish","fields":[%s]}`, version, fields))
	all := ada.want(200, "GET", moveScreens, "").at("screens").([]any)
	screen := all[len(all)-1].(map[string]any)["id"].(string)
	body := strings.Replace(screenedGraph(screen), `"toStatusReference":"3"}]`,
		`"toStatusReference":"3"},{"id":"7","name":"Reopen","type":"DIRECTED","links":[{"fromStatusReference":"3"}],"toStatusReference":"1",
		"transitionScreen":{"ruleKey":"system:transition-screen","parameters":{"screenId":"`+screen+`"}}}]`, 1)
	flow := ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Finishing",`+body+`}]}`).at("workflows", 0, "id").(string)
	ada.want(204, "PUT", projectFlow, `{"workflowId":"`+flow+`"}`)
	return "42"
}

func moveField(key string, required bool) string {
	return fmt.Sprintf(`{"key":%q,"create":false,"edit":true,"page":false,"required":%t}`, key, required)
}

func moveWith(id, rest string) string { return `{"transition":{"id":"` + id + `"}` + rest + `}` }

func addingComment(document string) string {
	return `,"update":{"comment":[{"add":{"body":` + document + `}}]}`
}

func TestCommentOnMove(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	const issue, moves = issuePath + "/DEMO-1", issuePath + "/DEMO-1/transitions"
	untouched := func(what string) {
		t.Helper()
		equal(t, what+": status", ada.want(200, "GET", issue, "").at("fields", "status", "id"), "1")
		equal(t, what+": comments", ada.want(200, "GET", issue+"/comment", "").at("total"), 0.0)
		equal(t, what+": history", ada.want(200, "GET", issue+"/changelog", "").at("total"), 0.0)
	}
	comment := addingComment(mentioning(s.ada))
	noam.want(404, "POST", moves, moveWith("2", comment))
	for name, update := range map[string]string{
		"blank":      addingComment(`{"type":"doc","version":1,"content":[{"type":"paragraph"}]}`),
		"text":       addingComment(`"Hello"`),
		"no body":    `,"update":{"comment":[{"add":{}}]}`,
		"no comment": `,"update":{"comment":[]}`,
		"two":        `,"update":{"comment":[{"add":{"body":` + mentioning() + `}},{"add":{"body":` + mentioning() + `}}]}`,
		"edit":       `,"update":{"comment":[{"edit":{"id":"1","body":` + mentioning() + `}}]}`,
		"remove":     `,"update":{"comment":[{"remove":{"id":"1"}}]}`,
		"visibility": `,"update":{"comment":[{"add":{"body":` + mentioning() + `,"visibility":{"type":"role","value":"x"}}}]}`,
		"properties": `,"update":{"comment":[{"add":{"body":` + mentioning() + `,"properties":[]}}]}`,
		"in fields":  `,"fields":{"comment":{"body":` + mentioning() + `}}`,
	} {
		mei.want(400, "POST", moves, moveWith("2", update))
		untouched(name)
	}
	if mei.want(400, "POST", moves, moveWith("99", comment)).at("errors", "transition") == nil {
		t.Error("no error for the transition")
	}
	untouched("unknown move")

	// The default workflow has no screens.
	mei.want(204, "POST", moves, moveWith("2", comment))
	equal(t, "status", mei.want(200, "GET", issue, "").at("fields", "status", "id"), "2")
	got := mei.want(200, "GET", issue+"/comment", "")
	equal(t, "comments", got.at("total"), 1.0)
	equal(t, "author", got.at("comments", 0, "author", "accountId"), s.mei)
	equal(t, "watching", ada.want(200, "GET", issue+"/watchers", "").at("isWatching"), true)

	// People who can't comment can still move.
	role := fmt.Sprint(ada.want(200, "POST", restPath+"/role", `{"name":"Mover"}`).at("id"))
	allow(ada, role, "BROWSE_PROJECTS", "TRANSITION_ISSUES")
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Mover", "")
	if mei.want(400, "POST", moves, moveWith("1", comment)).at("errors", "comment") == nil {
		t.Error("no error for the comment")
	}
	equal(t, "refused", ada.want(200, "GET", issue, "").at("fields", "status", "id"), "2")
	equal(t, "no new comment", ada.want(200, "GET", issue+"/comment", "").at("total"), 1.0)
	mei.want(204, "POST", moves, moveTo("1"))
}

// The issue is saved after the comment, so both must go.
func TestCommentOnFailedMove(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	s.exec("ALTER TABLE issues ADD CONSTRAINT unchanged CHECK (updated_at = created_at)")
	const issue = issuePath + "/DEMO-1"
	mei.want(500, "POST", issue+"/transitions", moveWith("3", addingComment(mentioning(s.ada))))
	got := ada.want(200, "GET", issue, "")
	equal(t, "status", got.at("fields", "status", "id"), "1")
	equal(t, "resolution", got.at("fields", "resolution"), nil)
	equal(t, "comments", ada.want(200, "GET", issue+"/comment", "").at("total"), 0.0)
	unread(ada, 0)
}

func TestScreenForCommentAndResolution(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	declined := addResolution(ada, "Declined")
	finish := moveScreen(ada, moveField("comment", true)+","+moveField("resolution", true))
	const issue, moves = issuePath + "/DEMO-1", issuePath + "/DEMO-1/transitions"
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	fields := func(id string) map[string]any {
		t.Helper()
		all := mei.want(200, "GET", moves+"?expand=transitions.fields&transitionId="+id, "")
		return all.at("transitions", 0, "fields").(map[string]any)
	}
	meta := reply{t: t, body: fields(finish)}
	equal(t, "comment required", meta.at("comment", "required"), true)
	equal(t, "comment operation", meta.at("comment", "operations", 0), "add")
	equal(t, "resolutions", meta.texts(meta.at("resolution", "allowedValues"), "name"), "Done, Declined")
	equal(t, "default", meta.at("resolution", "defaultValue", "name"), "Done")

	comment, resolution := addingComment(mentioning()), `,"fields":{"resolution":{"id":"`+declined+`"}}`
	for body, field := range map[string]string{
		"":         "comment",
		comment:    "resolution",
		resolution: "comment",
		comment + `,"fields":{"resolution":null}`:                  "resolution",
		comment + `,"fields":{"resolution":{"name":"Missing"}}`:    "resolution",
		comment + `,"fields":{"resolution":{"id":"99"}}`:           "resolution",
		comment + `,"fields":{"resolution":"Declined"}`:            "resolution",
		comment + resolution[:len(resolution)-1] + `,"labels":[]}`: "labels",
	} {
		if mei.want(400, "POST", moves, moveWith(finish, body)).at("errors", field) == nil {
			t.Errorf("%s: no error for %s", body, field)
		}
	}
	equal(t, "no comment", mei.want(200, "GET", issue+"/comment", "").at("total"), 0.0)
	equal(t, "no resolution", resolutionOf(mei, "DEMO-1"), nil)

	mei.want(204, "POST", moves, moveWith(finish, comment+resolution))
	equal(t, "chosen", resolutionOf(mei, "DEMO-1"), "Declined")
	equal(t, "comment", mei.want(200, "GET", issue+"/comment", "").at("total"), 1.0)
	log := mei.want(200, "GET", issue+"/changelog", "")
	equal(t, "one entry", log.at("total"), 1.0)
	equal(t, "changes", log.texts(log.at("values", 0, "items"), "field"), "status, resolution")

	// The same screen on a move that doesn't finish the issue.
	if _, offered := fields("7")["resolution"]; offered {
		t.Error("offers a resolution when reopening")
	}
	if mei.want(400, "POST", moves, moveWith("7", comment+resolution)).at("errors", "resolution") == nil {
		t.Error("no error for the resolution")
	}
	equal(t, "kept", resolutionOf(mei, "DEMO-1"), "Declined")
	mei.want(204, "POST", moves, moveWith("7", comment))
	equal(t, "cleared", resolutionOf(mei, "DEMO-1"), nil)

	// Neither field gets in the way of other forms.
	version := ada.want(200, "GET", moveScreens, "")
	ada.want(204, "POST", moveScreens, fmt.Sprintf(`{"version":%v,"action":"assign","id":%q,"projectId":%q,"issueTypeId":""}`,
		version.at("version"), version.at("screens", 1, "id"), fmt.Sprint(ada.want(200, "GET", projectPath+"/DEMO", "").at("id"))))
	mei.want(201, "POST", issuePath, newIssueBody("Two"))
	mei.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"summary":"New"}}`)
	equal(t, "on the page", len(mei.want(200, "GET", issuePath+"/DEMO-2", "").at("properties", "screen").([]any)), 0)

	// Who may not comment can't make a move that needs one.
	role := fmt.Sprint(ada.want(200, "POST", restPath+"/role", `{"name":"Mover"}`).at("id"))
	allow(ada, role, "BROWSE_PROJECTS", "TRANSITION_ISSUES")
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Mover", "")
	if _, offered := fields(finish)["comment"]; offered {
		t.Error("offers a comment to someone who may not comment")
	}
	message := fmt.Sprint(mei.want(400, "POST", moves, moveWith(finish, resolution)).at("errors", "comment"))
	if !strings.Contains(message, "cannot comment") {
		t.Error(message)
	}
}

func TestResolutionNeedsItsScreen(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	mei.want(400, "POST", issuePath+"/DEMO-1/transitions", moveWith("3", `,"fields":{"resolution":{"name":"Done"}}`))
	finish := moveScreen(ada, "")
	mei.want(400, "POST", issuePath+"/DEMO-1/transitions", moveWith(finish, `,"fields":{"resolution":{"name":"Done"}}`))
	meta := mei.want(200, "GET", issuePath+"/DEMO-1/transitions?expand=transitions.fields", "")
	equal(t, "an optional comment", meta.at("transitions", 0, "fields", "comment", "required"), false)
	mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveWith(finish, addingComment(mentioning())))
	equal(t, "default", resolutionOf(mei, "DEMO-1"), "Done")
}

func TestCommentOnMoveNotifies(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	ada.want(204, "PUT", demoMembers+"/"+noamID, "")
	ada.want(201, "POST", issuePath, newIssueBody("One")) // Ada watches it
	const moves = issuePath + "/DEMO-1/transitions"
	kinds := func(c *client) string {
		t.Helper()
		got := c.want(200, "GET", inbox, "")
		return got.texts(got.at("values"), "kind")
	}
	mei.want(204, "POST", moves, moveWith("2", addingComment(mentioning(noamID))))
	equal(t, "watcher", kinds(ada), "status")
	equal(t, "mentioned", kinds(noam), "mention")
	unread(mei, 0)
	id := mei.want(200, "GET", issuePath+"/DEMO-1/comment", "").at("comments", 0, "id")
	equal(t, "comment", noam.want(200, "GET", inbox, "").at("values", 0, "commentId"), id)

	// The status change stays in the inbox without the comment.
	mei.want(204, "DELETE", issuePath+"/DEMO-1/comment/"+id.(string), "")
	equal(t, "comment deleted", kinds(ada), "status")

	s.exec("INSERT INTO notification_settings (account_id, kind, choice) VALUES ($1, 'status', 'none')", s.ada)
	mei.want(204, "POST", moves, moveWith("3", addingComment(mentioning())))
	equal(t, "wants only comments", kinds(ada), "comment, status")
	mei.want(204, "POST", moves, moveTo("1"))
	unread(ada, 2)
}

// What jira-cli sends for issue move --comment --resolution.
func TestVersion2Move(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	finish := moveScreen(ada, moveField("resolution", false))
	addResolution(ada, "Declined")
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	const path = "/rest/api/2/issue/DEMO-1/transitions"
	mei.want(400, "POST", path, moveWith(finish, addingComment(`" "`)))
	mei.want(204, "POST", path, moveWith(finish, addingComment(`"Not now"`)+`,"fields":{"resolution":{"name":"Declined"}}`))
	equal(t, "resolution", resolutionOf(mei, "DEMO-1"), "Declined")
	equal(t, "comment", mei.want(200, "GET", issuePath+"/DEMO-1/comment", "").at("comments", 0, "body", "content", 0, "content", 0, "text"), "Not now")
}
