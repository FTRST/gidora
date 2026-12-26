package server

import (
	"fmt"
	"testing"
)

const limitsPath = "/rest/gidora/1/project/DEMO/board-columns"

func TestColumnLimits(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	config := mei.planner().board + "/configuration"
	const old = `[{"name":"Work","statuses":["1","2"]}]`
	const limits = `[{"name":"Work","statuses":["1","2"],"min":0,"max":1000000}]`
	save := func(columns, seen string) string {
		return `{"columns":` + columns + `,"seen":{"automatic":false,"columns":` + seen + `}}`
	}
	noam.want(404, "GET", limitsPath, "")
	noam.want(404, "PUT", limitsPath, save(limits, old))
	mei.want(403, "PUT", limitsPath, save(limits, old))
	ada.want(204, "PUT", limitsPath, `{"columns":`+old+`}`)
	for _, bad := range []string{`"min":-1`, `"max":0`, `"min":1000001`, `"max":1000001`, `"min":2,"max":1`, `"min":1.5`, `"max":"2"`} {
		ada.want(400, "PUT", limitsPath, `{"columns":[{"name":"Work","statuses":[],`+bad+`}]}`)
	}
	ada.want(204, "PUT", limitsPath, save(limits, old))
	ada.want(409, "PUT", limitsPath, save(old, old))
	ada.want(409, "PUT", limitsPath, save(old, `[{"name":"Work","statuses":["1","2"],"max":1000000}]`))
	ada.want(409, "PUT", limitsPath, save(old, `[{"name":"Work","statuses":["1","2"],"min":0,"max":2}]`))
	got := mei.want(200, "GET", limitsPath, "")
	equal(t, "zero", got.at("columns", 0, "min"), float64(0))
	board := mei.want(200, "GET", config, "")
	equal(t, "count cards", board.at("columnConfig", "constraintType"), "issueCount")
	equal(t, "minimum", board.at("columnConfig", "columns", 0, "min"), float64(0))
	equal(t, "maximum", board.at("columnConfig", "columns", 0, "max"), float64(1000000))
	mei.issues(1)
	ada.want(204, "PUT", limitsPath, save(old, limits))
	equal(t, "cleared", mei.want(200, "GET", config, "").at("columnConfig", "constraintType"), "none")
	ada.want(204, "PUT", limitsPath, `{"columns":[{"name":"Work","statuses":[],"min":1,"max":1}]}`)
	ada.want(204, "PUT", limitsPath, `{"columns":[]}`)
	equal(t, "automatic", mei.want(200, "GET", limitsPath, "").at("columns", 0, "max"), nil)
}

func TestColumnCounts(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	_, level := secureDemo(ada, `{"name":"Private"}`)
	p := ada.planner()
	ada.issues(4)
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"security":{"id":"`+level+`"}}}`)
	ada.want(204, "PUT", limitsPath, `{"columns":[{"name":"Work","statuses":["1"],"max":1}]}`)
	ada.want(204, "POST", fmt.Sprintf("/rest/agile/1.0/backlog/%v/issue", p.id), `{"issues":["DEMO-4"]}`)
	count := func(c *client, want int) {
		t.Helper()
		got := c.want(200, "GET", limitsPath, "")
		equal(t, "visible on board", got.at("counts", "1"), float64(want))
	}
	count(ada, 3)
	count(mei, 2)
	first := p.create("First")
	p.add(first, "DEMO-1", "DEMO-2")
	p.add(p.create("Later"), "DEMO-3")
	equal(t, "no active sprint", len(mei.want(200, "GET", limitsPath, "").at("counts").(map[string]any)), 0)
	p.start(first)
	count(ada, 2)
	count(mei, 1)
}
