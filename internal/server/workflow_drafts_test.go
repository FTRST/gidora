package server

import (
	"fmt"
	"strings"
	"testing"
)

const draftsPath = "/rest/gidora/1/workflow-drafts"

func draftPath(id string) string { return "/rest/gidora/1/workflow/" + id + "/draft" }

// shared is a status in a draft that the draft doesn't change.
func shared(id, name, category string) string {
	return fmt.Sprintf(`{"statusReference":%q,"name":%q,"statusCategory":%q,"seen":{"name":%q,"description":"","statusCategory":%q}}`, id, name, category, name, category)
}

func draftMove(id, name, target, more string) string {
	return fmt.Sprintf(`{"id":%q,"name":%q,"type":"GLOBAL","toStatusReference":%q%s}`, id, name, target, more)
}

// draftBody starts in To Do. head comes first, such as "baseVersion":1.
func draftBody(head string, statuses, moves []string) string {
	moves = append([]string{`{"id":"0","name":"Start","type":"INITIAL","toStatusReference":"1"}`}, moves...)
	return fmt.Sprintf(`{%s,"statuses":[%s],"transitions":[%s]}`, head, strings.Join(statuses, ","), strings.Join(moves, ","))
}

var (
	toDo = shared("1", "To Do", "TODO")
	done = shared("3", "Done", "DONE")
	ship = draftMove("42", "Ship", "3", "")
)

func newDraftFlow(ada *client) string {
	ada.site.t.Helper()
	id := ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Shipping",`+graph+`}]}`).at("workflows", 0, "id").(string)
	ada.want(204, "PUT", projectFlow, `{"workflowId":"`+id+`"}`)
	return id
}

func seenRevision(d reply) string {
	return fmt.Sprintf(`{"revision":%q}`, d.at("revision"))
}

func TestDraftAccess(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	id := newDraftFlow(ada)
	path := draftPath(id)
	body := draftBody(`"baseVersion":1`, []string{toDo, done}, []string{ship})
	saved := ada.want(200, "PUT", path, body)
	revision := seenRevision(saved)
	for _, c := range []struct {
		who  *client
		code int
	}{{s.anonymous(), 401}, {mei, 403}, {noam, 403}} {
		c.who.want(c.code, "GET", draftsPath, "")
		c.who.want(c.code, "PUT", path, body)
		c.who.want(c.code, "DELETE", path+"?revision=x", "")
		c.who.want(c.code, "POST", path+"/publish", revision)
	}
	ada.want(404, "PUT", draftPath("missing"), body)
	ada.want(404, "POST", draftPath(defaultFlow)+"/publish", revision)
	ada.want(404, "DELETE", draftPath(defaultFlow)+"?revision=x", "")
	ada.want(400, "DELETE", path, "")
	ada.want(400, "POST", path+"/publish", `{}`)

	list := ada.want(200, "GET", draftsPath, "")
	equal(t, "workflow", list.at(0, "workflowId"), id)
	equal(t, "who", list.at(0, "changedBy", "accountId"), s.ada)
	equal(t, "base", list.at(0, "baseVersion"), float64(1))
	equal(t, "problems", len(list.at(0, "problems").([]any)), 0)
	ada.want(204, "DELETE", path+"?revision="+saved.at("revision").(string), "")
	equal(t, "discarded", len(ada.want(200, "GET", draftsPath, "").at().([]any)), 0)

	// Its draft goes with a workflow.
	other := ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Other",`+graph+`}]}`).at("workflows", 0, "id").(string)
	ada.want(200, "PUT", draftPath(other), body)
	ada.want(204, "DELETE", restPath+"/workflow/"+other, "")
	equal(t, "deleted", len(ada.want(200, "GET", draftsPath, "").at().([]any)), 0)
}

func TestDraftForm(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	path := draftPath(newDraftFlow(ada))
	const base = `"baseVersion":1`
	both := []string{toDo, done}
	for name, body := range map[string]string{
		"no version":         draftBody(`"description":""`, both, []string{ship}),
		"future version":     draftBody(`"baseVersion":2`, both, []string{ship}),
		"no statuses":        draftBody(base, nil, nil),
		"twice":              draftBody(base, []string{toDo, toDo}, nil),
		"number as a name":   draftBody(base, []string{toDo, strings.Replace(done, `"Done"`, `"12"`, 1)}, []string{ship}),
		"new with an ID":     draftBody(base, []string{toDo, `{"statusReference":"3","name":"New","statusCategory":"DONE"}`}, []string{ship}),
		"seen without ID":    draftBody(base, []string{toDo, strings.Replace(done, `"3"`, `"own"`, 1)}, nil),
		"unknown category":   draftBody(base, []string{toDo, strings.ReplaceAll(done, `"DONE"`, `"LATER"`)}, []string{ship}),
		"foreign target":     draftBody(base, both, []string{draftMove("42", "Go", "2", "")}),
		"same move ID":       draftBody(base, both, []string{ship, ship}),
		"second start":       draftBody(base, both, []string{strings.Replace(ship, "GLOBAL", "INITIAL", 1)}),
		"unknown rule":       draftBody(base, both, []string{draftMove("42", "Ship", "3", `,"validators":[{}]`)}),
		"unknown condition":  draftBody(base, both, []string{draftMove("42", "Ship", "3", `,"conditions":{"operation":"ANY","conditions":[{"ruleKey":"other"}]}`)}),
		"unknown action":     draftBody(base, both, []string{draftMove("42", "Ship", "3", `,"actions":[{"ruleKey":"other"}]`)}),
		"null character":     draftBody(base, both, []string{draftMove("42", "Ship", "3", `,"description":"a\u0000"`)}),
		"replacements twice": draftBody(base+`,"statusMappings":[{"oldStatusReference":"2","newStatusReference":"1"},{"oldStatusReference":"2","newStatusReference":"3"}]`, both, []string{ship}),
	} {
		if code, err := ada.send("PUT", path, body); err != nil || code != 400 {
			t.Errorf("%s: %d %v", name, code, err)
		}
	}
	equal(t, "nothing saved", len(ada.want(200, "GET", draftsPath, "").at().([]any)), 0)
}

func TestDraftConflicts(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	id := newDraftFlow(ada)
	path := draftPath(id)
	body := func(head string) string { return draftBody(head, []string{toDo, done}, []string{ship}) }
	ada.want(409, "PUT", path, body(`"baseVersion":1,"revision":"gone"`))
	first := ada.want(200, "PUT", path, body(`"baseVersion":1`)).at("revision").(string)
	ada.want(409, "PUT", path, body(`"baseVersion":1`))
	second := ada.want(200, "PUT", path, body(`"revision":"`+first+`"`)).at("revision").(string)
	ada.want(409, "PUT", path, body(`"revision":"`+first+`"`))
	ada.want(409, "DELETE", path+"?revision="+first, "")
	ada.want(409, "POST", path+"/publish", `{"revision":"`+first+`"}`)
	together(t, ada, s.signIn("ada@example.com"), path, body(`"revision":"`+second+`"`), body(`"revision":"`+second+`"`))

	// A draft that was discarded and started again is another one.
	now := ada.want(200, "GET", draftsPath, "").at(0, "revision").(string)
	ada.want(204, "DELETE", path+"?revision="+now, "")
	ada.want(200, "PUT", path, body(`"baseVersion":1`))
	ada.want(409, "PUT", path, body(`"revision":"`+now+`"`))
}

func TestPublishDraft(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	id := newDraftFlow(ada)
	path := draftPath(id)
	const issue = issuePath + "/DEMO-1"
	mei.want(201, "POST", issuePath, newIssueBody("First"))

	// To Do goes away, Done gets another name and Review is new.
	review := `{"statusReference":"new-1","name":"Draft review","statusCategory":"IN_PROGRESS"}`
	renamed := strings.Replace(done, `"name":"Done"`, `"name":"Shipped"`, 1)
	draft := func(head string) string {
		return strings.Replace(draftBody(head, []string{review, renamed}, []string{ship}), `"INITIAL","toStatusReference":"1"`, `"INITIAL","toStatusReference":"new-1"`, 1)
	}
	saved := ada.want(200, "PUT", path, draft(`"baseVersion":1`))
	equal(t, "problems", len(saved.at("problems").([]any)), 0)

	// Until then, nobody notices.
	published := ada.want(200, "POST", flows, `{"workflowIds":["`+id+`"]}`)
	equal(t, "version", published.at("workflows", 0, "version", "versionNumber"), float64(1))
	equal(t, "statuses", published.texts(published.at("statuses"), "name"), "Done, To Do")
	equal(t, "new status", ada.want(200, "GET", restPath+"/statuses/search?searchString=draft", "").at("total"), float64(0))
	equal(t, "moves", mei.want(200, "GET", issue+"/transitions", "").at("transitions", 0, "to", "name"), "Done")
	mei.want(201, "POST", issuePath, newIssueBody("Second"))
	equal(t, "start", mei.want(200, "GET", issuePath+"/DEMO-2", "").at("fields", "status", "id"), "1")

	// Without a replacement nothing changes, not even the shared name.
	refused := ada.want(400, "POST", path+"/publish", seenRevision(saved))
	equal(t, "message", refused.at("errorMessages", 0), "Choose replacements for To Do.")
	equal(t, "kept name", mei.want(200, "GET", restPath+"/statuses?id=3", "").at(0, "name"), "Done")
	equal(t, "no status", ada.want(200, "GET", restPath+"/statuses/search?searchString=draft", "").at("total"), float64(0))
	equal(t, "kept draft", len(ada.want(200, "GET", draftsPath, "").at().([]any)), 1)

	// The replacement for 2, which the workflow doesn't have, is ignored.
	saved = ada.want(200, "PUT", path, draft(`"revision":"`+saved.at("revision").(string)+`","statusMappings":[{"oldStatusReference":"1","newStatusReference":"new-1"},{"oldStatusReference":"2","newStatusReference":"3"}]`))
	ada.want(204, "POST", path+"/publish", seenRevision(saved))
	got := mei.want(200, "GET", issue, "")
	equal(t, "moved", got.at("fields", "status", "name"), "Draft review")
	log := mei.want(200, "GET", issue+"/changelog", "")
	equal(t, "history", log.at("values", 0, "items", 0, "toString"), "Draft review")
	equal(t, "renamed", mei.want(200, "GET", restPath+"/statuses?id=3", "").at(0, "name"), "Shipped")
	published = ada.want(200, "POST", flows, `{"workflowIds":["`+id+`"]}`)
	equal(t, "next version", published.at("workflows", 0, "version", "versionNumber"), float64(2))
	equal(t, "drafts", len(ada.want(200, "GET", draftsPath, "").at().([]any)), 0)
	ada.want(404, "POST", path+"/publish", seenRevision(saved))
}

func TestStaleDrafts(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	id := newDraftFlow(ada)
	path := draftPath(id)
	revision := ""
	// save replaces the draft and returns the types of its problems.
	kinds := func(problems any) string {
		var all []string
		for _, p := range problems.([]any) {
			all = append(all, p.(map[string]any)["type"].(string))
		}
		return strings.Join(all, ",")
	}
	save := func(statuses, moves []string) string {
		t.Helper()
		head := `"baseVersion":1`
		if revision != "" {
			head += `,"revision":"` + revision + `"`
		}
		got := ada.want(200, "PUT", path, draftBody(head, statuses, moves))
		revision = got.at("revision").(string)
		return kinds(got.at("problems"))
	}
	now := func() string { return kinds(ada.want(200, "GET", draftsPath, "").at(0, "problems")) }
	refused := func(text string) {
		t.Helper()
		got := ada.want(400, "POST", path+"/publish", `{"revision":"`+revision+`"}`)
		if message := fmt.Sprint(got.at("errorMessages", 0)); !strings.Contains(message, text) {
			t.Errorf("%q doesn't say %q", message, text)
		}
	}

	equal(t, "unreachable", save([]string{toDo, done}, nil), "unreachable")
	refused(`"Done" can't be reached`)

	// A status that only the draft uses can be deleted.
	made := func(name string) string {
		return ada.want(200, "POST", restPath+"/statuses", `{"scope":{"type":"GLOBAL"},"statuses":[{"name":"`+name+`","statusCategory":"DONE"}]}`).at(0, "id").(string)
	}
	extra := made("Extra")
	equal(t, "fine", save([]string{toDo, shared(extra, "Extra", "DONE")}, []string{draftMove("42", "Ship", extra, "")}), "")
	ada.want(204, "DELETE", restPath+"/statuses?id="+extra, "")
	equal(t, "status", now(), "statusDeleted")
	refused(`"Extra" was deleted`)

	own := `{"statusReference":"new-1","name":"Checked","statusCategory":"DONE"}`
	equal(t, "own", save([]string{toDo, own}, []string{draftMove("42", "Ship", "new-1", "")}), "")
	checked := made("checked")
	equal(t, "name", now(), "statusName")
	refused(`"Checked"`)

	edit := strings.Replace(shared(checked, "checked", "DONE"), `"name":"checked"`, `"name":"Seen"`, 1)
	equal(t, "edit", save([]string{toDo, edit}, []string{draftMove("42", "Ship", checked, "")}), "")
	ada.want(204, "PUT", restPath+"/statuses", `{"statuses":[{"id":"`+checked+`","name":"Theirs","statusCategory":"DONE"}]}`)
	equal(t, "changed", now(), "statusChanged")
	refused(`"Seen"`)

	// What a draft names can be deleted, unlike what a workflow names.
	role := fmt.Sprint(ada.want(200, "POST", restPath+"/role", `{"name":"Checker"}`).at("id"))
	group := ada.want(201, "POST", restPath+"/group", `{"name":"Checkers"}`).at("groupId").(string)
	rule := func(parameter, id string) string {
		return fmt.Sprintf(`,"conditions":{"operation":"ANY","conditions":[{"ruleKey":"system:restrict-issue-transition","parameters":{%q:%q}}]}`, parameter, id)
	}
	equal(t, "rules", save([]string{toDo, done}, []string{draftMove("42", "Ship", "3", rule("roleIds", role)), draftMove("43", "Send", "3", rule("groupIds", group))}), "")
	ada.want(204, "DELETE", restPath+"/role/"+role, "")
	equal(t, "role", now(), "rule")
	ada.want(200, "DELETE", restPath+"/group?groupId="+group, "")
	equal(t, "group", now(), "rule,rule")
	refused(`"Ship"`)

	field := addField(ada, "select")
	red, _ := addChoices(ada, field)
	equal(t, "action", save([]string{toDo, done}, []string{draftMove("42", "Ship", "3", `,"actions":[`+updateField(field, "replace", red)+`]`)}), "")
	context := ada.want(200, "GET", fieldPath+"/"+field+"/context", "").at("values", 0, "id").(string)
	ada.want(204, "DELETE", fieldPath+"/"+field+"/context/"+context+"/option/"+red, "")
	equal(t, "choice", now(), "action")
	refused(`"Ship"`)

	screen := func(id string) string {
		return `,"transitionScreen":{"ruleKey":"system:transition-screen","parameters":{"screenId":"` + id + `"}}`
	}
	equal(t, "screen", save([]string{toDo, done}, []string{draftMove("42", "Ship", "3", screen("999999"))}), "screen")
	refused(`"Ship"`)

	equal(t, "repaired", save([]string{toDo, done}, []string{ship}), "")
	ada.want(204, "POST", path+"/publish", `{"revision":"`+revision+`"}`)
}

func TestDraftOfAnOlderVersion(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	id := newDraftFlow(ada)
	path := draftPath(id)
	body := func(head string) string { return draftBody(head, []string{toDo, done}, []string{ship}) }
	saved := ada.want(200, "PUT", path, body(`"baseVersion":1`))

	// Another name is no other workflow.
	ada.want(200, "PUT", "/rest/gidora/1/workflow/"+id+"/name", `{"name":"Delivery","version":1}`)
	equal(t, "renamed", ada.want(200, "GET", draftsPath, "").at(0, "baseVersion"), float64(2))

	ada.want(200, "POST", flows+"/update", `{"workflows":[{"id":"`+id+`","version":{"versionNumber":2},`+graph+`}]}`)
	refused := ada.want(409, "POST", path+"/publish", seenRevision(saved))
	if !strings.Contains(fmt.Sprint(refused.at("errorMessages", 0)), "has changed since") {
		t.Error("the answer doesn't say what happened")
	}
	// Saving alone doesn't take over the newer version. Asking for it does.
	saved = ada.want(200, "PUT", path, body(`"revision":"`+saved.at("revision").(string)+`"`))
	ada.want(409, "POST", path+"/publish", seenRevision(saved))
	saved = ada.want(200, "PUT", path, body(`"baseVersion":3,"revision":"`+saved.at("revision").(string)+`"`))
	ada.want(204, "POST", path+"/publish", seenRevision(saved))
	got := ada.want(200, "POST", flows, `{"workflowIds":["`+id+`"]}`)
	equal(t, "version", got.at("workflows", 0, "version", "versionNumber"), float64(4))
	equal(t, "name", got.at("workflows", 0, "name"), "Delivery")
	equal(t, "move", got.at("workflows", 0, "transitions", 1, "type"), "GLOBAL")
}

// A screen that the draft removes must not come back from the published workflow.
func TestDraftWithoutScreen(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	screen := moveScreenID(ada, moveField("labels", false))
	with := strings.Replace(graph, `"id":"42"`, `"transitionScreen":{"ruleKey":"system:transition-screen","parameters":{"screenId":"`+screen+`"}},"id":"42"`, 1)
	id := ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Screened",`+with+`}]}`).at("workflows", 0, "id").(string)
	saved := ada.want(200, "PUT", draftPath(id), draftBody(`"baseVersion":1`, []string{toDo, done}, []string{ship}))
	ada.want(204, "POST", draftPath(id)+"/publish", seenRevision(saved))
	got := ada.want(200, "POST", flows, `{"workflowIds":["`+id+`"]}`)
	equal(t, "screen", got.at("workflows", 0, "transitions", 1, "transitionScreen"), nil)
}
