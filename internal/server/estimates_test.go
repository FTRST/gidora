package server

import (
	"fmt"
	"strings"
	"testing"
)

const (
	estimationPath   = "/rest/gidora/1/project/DEMO/estimation"
	backlogEstimates = "/rest/gidora/1/project/DEMO/backlog-estimates"
)

// useEstimates creates a number field and chooses it for the project.
func useEstimates(ada *client) (field string) {
	ada.site.t.Helper()
	field = addField(ada, "float")
	ada.want(204, "PUT", estimationPath, `{"fieldId":"`+field+`"}`)
	return field
}

func (p planner) estimate(issue string) string {
	return fmt.Sprintf("/rest/agile/1.0/issue/%s/estimation?boardId=%v", issue, p.id)
}

func (p planner) setEstimate(issue, value string) {
	p.site.t.Helper()
	p.want(200, "PUT", p.estimate(issue), `{"value":"`+value+`"}`)
}

// wantSum checks a sum and how many issues it lacks. An empty sum stands for a
// list without issues.
func wantSum(t *testing.T, c *client, path, list, sum string, missing int) {
	t.Helper()
	got := c.want(200, "GET", path, "").at("estimates", "sums").(map[string]any)[list]
	if sum == "" {
		equal(t, path+" "+list, got, nil)
		return
	}
	entry, _ := got.(map[string]any)
	equal(t, path+" "+list+" sum", entry["sum"], any(sum))
	equal(t, path+" "+list+" missing", entry["missing"], any(float64(missing)))
}

func TestEstimateAccess(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	mei.issues(1)
	p := mei.planner()
	field := useEstimates(ada)
	one := p.estimate("DEMO-1")
	requests := []struct {
		method, path, body string
		viewer             int
	}{
		{"GET", estimationPath, "", 200},
		{"PUT", estimationPath, `{"fieldId":null}`, 403},
		{"GET", backlogEstimates, "", 200},
		{"GET", one, "", 200},
		{"PUT", one, `{"value":"3"}`, 403},
	}
	for _, r := range requests {
		s.anonymous().want(401, r.method, r.path, r.body)
		hidden := noam.want(404, r.method, r.path, r.body)
		path := strings.Replace(r.path, "project/DEMO", "project/NONE", 1)
		path = strings.Replace(path, fmt.Sprintf("boardId=%v", p.id), "boardId=0", 1)
		missing := mei.want(404, r.method, path, r.body)
		equal(t, r.method+" "+r.path, hidden.at("errorMessages", 0), missing.at("errorMessages", 0))
	}
	mei.want(403, "PUT", estimationPath, `{"fieldId":null}`)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+s.mei+"?role=Viewer", "")
	for _, r := range requests {
		mei.want(r.viewer, r.method, r.path, r.body)
	}
	equal(t, "still chosen", mei.want(200, "GET", estimationPath, "").at("fieldId"), field)
	equal(t, "still empty", mei.want(200, "GET", one, "").at("value"), nil)
}

func TestEstimationSetting(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	p := mei.planner()
	config := func() reply { return mei.want(200, "GET", p.board+"/configuration", "") }
	start := mei.want(200, "GET", estimationPath, "")
	equal(t, "off", start.at("fieldId"), nil)
	equal(t, "no fields", len(start.at("fields").([]any)), 0)
	equal(t, "Kanban, off", config().at("estimation"), nil)
	equal(t, "no sums on the board", mei.want(200, "GET", limitsPath, "").at("estimates"), nil)
	equal(t, "no sums on the backlog", mei.want(200, "GET", backlogEstimates, "").at("estimates"), nil)

	text, field := addField(ada, "textfield"), addField(ada, "float")
	for _, bad := range []string{`{}`, `{"fieldId":1}`, `{"fieldId":""}`, `{"fieldId":"summary"}`, `{"fieldId":"` + text + `"}`, `{"fieldId":"customfield_99999"}`} {
		if ada.want(400, "PUT", estimationPath, bad).at("errors", "fieldId") == nil {
			t.Errorf("no error for %s", bad)
		}
	}
	ada.want(204, "PUT", estimationPath, `{"fieldId":"`+field+`"}`)
	got := mei.want(200, "GET", estimationPath, "")
	equal(t, "chosen", got.at("fieldId"), field)
	equal(t, "only number fields", got.texts(got.at("fields"), "id"), field)
	equal(t, "type", config().at("estimation", "type"), "field")
	equal(t, "field", config().at("estimation", "field", "fieldId"), field)
	equal(t, "name", config().at("estimation", "field", "displayName"), "Extra")

	ada.want(204, "PUT", estimationPath, `{"fieldId":null}`)
	p.create("One")
	equal(t, "with sprints, off", config().at("estimation", "type"), "none")
}

func TestEstimateOfAnIssue(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.issues(1)
	p := mei.planner()
	one := p.estimate("DEMO-1")
	mei.want(400, "GET", one, "")
	mei.want(400, "PUT", one, `{"value":"1"}`)
	field := useEstimates(ada)
	for _, query := range []string{"", "?boardId=", "?boardId=x"} {
		mei.want(400, "GET", "/rest/agile/1.0/issue/DEMO-1/estimation"+query, "")
	}
	empty := mei.want(200, "GET", one, "")
	equal(t, "field", empty.at("fieldId"), field)
	equal(t, "none", empty.at("value"), nil)

	equal(t, "saved", mei.want(200, "PUT", p.estimate("demo-1"), `{"value":"8.0"}`).at("value"), "8")
	equal(t, "on the issue", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", field), float64(8))
	change := mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "").at("values", 0, "items", 0).(map[string]any)
	equal(t, "history", change["fieldId"], any(field))
	equal(t, "to", change["toString"], any("8"))

	for _, bad := range []string{`{}`, `{"value":8}`, `{"value":"many"}`, `{"value":"1 2"}`, `{"value":"[]"}`, `{"value":"[8]"}`, `{"value":"-"}`,
		`{"value":"null"}`, `{"value":"08"}`, `{"value":"1,5"}`, `{"value":"1e400"}`, `{"value":"1234567890123456"}`} {
		mei.want(400, "PUT", one, bad)
	}
	equal(t, "unchanged", mei.want(200, "GET", one, "").at("value"), "8")
	equal(t, "negative", mei.want(200, "PUT", one, `{"value":" -0.25 "}`).at("value"), "-0.25")
	equal(t, "cleared", mei.want(200, "PUT", one, `{"value":""}`).at("value"), nil)
	p.setEstimate("DEMO-1", "0")
	equal(t, "cleared with null", mei.want(200, "PUT", one, `{"value":null}`).at("value"), nil)

	// Ada can see an issue of another project, but it isn't on this board.
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	ada.want(201, "POST", issuePath, strings.Replace(newIssueBody("Other"), "DEMO", "SHOP", 1))
	missing := ada.want(404, "GET", p.estimate("DEMO-99"), "").at("errorMessages", 0)
	equal(t, "other project", ada.want(404, "GET", p.estimate("SHOP-1"), "").at("errorMessages", 0), missing)
	ada.want(404, "PUT", p.estimate("SHOP-1"), `{"value":"1"}`)
}

func TestEstimateFollowsTheForm(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.issues(1)
	p := mei.planner()
	field := useEstimates(ada)
	p.setEstimate("DEMO-1", "5")
	screen := func(edit, required bool) {
		t.Helper()
		version := ada.want(200, "GET", "/rest/gidora/1/screens", "").at("version")
		ada.want(204, "POST", "/rest/gidora/1/screens", fmt.Sprintf(`{"action":"update","version":%v,"id":"1","fields":[{"key":%q,"create":false,"edit":%t,"page":true,"required":%t}]}`,
			version, field, edit, required))
	}
	screen(true, true)
	mei.want(400, "PUT", p.estimate("DEMO-1"), `{"value":""}`)
	p.setEstimate("DEMO-1", "6")
	screen(false, false)
	mei.want(400, "PUT", p.estimate("DEMO-1"), `{"value":"7"}`)
	equal(t, "still readable", mei.want(200, "GET", p.estimate("DEMO-1"), "").at("value"), "6")
}

func TestEstimateSums(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	_, level := secureDemo(ada, `{"name":"Private"}`)
	useEstimates(ada)
	ada.issues(6)
	p := ada.planner()
	// A browser would get 10.600000000000001 or so.
	for issue, value := range map[string]string{"DEMO-1": "12.5", "DEMO-2": "0.1", "DEMO-3": "-2", "DEMO-4": "100"} {
		p.setEstimate(issue, value)
	}
	ada.want(204, "PUT", issuePath+"/DEMO-4", `{"fields":{"security":{"id":"`+level+`"}}}`)
	mei.want(404, "GET", p.estimate("DEMO-4"), "")
	mei.want(404, "PUT", p.estimate("DEMO-4"), `{"value":"1"}`)
	wantSum(t, ada, limitsPath, "0", "110.6", 2)
	wantSum(t, mei, limitsPath, "0", "10.6", 2)
	wantSum(t, mei, limitsPath, "1", "", 0)

	// Without sprints.
	ada.want(204, "POST", fmt.Sprintf("/rest/agile/1.0/backlog/%v/issue", p.id), `{"issues":["DEMO-1","DEMO-4","DEMO-5"]}`)
	wantSum(t, ada, limitsPath, "0", "-1.9", 1)
	wantSum(t, ada, backlogEstimates, "0", "112.5", 1)
	wantSum(t, mei, backlogEstimates, "0", "12.5", 1)

	// The sums follow the columns, also with several statuses in one or none.
	ada.moveIssue("DEMO-2", "2")
	ada.want(204, "PUT", limitsPath, `{"columns":[{"name":"Later","statuses":[]},{"name":"Work","statuses":["1","2"]}]}`)
	wantSum(t, mei, limitsPath, "0", "", 0)
	wantSum(t, mei, limitsPath, "1", "-1.9", 1)
	ada.want(204, "PUT", limitsPath, `{"columns":[{"name":"Work","statuses":["1"]}]}`)
	wantSum(t, mei, limitsPath, "0", "-2", 1)
	ada.want(204, "PUT", limitsPath, `{"columns":[]}`)

	// With sprints.
	now, later := p.create("Now"), p.create("Later")
	p.add(now, "DEMO-1", "DEMO-4", "DEMO-6")
	p.add(later, "DEMO-3")
	wantSum(t, mei, limitsPath, "0", "", 0)
	p.start(now)
	wantSum(t, mei, limitsPath, "0", "12.5", 1)
	wantSum(t, ada, limitsPath, "0", "112.5", 1)
	wantSum(t, mei, backlogEstimates, now, "12.5", 1)
	wantSum(t, ada, backlogEstimates, now, "112.5", 1)
	wantSum(t, mei, backlogEstimates, later, "-2", 0)
	wantSum(t, mei, backlogEstimates, "0", "0.1", 1)

	// Finished issues that the backlog leaves out aren't in its sum.
	ada.moveIssue("DEMO-2", "3")
	wantSum(t, mei, backlogEstimates, "0", "0.1", 1)
	ada.want(204, "PUT", backlogSettings, `{"withoutFinished":true}`)
	wantSum(t, mei, backlogEstimates, "0", "0", 1)
}

func TestEstimateFieldInTheTrash(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.issues(1)
	p := mei.planner()
	field := useEstimates(ada)
	p.setEstimate("DEMO-1", "5")
	off := func() {
		t.Helper()
		equal(t, "setting", mei.want(200, "GET", estimationPath, "").at("fieldId"), nil)
		equal(t, "configuration", mei.want(200, "GET", p.board+"/configuration", "").at("estimation"), nil)
		equal(t, "board", mei.want(200, "GET", limitsPath, "").at("estimates"), nil)
		equal(t, "backlog", mei.want(200, "GET", backlogEstimates, "").at("estimates"), nil)
		mei.want(400, "GET", p.estimate("DEMO-1"), "")
		mei.want(400, "PUT", p.estimate("DEMO-1"), `{"value":"6"}`)
		mei.want(200, "GET", p.cards, "")
	}
	ada.want(200, "POST", fieldPath+"/"+field+"/trash", "")
	off()
	ada.want(400, "PUT", estimationPath, `{"fieldId":"`+field+`"}`)
	ada.want(200, "POST", fieldPath+"/"+field+"/restore", "")
	equal(t, "restored", mei.want(200, "GET", estimationPath, "").at("fieldId"), field)
	wantSum(t, mei, limitsPath, "0", "5", 0)
	ada.want(200, "POST", fieldPath+"/"+field+"/trash", "")
	ada.want(303, "DELETE", fieldPath+"/"+field, "")
	off()
	next := useEstimates(ada)
	p.setEstimate("DEMO-1", "7")
	equal(t, "another field", mei.want(200, "GET", estimationPath, "").at("fieldId"), next)
}
