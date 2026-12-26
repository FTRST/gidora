package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestCreateInSprint(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	p := mei.planner()
	first, next := p.create("First"), p.create("Next")
	p.start(first)
	body := func(id string) string {
		return strings.Replace(newIssueBody("Scheduled"), `"summary"`, `"sprint":`+id+`,"summary"`, 1)
	}

	noam.want(404, "POST", issuePath, body(first))
	for _, bad := range []string{"0", "-1", "null", "1.5", `"1"`, `{"id":1}`} {
		equal(t, "bad sprint", mei.want(400, "POST", issuePath, body(bad)).at("errors", "sprint"), "Choose a sprint by ID.")
	}
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	shop := ada.want(200, "GET", boardPath+"?projectKeyOrId=SHOP", "").at("values", 0, "id")
	other := ada.want(201, "POST", sprintPath, fmt.Sprintf(`{"name":"Private","originBoardId":%v}`, shop)).at("id")
	missing := mei.want(404, "POST", issuePath, body("999999"))
	hidden := mei.want(404, "POST", issuePath, body(fmt.Sprint(other)))
	equal(t, "hidden sprint", hidden.at("errorMessages", 0), missing.at("errorMessages", 0))
	ada.want(404, "POST", issuePath, body(fmt.Sprint(other)))

	mei.want(201, "POST", issuePath, body(first))
	mei.want(201, "POST", issuePath, body(next))
	equal(t, "active", p.keys(p.cards), "DEMO-1")
	equal(t, "planned", p.keys(inSprint(next)), "DEMO-2")
	equal(t, "backlog", p.keys(p.backlog), "")
	mei.want(400, "PUT", issuePath+"/DEMO-1", `{"fields":{"sprint":`+next+`}}`)
	mei.want(200, "POST", sprintPath+"/"+first, `{"state":"closed"}`)
	equal(t, "closed", mei.want(400, "POST", issuePath, body(first)).at("errors", "sprint"), "A closed sprint can't take issues.")
	if _, err := s.db.Exec(t.Context(), "DELETE FROM permission_grants WHERE permission = $1", "SCHEDULE_ISSUES"); err != nil {
		t.Fatal(err)
	}
	mei.want(403, "POST", issuePath, body(next))
	equal(t, "ordinary creation", mei.want(201, "POST", issuePath, newIssueBody("Later")).at("key"), "DEMO-3")
}
