package server

import (
	"fmt"
	"strings"
	"testing"
)

const dashboardPath = "/rest/api/3/dashboard"
const textGadget = `{"moduleKey":"gidora:text","position":{"column":0,"row":0}}`

func TestDashboardAccess(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	demo := projectNumber(ada, "DEMO")
	s.anonymous().want(401, "GET", dashboardPath, "")
	id := mei.want(200, "POST", dashboardPath, `{"name":"Team"}`).at("id").(string)
	path := dashboardPath + "/" + id
	star := "/rest/gidora/1/dashboard/" + id + "/favourite"
	for _, c := range []*client{ada, noam} {
		c.want(404, "GET", path, "")
		c.want(404, "PUT", star, "")
		c.want(404, "POST", path+"/copy", `{"name":"Mine"}`)
		c.want(404, "POST", path+"/gadget", "{}")
	}
	for _, bad := range []string{`{"name":" "}`, `{"name":"team"}`, `{"name":"X","editPermissions":[{"type":"loggedin"}]}`, `{"name":"X","sharePermissions":[{"type":"global"}]}`} {
		mei.want(400, "POST", dashboardPath, bad)
	}
	share := `{"name":"Team","description":"Notes","sharePermissions":[{"type":"project","project":{"id":"` + demo + `"}}]}`
	noam.want(400, "POST", dashboardPath, share)
	mei.want(200, "PUT", path, share)
	noam.want(404, "GET", path, "")
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Viewer", "")
	noam.want(204, "PUT", star, "")
	equal(t, "reader", noam.want(200, "GET", path, "").at("isWritable"), false)
	equal(t, "private stars", mei.want(200, "GET", path, "").at("popularity"), float64(0))
	noam.want(403, "DELETE", path, "")
	noam.want(403, "PUT", path, share)
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	noam.want(404, "GET", path, "")
	equal(t, "trash", mei.want(200, "GET", path, "").at("sharePermissions", 0, "type"), "project-unknown")
	equal(t, "lost", noam.want(200, "GET", dashboardPath+"?filter=favourite", "").at("total"), float64(0))
	ada.want(200, "POST", projectPath+"/"+demo+"/restore", "")
	equal(t, "restored", noam.want(200, "GET", dashboardPath+"?filter=favourite", "").at("dashboards", 0, "id"), id)
	noam.want(204, "DELETE", star, "")
	equal(t, "search", noam.want(200, "GET", dashboardPath+"/search?dashboardName=Team&projectId="+demo, "").at("values", 0, "id"), id)
	mei.want(204, "DELETE", path, "")
	noam.want(404, "GET", path, "")
}

func TestDashboardGadgets(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	path := dashboardPath + "/" + mei.want(200, "POST", dashboardPath, `{"name":"Public","sharePermissions":[{"type":"loggedin"}]}`).at("id").(string)
	gadgets := path + "/gadget"
	for _, bad := range []string{`{"moduleKey":"other","ignoreUriAndModuleKeyValidation":true}`, `{"moduleKey":"gidora:text","uri":"other"}`, `{"moduleKey":"gidora:text","color":"pink"}`, `{"moduleKey":"gidora:text","position":{"column":3,"row":0}}`} {
		mei.want(400, "POST", gadgets, bad)
	}
	noam.want(403, "POST", gadgets, textGadget)
	first := mei.want(200, "POST", gadgets, textGadget).at("id")
	second := mei.want(200, "POST", gadgets, textGadget).at("id")
	equal(t, "shift", ada.want(200, "GET", gadgets, "").at("gadgets", 1, "id"), first)
	mei.want(204, "PUT", fmt.Sprintf("%s/%.0f", gadgets, first), `{"position":{"column":1,"row":0},"title":"Open"}`)
	props := fmt.Sprintf("%s/items/%.0f/properties", path, first)
	noam.want(403, "PUT", props+"/config", "{}")
	mei.want(400, "PUT", props+"/config", `"`+strings.Repeat("a", 32768)+`"`)
	mei.want(201, "PUT", props+"/config", "{}")
	mei.want(200, "PUT", props+"/config", `{"filterId":"99999"}`)
	equal(t, "key", noam.want(200, "GET", props, "").at("keys", 0, "key"), "config")
	equal(t, "only supplied data", len(noam.want(200, "GET", props+"/config", "").at("value").(map[string]any)), 1)
	copyPath := dashboardPath + "/" + noam.want(200, "POST", path+"/copy", `{"name":"Mine"}`).at("id").(string)
	mei.want(404, "GET", copyPath, "")
	copied := noam.want(200, "GET", copyPath+"/gadget", "").at("gadgets", 1, "id")
	noam.want(404, "GET", fmt.Sprintf("%s/items/%.0f/properties", copyPath, first), "")
	mei.want(204, "DELETE", props+"/config", "")
	mei.want(204, "DELETE", fmt.Sprintf("%s/%.0f", gadgets, second), "")
	mei.want(204, "DELETE", fmt.Sprintf("%s/%.0f", gadgets, first), "")
	mei.want(404, "GET", props, "")
	equal(t, "copy", noam.want(200, "GET", fmt.Sprintf("%s/items/%.0f/properties/config", copyPath, copied), "").at("value", "filterId"), "99999")
}

func TestDashboardBulk(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	id := mei.want(200, "POST", dashboardPath, `{"name":"One","description":"Hidden"}`).at("id").(string)
	path := dashboardPath + "/" + id
	bulk := dashboardPath + "/bulk/edit"
	give := `{"action":"changeOwner","entityIds":[` + id + `],"changeOwnerDetails":{"newOwner":"` + s.ada + `","autofixName":false}}`
	ada.want(404, "PUT", bulk, give)
	grant := `{"action":"addPermission","entityIds":[` + id + `],"permissionDetails":{"sharePermissions":[{"type":"loggedin"}],"editPermissions":[]}}`
	mei.want(404, "PUT", bulk, strings.Replace(grant, "]", ",999999]", 1))
	noam.want(404, "GET", path, "")
	mei.want(200, "PUT", bulk, grant)
	noam.want(403, "PUT", bulk, grant)
	noam.want(200, "GET", path, "")
	if _, err := s.db.Exec(t.Context(), "UPDATE users SET active = false WHERE account_id = $1", s.mei); err != nil {
		t.Fatal(err)
	}
	noam.want(404, "GET", path, "")
	equal(t, "limited override", ada.want(200, "GET", dashboardPath+"/search?overrideSharePermissions=true", "").at("values", 0, "description"), nil)
	ada.want(200, "PUT", bulk, give)
	equal(t, "new owner", noam.want(200, "GET", path, "").at("owner", "accountId"), s.ada)
	ada.want(200, "PUT", bulk, strings.Replace(grant, "addPermission", "removePermission", 1))
	noam.want(404, "GET", path, "")
}

func TestDashboardLimits(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	id := ada.want(200, "POST", dashboardPath, `{"name":"Full"}`).at("id").(string)
	path := dashboardPath + "/" + id
	if _, err := s.db.Exec(t.Context(), `INSERT INTO dashboards(owner, name) SELECT $1, 'Other ' || n FROM generate_series(1, 499) n`, s.ada); err != nil {
		t.Fatal(err)
	}
	ada.want(400, "POST", dashboardPath, `{"name":"Too many"}`)
	ada.want(400, "POST", path+"/copy", `{"name":"Too many"}`)
	if _, err := s.db.Exec(t.Context(), `INSERT INTO dashboard_gadgets(dashboard_id, module_key, title, color, col, pos)
		SELECT $1::text::bigint, 'gidora:text', 'Notes', 'blue', 0, n FROM generate_series(0, 48) n`, id); err != nil {
		t.Fatal(err)
	}
	g := ada.want(200, "POST", path+"/gadget", textGadget).at("id")
	ada.want(400, "POST", path+"/gadget", textGadget)
	item := fmt.Sprintf("%s/gadget/%.0f", path, g)
	ada.want(204, "PUT", item, `{"position":{"column":0,"row":49}}`)
	ada.want(400, "PUT", item, `{"position":{"column":0,"row":50}}`)
	equal(t, "rollback", ada.want(200, "GET", path+"/gadget", "").at("gadgets", 49, "id"), g)
	props := fmt.Sprintf("%s/items/%.0f/properties/", path, g)
	if _, err := s.db.Exec(t.Context(), `INSERT INTO dashboard_properties(gadget_id, key, value)
		SELECT $1, n::text, '{}'::json FROM generate_series(1, 32) n`, int64(g.(float64))); err != nil {
		t.Fatal(err)
	}
	ada.want(400, "PUT", props+"extra", "{}")
	ada.want(200, "PUT", props+"1", "[1,2]")
	ada.want(204, "DELETE", props+"1", "")
	ada.want(400, "PUT", props+strings.Repeat("x", 256), "{}")
	ada.want(201, "PUT", props+"extra", "true")
	ada.want(400, "GET", dashboardPath+"/search?orderBy=other", "")
	equal(t, "page", len(ada.want(200, "GET", dashboardPath+"?maxResults=200", "").at("dashboards").([]any)), 100)
}

func TestDashboardHiddenShares(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, noamID := newIssueSite(t)
	demo := projectNumber(ada, "DEMO")
	group := ada.want(201, "POST", groupPath, `{"name":"Reviewers"}`).at("groupId").(string)
	details := `{"name":"Review","sharePermissions":[{"type":"project","project":{"id":"` + demo + `"},"role":{"id":2}},{"type":"group","group":{"groupId":"` + group + `"}}]}`
	id := mei.want(200, "POST", dashboardPath, details).at("id").(string)
	path := dashboardPath + "/" + id
	ada.want(201, "POST", groupUsers+group, person(noamID))
	equal(t, "hidden project", len(noam.want(200, "GET", path, "").at("sharePermissions").([]any)), 1)
	equal(t, "hidden project search", noam.want(200, "GET", dashboardPath+"/search?projectId="+demo, "").at("total"), float64(0))
	mei.want(200, "PUT", path, `{"name":"Review","sharePermissions":[{"type":"project","project":{"id":"`+demo+`"},"role":{"id":2}}]}`)
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Viewer", "")
	noam.want(404, "GET", path, "")
	ada.want(204, "PUT", demoMembers+"/"+noamID+"?role=Member", "")
	noam.want(200, "GET", path, "")
	mei.want(400, "PUT", path, `{"name":"Review","sharePermissions":[{"type":"project","project":{"id":"`+demo+`"},"role":{}}]}`)
}
