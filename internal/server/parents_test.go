package server

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const epicPath = "/rest/agile/1.0/epic"

// under is the rest of the body of newTask for an issue with a parent.
func under(key string) string { return `,"parent":{"key":"` + key + `"}` }

func setParent(key string) string { return `{"fields":{"parent":{"key":"` + key + `"}}}` }

// newFamily adds the epic DEMO-1, the story DEMO-2 in it, its sub-tasks DEMO-3 and
// DEMO-4, and the task DEMO-5.
func newFamily(t *testing.T) (s *site, ada, mei, noam *client) {
	t.Helper()
	s, ada, mei, noam, _ = newIssueSite(t)
	newTask(mei, "DEMO", "Epic", "")
	newTask(mei, "DEMO", "Story", under("DEMO-1"))
	newTask(mei, "DEMO", "Sub-task", under("DEMO-2"))
	newTask(mei, "DEMO", "Sub-task", under("DEMO-2"))
	newTask(mei, "DEMO", "Task", "")
	return s, ada, mei, noam
}

// familyOf returns the keys of the parent and the sub-tasks, such as "DEMO-1: DEMO-3".
func familyOf(c *client, key string) string {
	c.site.t.Helper()
	got := c.want(200, "GET", issuePath+"/"+key+"?fields=parent,subtasks", "")
	parent := ""
	if got.at("fields", "parent") != nil {
		parent = got.at("fields", "parent", "key").(string)
	}
	return parent + ": " + got.texts(got.at("fields", "subtasks"), "key")
}

// parentHistory lists what the history says about parents, and checks its total.
func parentHistory(c *client, key string) string {
	c.site.t.Helper()
	log := c.want(200, "GET", issuePath+"/"+key+"/changelog", "")
	var out []string
	for n := range log.at("values").([]any) {
		for _, item := range log.at("values", n, "items").([]any) {
			item := item.(map[string]any)
			if _, sent := item["linked"]; sent {
				c.site.t.Error("the history sends the ID of the other issue")
			}
			if item["field"] != "parent" {
				continue
			}
			if item["toString"] != nil {
				out = append(out, fmt.Sprint("+", item["toString"]))
			} else {
				out = append(out, fmt.Sprint("-", item["fromString"]))
			}
		}
	}
	equal(c.site.t, "total of "+key, log.at("total"), float64(len(log.at("values").([]any))))
	return strings.Join(out, " ")
}

func (c *client) found(query string) string {
	c.site.t.Helper()
	got := c.want(200, "POST", searchPath, fmt.Sprintf(`{"jql":%q,"fields":["summary"]}`, query+" ORDER BY key"))
	return got.texts(got.at("issues"), "key")
}

func TestParents(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam := newFamily(t)
	equal(t, "story", familyOf(mei, "DEMO-2"), "DEMO-1: DEMO-3, DEMO-4")
	equal(t, "sub-task", familyOf(mei, "DEMO-3"), "DEMO-2: ")
	equal(t, "epic", familyOf(mei, "DEMO-1"), ": ")
	parent := mei.want(200, "GET", issuePath+"/DEMO-3", "")
	equal(t, "type of the parent", parent.at("fields", "parent", "fields", "issuetype", "name"), "Story")
	equal(t, "level", parent.at("fields", "issuetype", "hierarchyLevel"), -1.0)
	equal(t, "sub-task", parent.at("fields", "issuetype", "subtask"), true)
	noam.want(404, "PUT", issuePath+"/DEMO-5", setParent("DEMO-1"))

	refused := func(field, method, path, body string) {
		t.Helper()
		if mei.want(400, method, path, body).at("errors", field) == nil {
			t.Errorf("%s %s: no error for %s", path, body, field)
		}
	}
	for kind, more := range map[string][]string{
		"Sub-task": {"", `,"parent":null`, under("DEMO-1"), under("DEMO-3"), under("DEMO-99"), under("x")},
		"Task":     {under("DEMO-5"), under("DEMO-3"), `,"parent":5`, `,"parent":{"name":"DEMO-1"}`},
		"Epic":     {under("DEMO-1"), under("DEMO-2")},
	} {
		for _, fields := range more {
			refused("parent", "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"`+kind+`"},"summary":"No"`+fields+`}}`)
		}
	}
	for _, body := range []string{setParent("DEMO-5"), setParent("DEMO-2"), `{"update":{"parent":[{"add":{"key":"DEMO-1"}}]}}`, `{"update":{"parent":[]}}`,
		`{"fields":{"parent":null},"update":{"parent":[{"set":{"none":true}}]}}`} {
		refused("parent", "PUT", issuePath+"/DEMO-2", body)
	}
	refused("parent", "PUT", issuePath+"/DEMO-3", `{"fields":{"parent":null}}`)
	ada.want(201, "POST", projectPath, `{"key":"SHOP","name":"Shop"}`)
	newTask(ada, "SHOP", "Epic", "")
	ada.want(400, "PUT", issuePath+"/DEMO-5", setParent("SHOP-1"))

	// Each way to remove one, and back by ID.
	id := mei.want(200, "GET", issuePath+"/DEMO-1", "").at("id").(string)
	for _, body := range []string{`{"fields":{"parent":null}}`, `{"fields":{"parent":{}}}`, `{"update":{"parent":[{"set":{"none":true}}]}}`} {
		mei.want(204, "PUT", issuePath+"/DEMO-2", body)
		equal(t, body, familyOf(mei, "DEMO-2"), ": DEMO-3, DEMO-4")
		mei.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"parent":{"id":"`+id+`"}}}`)
	}
	equal(t, "history", parentHistory(mei, "DEMO-2"), "-DEMO-1 +DEMO-1 -DEMO-1 +DEMO-1 -DEMO-1 +DEMO-1")
	mei.want(204, "PUT", issuePath+"/DEMO-2", setParent("DEMO-1"))
	equal(t, "nothing new", strings.Count(parentHistory(mei, "DEMO-2"), "DEMO"), 6)

	// Older clients send an empty parent with every edit.
	mei.want(204, "PUT", "/rest/api/2/issue/DEMO-2", `{"fields":{"summary":"Two","parent":{}}}`)
	equal(t, "version 2", familyOf(mei, "DEMO-2"), "DEMO-1: DEMO-3, DEMO-4")

	field := func(kind string) any {
		meta := mei.want(200, "GET", issuePath+"/createmeta/DEMO/issuetypes/"+kind+"?maxResults=100", "")
		for n, f := range meta.at("fields").([]any) {
			if f.(map[string]any)["key"] == "parent" {
				return meta.at("fields", n, "required")
			}
		}
		return nil
	}
	equal(t, "form of a task", field("1"), false)
	equal(t, "form of an epic", field("4"), nil)
	equal(t, "form of a sub-task", field("5"), true)
}

func TestTypesChangeLevels(t *testing.T) {
	t.Parallel()
	_, ada, mei, _ := newFamily(t)
	equal(t, "children in the way", strings.Contains(fmt.Sprint(mei.want(400, "PUT", issuePath+"/DEMO-2", retype("4")).at("errors", "issuetype")), "2"), true)
	mei.want(400, "PUT", issuePath+"/DEMO-1", retype("1"))
	mei.want(204, "PUT", issuePath+"/DEMO-2", retype("1")) // the same level
	equal(t, "kept", familyOf(mei, "DEMO-2"), "DEMO-1: DEMO-3, DEMO-4")

	mei.want(400, "PUT", issuePath+"/DEMO-5", retype("5"))
	mei.want(204, "PUT", issuePath+"/DEMO-5", `{"fields":{"issuetype":{"id":"5"},"parent":{"key":"DEMO-2"}}}`)
	equal(t, "a sub-task now", familyOf(mei, "DEMO-2"), "DEMO-1: DEMO-3, DEMO-4, DEMO-5")
	mei.want(204, "PUT", issuePath+"/DEMO-5", retype("2"))
	equal(t, "a bug again", familyOf(mei, "DEMO-5"), ": ")
	equal(t, "history", parentHistory(mei, "DEMO-5"), "+DEMO-2 -DEMO-2")

	// A type gives way only to one of the same level.
	step := ada.want(201, "POST", typePath, `{"name":"Step","type":"subtask"}`)
	equal(t, "level", step.at("hierarchyLevel"), -1.0)
	id := step.at("id").(string)
	ada.want(204, "PUT", usual+"/issuetype", `{"issueTypeIds":["`+id+`"]}`)
	list := ada.want(200, "GET", typePath+"/5/alternatives", "")
	equal(t, "alternatives", list.texts(list.body, "name"), "Step")
	ada.want(400, "DELETE", typePath+"/5?alternativeIssueTypeId=1", "")
	ada.want(204, "DELETE", typePath+"/5?alternativeIssueTypeId="+id, "")
	equal(t, "replaced", typeOf(mei, "DEMO-3"), "Step")
	equal(t, "still a sub-task", familyOf(mei, "DEMO-3"), "DEMO-2: ")
}

func TestLevelsInSchemes(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	for _, bad := range []string{`{"name":"Few","issueTypeIds":["5"]}`, `{"name":"Few","issueTypeIds":["1","5"],"defaultIssueTypeId":"5"}`} {
		ada.want(400, "POST", schemePath, bad)
	}
	few := addTypeScheme(ada, "Few", "5", "1")
	ada.want(400, "PUT", schemePath+"/"+few, `{"defaultIssueTypeId":"5"}`)
	ada.want(400, "DELETE", schemePath+"/"+few+"/issuetype/1", "")
	demo := projectID(ada, "DEMO")
	assignTypes(ada, 204, few, demo)
	equal(t, "starts with", mei.want(200, "GET", issuePath+"/createmeta/DEMO/issuetypes", "").at("defaultIssueTypeId"), "1")
	path := projectPath + "/" + demo + "/hierarchy"
	got := mei.want(200, "GET", path, "")
	equal(t, "levels", got.texts(got.at("hierarchy"), "level"), "0, -1")
	equal(t, "type", got.at("hierarchy", 1, "issueTypes", 0, "name"), "Sub-task")
	noam.want(404, "GET", path, "")
	mei.want(400, "GET", projectPath+"/x/hierarchy", "")
	ada.site.anonymous().want(401, "GET", path, "")
}

func TestDeleteParents(t *testing.T) {
	t.Parallel()
	_, ada, mei, _ := newFamily(t)
	refused := ada.want(400, "DELETE", issuePath+"/DEMO-2", "")
	equal(t, "how many", refused.at("errors", "subtasks"), "2")
	ada.want(400, "DELETE", issuePath+"/DEMO-2?deleteSubtasks=false", "")
	ada.want(204, "DELETE", issuePath+"/DEMO-1", "")
	equal(t, "without its epic", familyOf(mei, "DEMO-2"), ": DEMO-3, DEMO-4")
	mei.want(200, "GET", issuePath+"/DEMO-2/changelog", "")

	// Everyone may delete what they report, and Ada reports one of the sub-tasks.
	allow(ada, "2", "BROWSE_PROJECTS", "CREATE_ISSUES", "EDIT_ISSUES")
	give(ada, "DELETE_ISSUES", "reporter", "")
	ada.want(204, "PUT", issuePath+"/DEMO-4", `{"fields":{"reporter":{"accountId":"`+ada.site.ada+`"}}}`)
	mei.want(403, "DELETE", issuePath+"/DEMO-2?deleteSubtasks=true", "")
	mei.want(200, "GET", issuePath+"/DEMO-3", "")
	ada.want(204, "DELETE", issuePath+"/DEMO-2?deleteSubtasks=true", "")
	for _, key := range []string{"DEMO-2", "DEMO-3", "DEMO-4"} {
		ada.want(404, "GET", issuePath+"/"+key, "")
	}
}

// Assigning is less than editing, and must not take a parent along.
func TestParentNeedsEditing(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newFamily(t)
	allow(ada, "2", "BROWSE_PROJECTS", "ASSIGN_ISSUES", "ASSIGNABLE_USER", "TRANSITION_ISSUES")
	assign := `"assignee":{"accountId":"` + s.mei + `"}`
	mei.want(204, "PUT", issuePath+"/DEMO-5", `{"fields":{`+assign+`}}`)
	mei.want(403, "PUT", issuePath+"/DEMO-5", `{"fields":{`+assign+under("DEMO-1")+`}}`)
	mei.want(403, "PUT", issuePath+"/DEMO-5", setParent("DEMO-1"))
	mei.want(403, "POST", epicPath+"/DEMO-1/issue", `{"issues":["DEMO-5"]}`)
	mei.want(403, "POST", epicPath+"/none/issue", `{"issues":["DEMO-2"]}`)
	mei.want(400, "POST", issuePath+"/DEMO-5/transitions", `{"transition":{"id":"2"},"fields":{"parent":{"key":"DEMO-1"}}}`)
	equal(t, "unchanged", familyOf(mei, "DEMO-5"), ": ")
}

// Mei loses sight of one end. Nothing may tell her that there is another.
func TestParentsArePrivate(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newFamily(t)
	level := ""
	hide := func(key string) {
		t.Helper()
		if level == "" {
			_, level = secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+s.ada+`"}]}`)
		}
		ada.want(204, "PUT", issuePath+"/"+key, `{"fields":{"reporter":{"accountId":"`+s.ada+`"},"security":{"id":"`+level+`"}}}`)
		mei.want(404, "GET", issuePath+"/"+key, "")
	}
	mei.want(204, "PUT", issuePath+"/DEMO-5", setParent("DEMO-1"))
	hide("DEMO-1")
	hide("DEMO-4")
	equal(t, "for Mei", familyOf(mei, "DEMO-2"), ": DEMO-3")
	equal(t, "for Ada", familyOf(ada, "DEMO-2"), "DEMO-1: DEMO-3, DEMO-4")
	equal(t, "history for Mei", parentHistory(mei, "DEMO-5"), "")
	equal(t, "history for Ada", parentHistory(ada, "DEMO-5"), "+DEMO-1")

	const demo = "project = DEMO AND "
	for query, want := range map[string]string{
		"parent is EMPTY": "DEMO-2, DEMO-5", "parent = EMPTY": "DEMO-2, DEMO-5", "parent is not EMPTY": "DEMO-3", "NOT parent is EMPTY": "DEMO-3",
		"parent != DEMO-2": "", "NOT parent = DEMO-2": "", "parent not in (DEMO-2)": "", "parent != DEMO-5": "DEMO-3",
	} {
		equal(t, query, mei.found(demo+query), want)
	}
	message := func(status int, method, path, body string) string {
		t.Helper()
		got := mei.want(status, method, path, body)
		return fmt.Sprint(got.at("errorMessages"), got.at("errors"))
	}
	equal(t, "a search for it", message(400, "POST", searchPath, searchBody("parent = DEMO-1")), message(400, "POST", searchPath, searchBody("parent = DEMO-9")))
	equal(t, "as a parent", message(400, "PUT", issuePath+"/DEMO-5", setParent("DEMO-1")), message(400, "PUT", issuePath+"/DEMO-5", setParent("DEMO-9")))
	equal(t, "as an epic", message(404, "GET", epicPath+"/DEMO-1", ""), message(404, "GET", epicPath+"/DEMO-9", ""))
	equal(t, "its issues", message(404, "GET", "/rest/software/1.0/epic/DEMO-1/issue", ""), message(404, "GET", "/rest/software/1.0/epic/DEMO-9/issue", ""))
	equal(t, "moved into it", message(404, "POST", epicPath+"/DEMO-1/issue", `{"issues":["DEMO-5"]}`), message(404, "POST", epicPath+"/DEMO-9/issue", `{"issues":["DEMO-5"]}`))
	equal(t, "epics", mei.want(200, "GET", mei.planner().board+"/epic", "").at("total"), 0.0)

	// Only what she sees is in the way, and what she doesn't see stays.
	equal(t, "to delete", mei.want(400, "DELETE", issuePath+"/DEMO-2", "").at("errors", "subtasks"), "1")
	mei.want(204, "DELETE", issuePath+"/DEMO-3", "")
	mei.want(204, "PUT", issuePath+"/DEMO-2", retype("4"))
	equal(t, "left behind", familyOf(ada, "DEMO-4"), ": ")
	equal(t, "why", parentHistory(ada, "DEMO-4"), "-DEMO-2")
	ada.want(204, "PUT", issuePath+"/DEMO-4", `{"fields":{"summary":"Still here"}}`)
	ada.want(204, "PUT", issuePath+"/DEMO-4", setParent("DEMO-5"))
	mei.want(204, "DELETE", issuePath+"/DEMO-5", "")
	equal(t, "left behind again", familyOf(ada, "DEMO-4"), ": ")
}

func TestSubtaskLevel(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newFamily(t)
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+s.ada+`"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"reporter":{"accountId":"`+s.ada+`"},"security":{"id":"`+level+`"}}}`)
	hidden := newTask(ada, "DEMO", "Sub-task", under("DEMO-2"))
	mei.want(404, "GET", issuePath+"/"+hidden, "")
	open := newTask(ada, "DEMO", "Sub-task", under("DEMO-2")+`,"security":null`)
	mei.want(200, "GET", issuePath+"/"+open, "")
}

func TestSubtasksStayWithTheirParent(t *testing.T) {
	t.Parallel()
	_, ada, mei, _ := newFamily(t)
	p := ada.planner()
	field := addField(ada, "float")
	ada.want(204, "PUT", estimationPath, `{"fieldId":"`+field+`"}`)
	for _, key := range []string{"DEMO-2", "DEMO-3"} {
		p.want(200, "PUT", p.estimate(key), `{"value":"3"}`)
	}
	refused := func(path, body string, method string) {
		t.Helper()
		mei.want(400, method, path, body)
	}
	backlog := fmt.Sprintf("/rest/agile/1.0/backlog/%v/issue", p.id)

	// Without sprints
	equal(t, "on the board", p.keys(p.cards), "DEMO-1, DEMO-2, DEMO-3, DEMO-4, DEMO-5")
	refused(backlog, `{"issues":["DEMO-3"]}`, "POST")
	mei.want(204, "POST", backlog, `{"issues":["DEMO-2"]}`)
	equal(t, "in the backlog", p.keys(p.backlog), "DEMO-2")
	equal(t, "left on the board", p.keys(p.cards), "DEMO-1, DEMO-5")
	mei.moveIssue("DEMO-3", "2")
	equal(t, "still in the backlog", p.keys(p.cards), "DEMO-1, DEMO-5")
	wantSum(t, mei, backlogEstimates, "0", "3", 0)
	mei.moveIssue("DEMO-2", "2")
	equal(t, "back together", p.keys(p.cards), "DEMO-1, DEMO-2, DEMO-3, DEMO-4, DEMO-5")

	// Order
	rank := func(issue, where, anchor, want string) {
		t.Helper()
		mei.want(204, "PUT", rankPath, `{"issues":["`+issue+`"],"`+where+`":"`+anchor+`"}`)
		equal(t, issue+" "+where+" "+anchor, p.keys(p.cards), want)
	}
	rank("DEMO-5", "rankBeforeIssue", "DEMO-4", "DEMO-1, DEMO-5, DEMO-2, DEMO-3, DEMO-4")
	rank("DEMO-5", "rankAfterIssue", "DEMO-2", "DEMO-1, DEMO-2, DEMO-3, DEMO-4, DEMO-5")
	rank("DEMO-2", "rankAfterIssue", "DEMO-5", "DEMO-1, DEMO-5, DEMO-2, DEMO-3, DEMO-4")
	refused(rankPath, `{"issues":["DEMO-3"],"rankAfterIssue":"DEMO-5"}`, "PUT")
	refused(rankPath, `{"issues":["DEMO-2"],"rankAfterIssue":"DEMO-3"}`, "PUT")
	mei.want(204, "PUT", issuePath+"/DEMO-3", setParent("DEMO-5"))
	equal(t, "with the new parent", p.keys(p.cards), "DEMO-1, DEMO-5, DEMO-3, DEMO-2, DEMO-4")
	mei.want(204, "PUT", issuePath+"/DEMO-3", setParent("DEMO-2"))

	// With sprints. DEMO-3 is finished, but its parent isn't.
	one, two := p.create("One"), p.create("Two")
	p.add(one, "DEMO-2", "DEMO-5")
	p.start(one)
	equal(t, "cards", p.keys(p.cards), "DEMO-5, DEMO-2, DEMO-4, DEMO-3")
	equal(t, "in the sprint", p.keys(inSprint(one)), "DEMO-5, DEMO-2")
	equal(t, "backlog", p.keys(p.backlog), "DEMO-1")
	mei.moveIssue("DEMO-3", "3")
	mei.moveIssue("DEMO-5", "3")
	own := "/rest/gidora/1/sprint/" + one
	counts := mei.want(200, "GET", own+"/counts", "")
	equal(t, "finished", counts.at("finished"), 1.0)
	equal(t, "unfinished", counts.at("unfinished"), 1.0)
	ada.want(204, "POST", own+"/complete", `{"finished":1,"unfinished":1,"moveTo":`+two+`}`)
	equal(t, "moved on", p.keys(inSprint(two)), "DEMO-2")
	for _, key := range []string{"DEMO-2", "DEMO-3", "DEMO-4"} {
		equal(t, "sprint of "+key, mei.want(200, "GET", issuePath+"/"+key, "").at("fields", "sprint", "name"), "Two")
	}
	equal(t, "still counted", mei.want(200, "GET", own+"/counts", "").at("unfinished"), 1.0)
	log := mei.want(200, "GET", issuePath+"/DEMO-4/changelog", "")
	equal(t, "no entries about places", len(log.at("values").([]any)), 0)

	// A new one goes where its parent is, and leaves with it.
	added := newTask(mei, "DEMO", "Sub-task", under("DEMO-2"))
	equal(t, "added", mei.want(200, "GET", issuePath+"/"+added, "").at("fields", "sprint", "name"), "Two")
	ada.want(204, "DELETE", sprintPath+"/"+two, "")
	equal(t, "after deleting the sprint", mei.want(200, "GET", issuePath+"/"+added, "").at("fields", "sprint"), nil)
}

func TestParentInJQL(t *testing.T) {
	t.Parallel()
	_, _, mei, _ := newFamily(t)
	for query, want := range map[string]string{
		"parent = demo-2": "DEMO-3, DEMO-4", "parent in (DEMO-1, DEMO-2)": "DEMO-2, DEMO-3, DEMO-4", "parent != DEMO-2": "DEMO-2",
		"parent not in (DEMO-1)": "DEMO-3, DEMO-4", "parent is empty": "DEMO-1, DEMO-5", "parent is not empty": "DEMO-2, DEMO-3, DEMO-4",
		"NOT (parent = DEMO-2 OR issue = DEMO-1)": "DEMO-2", "NOT parent in (DEMO-1)": "DEMO-3, DEMO-4", "parent = DEMO-5": "",
	} {
		equal(t, query, mei.found(query), want)
	}
	for _, bad := range []string{"parent = DEMO-9", "parent > DEMO-1", "parent ~ DEMO-1", "ORDER BY parent", `parent in linkedIssues(DEMO-1)`} {
		mei.want(400, "POST", searchPath, searchBody(bad))
	}
	same(t, "suggested", mei.suggested("parent", "demo-2"), "DEMO-2")
}

func TestEpics(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam := newFamily(t)
	second := newTask(mei, "DEMO", "Epic", "")
	board := ada.planner().board
	list := func(query string) string {
		got := mei.want(200, "GET", board+"/epic"+query, "")
		return fmt.Sprint(got.at("total"), len(got.at("values").([]any)), got.at("isLast"))
	}
	equal(t, "all", list(""), "2 2 true")
	equal(t, "a page", list("?maxResults=1"), "2 1 false")
	mei.moveIssue(second, "3")
	equal(t, "done", list("?done=true"), "1 1 true")
	equal(t, "not done", list("?done=false"), "1 1 true")
	mei.want(400, "GET", board+"/epic?done=maybe", "")
	noam.want(404, "GET", board+"/epic", "")
	epic := mei.want(200, "GET", epicPath+"/"+second, "")
	equal(t, "done", epic.at("done"), true)
	equal(t, "name", epic.at("name"), "One")
	mei.want(404, "GET", epicPath+"/DEMO-2", "")
	noam.want(404, "GET", epicPath+"/DEMO-1", "")
	s.anonymous().want(401, "GET", epicPath+"/DEMO-1", "")

	in := func(key string) string {
		got := mei.want(200, "GET", "/rest/software/1.0/epic/"+key+"/issue", "")
		return got.texts(got.at("issues"), "key")
	}
	mei.want(204, "POST", epicPath+"/"+second+"/issue", `{"issues":["DEMO-2","DEMO-5"]}`)
	equal(t, "moved", in(second), "DEMO-2, DEMO-5")
	equal(t, "left", in("DEMO-1"), "")
	equal(t, "history", parentHistory(mei, "DEMO-2"), "-DEMO-1 +"+second)
	first := mei.want(200, "GET", "/rest/software/1.0/epic/"+second+"/issue?maxResults=1", "")
	next := mei.want(200, "GET", "/rest/software/1.0/epic/"+second+"/issue?nextPageToken="+first.at("nextPageToken").(string), "")
	equal(t, "next page", next.at("issues", 0, "key"), "DEMO-5")
	mei.want(204, "POST", epicPath+"/none/issue", `{"issues":["DEMO-2","DEMO-5"]}`)
	equal(t, "removed", in(second), "")

	many := `"` + strings.Join(slices.Repeat([]string{"DEMO-2"}, 51), `","`) + `"`
	for _, issues := range []string{"", many, `"DEMO-2","DEMO-2"`, `"DEMO-3"`, `"DEMO-1"`} {
		mei.want(400, "POST", epicPath+"/"+second+"/issue", `{"issues":[`+issues+`]}`)
	}
	mei.want(404, "POST", epicPath+"/"+second+"/issue", `{"issues":["DEMO-2","DEMO-99"]}`)
	equal(t, "all or none", in(second), "")
	noam.want(404, "POST", epicPath+"/"+second+"/issue", `{"issues":["DEMO-2"]}`)
}
