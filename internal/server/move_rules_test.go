package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const whyNot = "/rest/gidora/1/issue/%s/unavailable-moves"

func moveRule(parameters string) string {
	return `{"ruleKey":"system:restrict-issue-transition","parameters":{` + parameters + `}}`
}

// changeRules gives the move of a workflow from useShipping other conditions.
func changeRules(ada *client, flow, conditions string) {
	ada.site.t.Helper()
	version := ada.want(200, "POST", flows, `{"workflowIds":["`+flow+`"]}`).at("workflows", 0, "version", "versionNumber")
	ada.want(200, "POST", flows+"/update", fmt.Sprintf(`{"workflows":[{"id":%q,"version":{"versionNumber":%v},%s}]}`, flow, version,
		strings.Replace(graph, `"id":"42"`, `"conditions":`+conditions+`,"id":"42"`, 1)))
}

// wantNeeds checks what is said about the move that c can't make.
func wantNeeds(t *testing.T, c *client, issue, needs string) {
	t.Helper()
	got := c.want(200, "GET", fmt.Sprintf(whyNot, issue), "")
	if needs == "" {
		equal(t, issue+" unavailable", len(got.at("moves").([]any)), 0)
		return
	}
	equal(t, issue+" move", got.at("moves", 0, "id"), "42")
	equal(t, issue+" status", got.at("moves", 0, "to", "id"), "3")
	data, err := json.Marshal(got.at("moves", 0, "needs"))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, issue+" needs", string(data), needs)
}

func newGroup(ada *client, name string, people ...string) string {
	ada.site.t.Helper()
	id := ada.want(201, "POST", groupPath, `{"name":"`+name+`"}`).at("groupId").(string)
	for _, p := range people {
		ada.want(201, "POST", groupUsers+id, person(p))
	}
	return id
}

func TestMoveRules(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	ada.want(204, "PUT", demoMembers+"/"+noamID, "")
	next := 0
	// check adds an issue by Ada, assigned to nobody, and tries the move as each person.
	check := func(who string, adaCan, meiCan, noamCan bool) {
		t.Helper()
		for n, c := range []*client{ada, mei, noam} {
			next++
			ada.want(201, "POST", issuePath, newIssueBody("One"))
			t.Log(who, n)
			wantMove(t, c, fmt.Sprint("DEMO-", next), []bool{adaCan, meiCan, noamCan}[n])
		}
	}
	group := newGroup(ada, "Releases", noamID)
	flow := useShipping(ada, "Rules", `"accountIds":"`+s.mei+`"`)
	check("one person", false, true, false)
	changeRules(ada, flow, fmt.Sprintf(restricted, `"groupIds":"`+group+`"`))
	check("a group", false, false, true)

	// A permission of the project, and one that only the reporter has.
	changeRules(ada, flow, fmt.Sprintf(restricted, `"permissionKeys":"DELETE_ALL_COMMENTS"`))
	check("a permission", true, false, false)
	give(ada, "DELETE_ALL_COMMENTS", "group", group)
	check("a permission through a group", true, false, true)
	give(ada, "MANAGE_WATCHERS", "assignee", "")
	changeRules(ada, flow, fmt.Sprintf(restricted, `"permissionKeys":"MANAGE_WATCHERS"`))
	next++
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	issue := fmt.Sprint("DEMO-", next)
	wantMove(t, mei, issue, false)
	ada.want(204, "PUT", issuePath+"/"+issue+"/assignee", person(s.mei))
	wantMove(t, mei, issue, true)

	member, inGroup, named := moveRule(`"roleIds":"2"`), moveRule(`"groupIds":"`+group+`"`), moveRule(`"accountIds":"`+s.mei+`"`)
	changeRules(ada, flow, `{"operation":"ALL","conditions":[`+member+`,`+inGroup+`]}`)
	check("all", false, false, true)
	changeRules(ada, flow, `{"operation":"ANY","conditions":[`+named+`,`+inGroup+`]}`)
	check("any", false, true, true)
	changeRules(ada, flow, `{"operation":"ALL","conditions":[`+member+`],"conditionGroups":[{"operation":"ANY","conditions":[`+named+`,`+moveRule(`"accountIds":"allow-reporter"`)+`]}]}`)
	check("nested", false, true, false)
	// Under ALL one name of a rule is still enough.
	changeRules(ada, flow, `{"operation":"ALL","conditions":[`+moveRule(`"roleIds":"2","accountIds":"allow-reporter"`)+`]}`)
	check("one rule", true, true, true)

	// Someone who is deactivated can stay in a rule but gets nowhere.
	changeRules(ada, flow, fmt.Sprintf(restricted, `"accountIds":"`+s.mei+`,allow-reporter"`))
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"active":false}`)
	mei.want(401, "POST", issuePath+"/DEMO-1/transitions", moveTo("42"))
	changeRules(ada, flow, fmt.Sprintf(restricted, `"accountIds":"`+s.mei+`"`))
}

func TestStoredRulesThatAreUnknown(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	flow := useShipping(ada, "Rules", `"accountIds":"allow-reporter"`)
	for _, conditions := range []string{
		`{}`,
		`{"operation":"ANY","conditions":[{"ruleKey":"system:other","parameters":{"accountIds":"allow-reporter"}}]}`,
		`{"operation":"any","conditions":[` + moveRule(`"accountIds":"allow-reporter"`) + `]}`,
		`{"operation":"ANY","conditions":[` + moveRule(`"roleIds":"999"`) + `]}`,
	} {
		if _, err := s.db.Exec(t.Context(), "UPDATE workflows SET transitions = jsonb_set(transitions, '{1,conditions}', $1) WHERE id::text = $2", conditions, flow); err != nil {
			t.Fatal(err)
		}
		wantMove(t, ada, "DEMO-1", false)
		wantNeeds(t, ada, "DEMO-1", `[{"anyOf":[{"type":"other"}]}]`)
	}
}

func TestSaveMoveRules(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	const create = flows + "/create"
	group := newGroup(ada, "Releases")
	nested := `{"operation":"ALL","conditions":[` + moveRule(`"groupIds":"`+group+`"`) + `],"conditionGroups":[{"operation":"ANY","conditions":[` +
		moveRule(`"accountIds":"`+s.mei+`"`) + `,` + moveRule(`"permissionKeys":"EDIT_ISSUES"`) + `]}]}`
	id := ada.want(200, "POST", create, shipping("Rules", nested)).at("workflows", 0, "id").(string)
	saved := ada.want(200, "POST", flows, `{"workflowIds":["`+id+`"]}`).at("workflows", 0, "transitions", 1, "conditions")
	data, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	rule := func(parameters string) string {
		return `{"id":null,"parameters":{` + parameters + `},"ruleKey":"system:restrict-issue-transition"}`
	}
	equal(t, "saved", string(data), `{"conditionGroups":[{"conditionGroups":[],"conditions":[`+rule(`"accountIds":"`+s.mei+`"`)+`,`+rule(`"permissionKeys":"EDIT_ISSUES"`)+`],"operation":"ANY"}],"conditions":[`+rule(`"groupIds":"`+group+`"`)+`],"operation":"ALL"}`)
	ada.want(200, "POST", create, shipping("Copy", string(data)))

	for _, bad := range []string{
		fmt.Sprintf(restricted, `"groupIds":"00000000-0000-4000-8000-00000000abcd"`),
		fmt.Sprintf(restricted, `"groupIds":"Releases"`),
		fmt.Sprintf(restricted, `"accountIds":"`+s.mei+`,nobody"`),
		fmt.Sprintf(restricted, `"permissionKeys":"ADMINISTER"`),
		`{"operation":"ANY","conditions":[` + moveRule(`"roleIds":"2"`) + `],"conditionGroups":[{"operation":"ANY","conditions":[` + moveRule(`"roleIds":"999"`) + `]}]}`,
		`{"operation":"ANY","conditions":[` + moveRule(`"roleIds":"2"`) + `],"conditionGroups":[{"operation":"ANY"}]}`,
		`{"operation":"any","conditions":[` + moveRule(`"roleIds":"2"`) + `]}`,
	} {
		ada.want(400, "POST", create, shipping("Bad", bad))
	}
	// Go's JSON reader would take these for conditions, or drop one of two.
	for _, key := range []string{"Conditions", "CONDITIONS"} {
		body := strings.Replace(shipping("Bad", `null`), `"conditions":null`, `"conditions":null,"`+key+`":`+fmt.Sprintf(restricted, `"roleIds":"2"`), 1)
		ada.want(400, "POST", create, body)
	}
	depth := fmt.Sprintf(restricted, `"roleIds":"2"`)
	for n := range 3 {
		if n < 2 {
			depth = `{"operation":"ALL","conditionGroups":[` + depth + `]}`
			ada.want(200, "POST", create, shipping(fmt.Sprint("Deep ", n), depth))
			continue
		}
		problem := ada.want(400, "POST", create, shipping("Too deep", `{"operation":"ALL","conditionGroups":[`+depth+`]}`))
		equal(t, "says the limit", problem.at("errorMessages", 0), "Conditions of a move: use at most 3 levels of groups.")
	}
}

func TestDeleteGroupThatAMoveNames(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	group, role := newGroup(ada, "Releases"), fmt.Sprint(ada.want(200, "POST", restPath+"/role", `{"name":"Release"}`).at("id"))
	id := ada.want(200, "POST", flows+"/create", shipping("Ship", `{"operation":"ANY","conditions":[`+moveRule(`"accountIds":"allow-assignee"`)+
		`],"conditionGroups":[{"operation":"ALL","conditions":[`+moveRule(`"groupIds":"`+group+`"`)+`,`+moveRule(`"roleIds":"`+role+`"`)+`]}]}`)).at("workflows", 0, "id").(string)
	for kind, path := range map[string]string{"group": groupPath + "?groupId=" + group, "role": restPath + "/role/" + role} {
		equal(t, "names the workflow", ada.want(409, "DELETE", path, "").at("errorMessages", 0), "First remove the "+kind+" from the moves of these workflows: Ship.")
	}
	changeRules(ada, id, "null")
	ada.want(200, "DELETE", groupPath+"?groupId="+group, "")
	ada.want(204, "DELETE", restPath+"/role/"+role, "")

	for n := range 10 {
		group := newGroup(ada, fmt.Sprint("Group ", n))
		saved := make(chan int, 1)
		go func() {
			code, err := ada.send("POST", flows+"/create", shipping(fmt.Sprint("Flow ", n), fmt.Sprintf(restricted, `"groupIds":"`+group+`"`)))
			if err != nil {
				t.Error(err)
			}
			saved <- code
		}()
		deleted, err := ada.send("DELETE", groupPath+"?groupId="+group, "")
		if err != nil {
			t.Error(err)
		}
		if code := <-saved; !(code == 200 && deleted == 409 || code == 400 && deleted == 200) {
			t.Fatalf("saving gave %d and deleting %d", code, deleted)
		}
	}
}

// Someone leaves a group that only the workflow names while their move waits.
func TestLeavingAGroupDuringAMove(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	group := newGroup(ada, "Releases", s.mei)
	useShipping(ada, "Rules", `"groupIds":"`+group+`"`)
	equal(t, "offered", len(mei.want(200, "GET", issuePath+"/DEMO-1/transitions", "").at("transitions").([]any)), 1)
	tx, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), "SELECT FROM groups WHERE id::text = $1 FOR UPDATE", group); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), "DELETE FROM group_members WHERE group_id::text = $1", group); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		status, err := mei.send("POST", issuePath+"/DEMO-1/transitions", moveTo("42"))
		if err != nil {
			t.Error(err)
		}
		done <- status
	}()
	for waiting := false; !waiting; {
		if err := s.db.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	equal(t, "move", <-done, 400)
	equal(t, "status", ada.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "status", "id"), "1")
}

func TestWhyNot(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	group := newGroup(ada, "Releases", noamID)
	flow := useShipping(ada, "Rules", `"roleIds":"3","groupIds":"`+group+`","permissionKeys":"DELETE_ALL_COMMENTS","accountIds":"`+noamID+`,`+s.ada+`,allow-assignee"`)
	const permission = `{"id":"DELETE_ALL_COMMENTS","type":"permission"}`
	wantNeeds(t, mei, "DEMO-1", `[{"anyOf":[{"id":"3","name":"Viewer","type":"projectRole"},{"id":"`+group+`","name":"Releases","type":"group"},`+permission+`,{"type":"assignee"},{"type":"user"}]}]`)
	wantNeeds(t, ada, "DEMO-1", "")

	// Only what is still missing, and nobody's name or ID.
	changeRules(ada, flow, `{"operation":"ALL","conditions":[`+moveRule(`"roleIds":"2"`)+`,`+moveRule(`"accountIds":"`+noamID+`"`)+`,`+moveRule(`"permissionKeys":"DELETE_ALL_COMMENTS"`)+`]}`)
	wantNeeds(t, mei, "DEMO-1", `[{"anyOf":[{"type":"user"}]},{"anyOf":[`+permission+`]}]`)

	// The documented list stays as it is.
	listed := mei.want(200, "GET", issuePath+"/DEMO-1/transitions?includeUnavailableTransitions=true", "")
	equal(t, "documented", len(listed.at("transitions").([]any)), 0)

	// Nothing for someone who can't change the status, or can't see the issue.
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Viewer", "")
	wantNeeds(t, mei, "DEMO-1", "")
	hidden, missing := noam.want(404, "GET", fmt.Sprintf(whyNot, "DEMO-1"), ""), noam.want(404, "GET", fmt.Sprintf(whyNot, "DEMO-9"), "")
	equal(t, "like a missing issue", fmt.Sprint(hidden.body), fmt.Sprint(missing.body))
	s.anonymous().want(401, "GET", fmt.Sprintf(whyNot, "DEMO-1"), "")
}
