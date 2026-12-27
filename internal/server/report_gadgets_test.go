package server

import (
	"fmt"
	"testing"
)

func TestReportGadgets(t *testing.T) {
	t.Parallel()
	s, _, mei, noam, _ := newIssueSite(t)
	id := mei.want(200, "POST", dashboardPath, `{"name":"Reports","sharePermissions":[{"type":"loggedin"}]}`).at("id").(string)
	path := dashboardPath + "/" + id
	board := mei.want(200, "GET", boardPath+"?projectKeyOrId=DEMO", "").at("values", 0, "id")
	for _, key := range []string{"status-history", "velocity", "created-finished", "sprint-burndown"} {
		body := `{"moduleKey":"gidora:` + key + `"}`
		noam.want(403, "POST", path+"/gadget", body)
		mei.want(200, "POST", path+"/gadget", body)
	}
	mei.want(400, "POST", path+"/gadget", `{"moduleKey":"gidora:unknown-report"}`)
	g := noam.want(200, "GET", path+"/gadget?moduleKey=gidora:status-history", "")
	equal(t, "title", g.at("gadgets", 0, "title"), "Issues by status")
	config := fmt.Sprintf("%s/items/%.0f/properties/config", path, g.at("gadgets", 0, "id"))
	mei.want(201, "PUT", config, fmt.Sprintf(`{"boardId":%.0f}`, board))
	noam.want(403, "PUT", config, "{}")
	equal(t, "no source name", len(noam.want(200, "GET", config, "").at("value").(map[string]any)), 1)
	noam.want(404, "GET", fmt.Sprintf("%s/%.0f", boardPath, board), "")
	history := s.lastDays(historyPath, 30)
	mei.want(200, "GET", history, "")
	noam.want(404, "GET", history, "")
}
