package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const restricted = `{"operation":"ANY","conditions":[{"ruleKey":"system:restrict-issue-transition","parameters":{%s}}]}`

// shipping is a workflow whose move from To Do to Done has these conditions.
func shipping(name, conditions string) string {
	return `{"workflows":[{"name":"` + name + `",` + strings.Replace(graph, `"id":"42"`, `"conditions":`+conditions+`,"id":"42"`, 1) + `}]}`
}

// useShipping gives DEMO such a workflow with these parameters and returns its ID.
func useShipping(ada *client, name, parameters string) string {
	id := ada.want(200, "POST", flows+"/create", shipping(name, fmt.Sprintf(restricted, parameters))).at("workflows", 0, "id").(string)
	ada.want(204, "PUT", projectFlow, `{"workflowId":"`+id+`"}`)
	return id
}

// wantMove checks that the moves on offer and the answer to making one agree.
func wantMove(t *testing.T, c *client, issue string, allowed bool) {
	t.Helper()
	path := issuePath + "/" + issue + "/transitions"
	got := c.want(200, "GET", path+"?includeUnavailableTransitions=true", "")
	equal(t, issue+" offered", len(got.at("transitions").([]any)) == 1, allowed)
	if !allowed {
		refused := c.want(400, "POST", path, moveTo("42"))
		missing := c.want(400, "POST", path, moveTo("77"))
		equal(t, issue+" refused like a missing move", refused.at("errors", "transition"), missing.at("errors", "transition"))
		return
	}
	equal(t, issue+" conditional", got.at("transitions", 0, "isConditional"), true)
	c.want(204, "POST", path, moveTo("42"))
}

func TestMoveConditions(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	ada.want(204, "PUT", demoMembers+"/"+noamID, "")
	for _, c := range []*client{ada, ada, ada, mei, ada} {
		c.want(201, "POST", issuePath, newIssueBody("One"))
	}
	useShipping(ada, "People", `"accountIds":"allow-assignee,allow-reporter"`)

	// Being an administrator of the project and the server makes no difference.
	wantMove(t, ada, "DEMO-4", false)
	wantMove(t, noam, "DEMO-4", false)
	wantMove(t, mei, "DEMO-4", true)
	wantMove(t, ada, "DEMO-1", true)
	wantMove(t, mei, "DEMO-2", false)
	ada.want(204, "PUT", issuePath+"/DEMO-2/assignee", `{"accountId":"`+s.mei+`"}`)
	wantMove(t, noam, "DEMO-2", false)
	wantMove(t, mei, "DEMO-2", true)

	// The permission is needed as well.
	ada.want(204, "PUT", issuePath+"/DEMO-3/assignee", `{"accountId":"`+s.mei+`"}`)
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Viewer", "")
	const third = issuePath + "/DEMO-3/transitions"
	equal(t, "without permission", len(mei.want(200, "GET", third, "").at("transitions").([]any)), 0)
	mei.want(403, "POST", third, moveTo("42"))

	// Someone outside learns nothing.
	ada.want(204, "DELETE", demoMembers+"/"+noamID, "")
	noam.want(404, "GET", third, "")
	noam.want(404, "POST", third, moveTo("42"))
}

func TestMoveConditionRoles(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, noamID := newIssueSite(t)
	for range 3 {
		mei.want(201, "POST", issuePath, newIssueBody("One"))
	}
	role := fmt.Sprint(ada.want(200, "POST", restPath+"/role", `{"name":"Release"}`).at("id"))
	ada.want(200, "PUT", "/rest/gidora/1/role/"+role+"/permissions", `{"version":1,"permissions":["BROWSE_PROJECTS","TRANSITION_ISSUES"]}`)
	flow := useShipping(ada, "Ship, slowly", `"roleIds":"`+role+`"`)
	wantMove(t, ada, "DEMO-1", false)
	wantMove(t, mei, "DEMO-1", false)

	// A role through a group counts, until the person leaves the group.
	group := ada.want(201, "POST", groupPath, `{"name":"Releases"}`).at("groupId").(string)
	ada.want(200, "POST", demoRoles+"/"+role, `{"groupId":["`+group+`"]}`)
	ada.want(201, "POST", groupUsers+group, person(noamID))
	wantMove(t, noam, "DEMO-1", true)
	ada.want(200, "DELETE", groupUsers+group+"&accountId="+noamID, "")
	ada.want(204, "PUT", demoMembers+"/"+noamID, "")
	wantMove(t, noam, "DEMO-2", false)

	// The workflow protects the role, even with a replacement for its members.
	for _, query := range []string{"", "?swap=2"} {
		problem := ada.want(409, "DELETE", restPath+"/role/"+role+query, "")
		equal(t, "names the workflow", problem.at("errorMessages", 0), "First remove the role from the moves of these workflows: Ship, slowly.")
	}

	// Moving issues out of a removed status isn't a move by a person.
	ada.want(200, "POST", flows+"/update", `{"workflows":[{"id":"`+flow+`","version":{"versionNumber":1},"defaultStatusMappings":[{"oldStatusReference":"1","newStatusReference":"3"}],
		"statuses":[{"statusReference":"3"}],"transitions":[{"id":"0","name":"Start","type":"INITIAL","toStatusReference":"3"}]}]}`)
	equal(t, "migrated", mei.want(200, "GET", issuePath+"/DEMO-2", "").at("fields", "status", "id"), "3")
	ada.want(204, "DELETE", restPath+"/role/"+role+"?swap=2", "")
}

func TestSaveConditions(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	const create = flows + "/create"
	valid := fmt.Sprintf(restricted, `"roleIds":"3, 2,2","accountIds":"allow-reporter,allow-assignee","groupIds":""`)
	mei.want(403, "POST", create, shipping("Rules", valid))
	made := ada.want(200, "POST", create, shipping("Rules", valid))
	id := made.at("workflows", 0, "id").(string)
	read := ada.want(200, "POST", flows, `{"workflowIds":["`+id+`"]}`)
	for _, r := range []reply{made, read} {
		rule := r.at("workflows", 0, "transitions", 1, "conditions")
		data, err := json.Marshal(rule)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "saved", string(data), `{"conditionGroups":[],"conditions":[{"id":null,"parameters":{"accountIds":"allow-assignee,allow-reporter","roleIds":"2,3"},"ruleKey":"system:restrict-issue-transition"}],"operation":"ANY"}`)
	}

	// What the server returns can be sent back, such as for a copy.
	moves, err := json.Marshal(read.at("workflows", 0, "transitions"))
	if err != nil {
		t.Fatal(err)
	}
	copied := ada.want(200, "POST", create, `{"workflows":[{"name":"Copy","statuses":[{"statusReference":"3"},{"statusReference":"1"}],"transitions":`+string(moves)+`}]}`)
	equal(t, "copied", copied.at("workflows", 0, "transitions", 1, "conditions", "conditions", 0, "parameters", "roleIds"), "2,3")

	for n, none := range []string{`{}`, `null`, `{"operation":"ALL"}`, `{"operation":"ANY","conditions":[],"conditionGroups":[]}`} {
		plain := ada.want(200, "POST", create, shipping(fmt.Sprint("Plain ", n), none))
		if _, found := plain.at("workflows", 0, "transitions", 1).(map[string]any)["conditions"]; found {
			t.Errorf("%s was saved as a condition", none)
		}
	}

	rule := func(key, parameters string) string {
		return `{"ruleKey":"` + key + `","parameters":{` + parameters + `}}`
	}
	good := rule("system:restrict-issue-transition", `"roleIds":"2"`)
	bad := []string{
		`{"conditions":[` + good + `]}`,
		`{"operation":"NONE","conditions":[` + good + `]}`,
		`{"operation":"ANY","conditions":[` + good + `,` + good + `]}`,
		`{"operation":"ANY","conditions":[` + good + `],"conditionGroups":[{"operation":"ANY","conditions":[` + good + `]}]}`,
		`{"operation":"ANY","conditions":[` + good + `],"extra":true}`,
		`{"operation":"ANY","conditions":[null]}`,
		`{"operation":"ANY","conditions":[` + rule("system:block-in-progress-approval", "") + `]}`,
		`{"operation":"ANY","conditions":[` + rule("system:separation-of-duties", `"roleIds":"2"`) + `]}`,
		`[` + good + `]`,
	}
	for _, parameters := range []string{
		``, `"roleIds":""`, `"roleIds":"Member"`, `"roleIds":"2,"`, `"roleIds":"02"`, `"roleIds":"-2"`, `"roleIds":"999"`, `"roleIds":2`,
		`"accountIds":"allow-everyone"`, `"accountIds":"2"`, `"roleIds":"allow-assignee"`, `"roleIds":"2","groupIds":"x"`,
		`"roleIds":"2","permissionKeys":"ADMINISTER_PROJECTS"`, `"roleIds":"2","denyUserCustomFields":"customfield_10001"`,
	} {
		bad = append(bad, fmt.Sprintf(restricted, parameters))
	}
	for _, conditions := range bad {
		ada.want(400, "POST", create, shipping("Bad", conditions))
	}
	// Creating an issue isn't a move, and only moves have conditions.
	conditions := `"conditions":` + fmt.Sprintf(restricted, `"roleIds":"2"`)
	ada.want(400, "POST", create, `{"workflows":[{"name":"Bad",`+strings.Replace(graph, `"id":"0"`, conditions+`,"id":"0"`, 1)+`}]}`)
	ada.want(400, "POST", create, `{"workflows":[{"name":"Bad",`+conditions+`,`+graph+`}]}`)
}

func TestDeleteRoleWhileNamingIt(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	for n := range 10 {
		role := fmt.Sprint(ada.want(200, "POST", restPath+"/role", fmt.Sprintf(`{"name":"Role %d"}`, n)).at("id"))
		saved := make(chan int, 1)
		go func() {
			code, err := ada.send("POST", flows+"/create", shipping(fmt.Sprint("Flow ", n), fmt.Sprintf(restricted, `"roleIds":"`+role+`"`)))
			if err != nil {
				t.Error(err)
			}
			saved <- code
		}()
		deleted, err := ada.send("DELETE", restPath+"/role/"+role, "")
		if err != nil {
			t.Error(err)
		}
		if code := <-saved; !(code == 200 && deleted == 409 || code == 400 && deleted == 204) {
			t.Fatalf("saving gave %d and deleting %d", code, deleted)
		}
	}
}
