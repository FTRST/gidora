package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestBoardColumns(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	const path = "/rest/gidora/1/project/DEMO/board-columns"
	config := fmt.Sprintf("%s/%v/configuration", boardPath, mei.want(200, "GET", boardPath, "").at("values", 0, "id"))
	const columns = `{"columns":[{"name":" Finished ","statuses":["3"]},{"name":"Open","statuses":["2","1"]},{"name":"Later","statuses":[]}]}`

	s.anonymous().want(401, "GET", path, "")
	noam.want(404, "GET", path, "")
	noam.want(404, "PUT", path, columns)
	mei.want(403, "PUT", path, columns)
	before := mei.want(200, "GET", strings.Replace(path, "DEMO", "demo", 1), "")
	equal(t, "automatic", before.at("automatic"), true)
	equal(t, "one per status", before.texts(before.at("columns"), "name"), "To Do, In Progress, Done")

	for _, bad := range []string{
		`{"columns":[{"name":" ","statuses":[]}]}`,
		`{"columns":[{"name":"` + strings.Repeat("é", 61) + `","statuses":[]}]}`,
		`{"columns":[{"name":"a\u0000","statuses":[]}]}`,
		`{"columns":[{"name":"One","statuses":[]},{"name":"one","statuses":[]}]}`,
		`{"columns":[{"name":"One","statuses":["1"]},{"name":"Two","statuses":["1"]}]}`,
		`{"columns":[{"name":"One","statuses":["99"]}]}`,
		`{"columns":[{"name":"One","statuses":["01"]}]}`,
	} {
		ada.want(400, "PUT", path, bad)
	}

	ada.want(204, "PUT", path, columns)
	after := mei.want(200, "GET", path, "")
	equal(t, "chosen", after.at("automatic"), false)
	equal(t, "trimmed, in order", after.texts(after.at("columns"), "name"), "Finished, Open, Later")
	board := mei.want(200, "GET", config, "")
	equal(t, "board", board.texts(board.at("columnConfig", "columns"), "name"), "Finished, Open, Later")
	equal(t, "workflow order", board.texts(board.at("columnConfig", "columns", 1, "statuses"), "id"), "1, 2")
	equal(t, "empty", len(board.at("columnConfig", "columns", 2, "statuses").([]any)), 0)

	// A status that leaves the workflow leaves its column too.
	id := ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Two",`+graph+`}]}`).at("workflows", 0, "id").(string)
	ada.want(204, "PUT", projectFlow, `{"workflowId":"`+id+`","statusMappings":[{"oldStatusReference":"2","newStatusReference":"1"}]}`)
	board = mei.want(200, "GET", config, "")
	equal(t, "left", board.texts(board.at("columnConfig", "columns", 1, "statuses"), "id"), "1")
	ada.want(400, "PUT", path, columns)

	ada.want(204, "PUT", path, `{"columns":[]}`)
	again := mei.want(200, "GET", path, "")
	equal(t, "automatic again", again.at("automatic"), true)
	equal(t, "follows the workflow", again.texts(again.at("columns"), "name"), "Done, To Do")
}
