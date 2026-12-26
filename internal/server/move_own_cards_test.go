package server

import (
	"slices"
	"testing"
)

func TestMoveOwnCards(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	_, level := secureDemo(ada, `{"name":"Private"}`)
	create := func(c *client) string {
		return c.want(201, "POST", issuePath, newIssueBody("Card")).at("id").(string)
	}
	reported, assigned, both := create(mei), create(ada), create(mei)
	ada.issues(1)
	mei.issues(2)
	for _, key := range []string{"DEMO-2", "DEMO-3"} {
		ada.want(204, "PUT", issuePath+"/"+key+"/assignee", `{"accountId":"`+s.mei+`"}`)
	}
	ada.want(204, "PUT", issuePath+"/DEMO-5", `{"fields":{"security":{"id":"`+level+`"}}}`)
	p := ada.planner()
	ada.want(204, "POST", backlogPath(t, ada), `{"issues":["DEMO-6"]}`)
	noam.want(404, "GET", limitsPath, "")
	allow(ada, "2", "BROWSE_PROJECTS", "ASSIGNABLE_USER")
	check := func(want ...string) {
		t.Helper()
		got := mei.want(200, "GET", limitsPath, "").at("transitionIssueIds")
		if len(want) == 0 {
			equal(t, "no grants", got, nil)
			return
		}
		var ids []string
		for _, id := range got.([]any) {
			ids = append(ids, id.(string))
		}
		slices.Sort(ids)
		slices.Sort(want)
		if !slices.Equal(ids, want) {
			t.Errorf("transitionIssueIds = %v, want %v", ids, want)
		}
	}
	check()
	give(ada, "TRANSITION_ISSUES", "reporter", "")
	check(reported, both)
	give(ada, "TRANSITION_ISSUES", "assignee", "")
	check(reported, assigned, both)
	equal(t, "count once", mei.want(200, "GET", limitsPath, "").at("counts", "1"), 4.0)
	const transitions = issuePath + "/DEMO-2/transitions"
	mei.want(400, "POST", transitions, moveTo("bad"))
	move := mei.want(200, "GET", transitions, "").at("transitions", 0, "id").(string)
	mei.want(204, "POST", transitions, moveTo(move))
	mei.want(403, "PUT", "/rest/agile/1.0/issue/rank", `{"issues":["DEMO-2"],"rankBeforeIssue":"DEMO-1"}`)
	mei.want(403, "POST", issuePath+"/DEMO-4/transitions", moveTo("2"))
	ada.want(204, "PUT", issuePath+"/DEMO-2/assignee", `{"accountId":null}`)
	check(reported, both)
	mei.want(403, "POST", transitions, moveTo("3"))

	first := p.create("First")
	p.add(first, "DEMO-3", "DEMO-5")
	p.add(p.create("Later"), "DEMO-1")
	check()
	p.start(first)
	check(both)
	give(ada, "TRANSITION_ISSUES", "user", s.mei)
	equal(t, "project grant", mei.want(200, "GET", limitsPath, "").at("transitionIssueIds"), nil)
	equal(t, "administrator", ada.want(200, "GET", limitsPath, "").at("transitionIssueIds"), nil)
}
