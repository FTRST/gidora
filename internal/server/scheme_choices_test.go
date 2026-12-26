package server

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/jira"
	"github.com/occupysaas/gidora/internal/jira/jiratest"
)

const chooseScheme = "/rest/gidora/1/permissionscheme/"

func TestChooseScheme(t *testing.T) {
	s, ada, mei, _, _ := newIssueSite(t)
	made := ada.want(201, "POST", schemesPath, `{"name":"Private","permissions":[`+grant("BROWSE_PROJECTS", "user", s.mei)+`]}`)
	id := fmt.Sprint(made.at("id"))
	choose := chooseScheme + id + "/default"
	mei.want(403, "PUT", choose, "")
	ada.want(404, "PUT", chooseScheme+"999/default", "")
	ada.want(204, "PUT", choose, "")
	ada.want(409, "DELETE", schemesPath+"/"+id, "")
	for _, stmt := range []string{"DELETE FROM permission_default", "INSERT INTO permission_default (scheme_id) VALUES (1)"} {
		if _, err := s.db.Exec(t.Context(), stmt); err == nil {
			t.Fatalf("allowed %s", stmt)
		}
	}
	equal(t, "first", ada.want(200, "GET", schemesPath, "").at("permissionSchemes", 0, "name"), "Private")
	equal(t, "unchanged", ada.want(200, "GET", demoScheme, "").at("default"), false)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"NEXT","name":"Next"}`)
	mei.want(200, "GET", "/rest/api/3/project/NEXT", "")
	equal(t, "new", ada.want(200, "GET", "/rest/api/3/project/NEXT/permissionscheme", "").at("name"), "Private")

	// Change the default between import pages. The project keeps its original scheme.
	c, err := jira.New("https://example.org", "ada@example.com", "private")
	if err != nil {
		t.Fatal(err)
	}
	old := http.DefaultTransport
	ada.http.Transport = old
	defer func() { http.DefaultTransport = old }()
	fake := &jiratest.Site{Extended: true}
	c.FileTransport = jiraTransport{fake}
	switched := false
	http.DefaultTransport = jiraTransport{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !switched && r.URL.Query().Get("nextPageToken") == "last" {
			switched = true
			ada.want(204, "PUT", chooseScheme+"1/default", "")
		}
		fake.ServeHTTP(w, r)
	})}
	if err := c.Import(t.Context(), []string{"SHOP"}, "", "", s.db, io.Discard); err != nil {
		t.Fatal(err)
	}
	equal(t, "switched", switched, true)
	equal(t, "import", ada.want(200, "GET", "/rest/api/3/project/SHOP/permissionscheme", "").at("name"), "Private")
}

func TestPeopleFieldGrants(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, outside := newIssueSite(t)
	one, many, other := addField(ada, "userpicker"), addField(ada, "multiuserpicker"), addField(ada, "textfield")
	const path = issuePath + "/DEMO-1"
	const grants = defaultScheme + "/permission"
	const kind = "userCustomField"
	id := ada.want(201, "POST", issuePath, newIssueBody("Review")).at("id").(string)
	ada.want(204, "PUT", demoMembers+"/"+outside, "")
	allow(ada, "2", "BROWSE_PROJECTS", "ASSIGNABLE_USER")
	for _, key := range []string{"BROWSE_PROJECTS", "CREATE_ISSUES", "ASSIGNABLE_USER", "ADMINISTER_PROJECTS"} {
		ada.want(400, "POST", grants, grant(key, kind, one))
	}
	for _, field := range []string{other, "customfield_999", "", "bad"} {
		ada.want(400, "POST", grants, grant("EDIT_ISSUES", kind, field))
	}
	holder := `{"type":"userCustomField","parameter":"` + one + `"}`
	ada.want(400, "POST", securityPath, `{"name":"Restricted","levels":[{"name":"Secret","members":[`+holder+`]}]}`)
	got := ada.want(201, "POST", grants, `{"permission":"EDIT_ISSUES","holder":`+holder+`}`)
	equal(t, "field", got.at("holder", "parameter"), one)
	ada.want(400, "POST", grants, grant("EDIT_ISSUES", kind, strings.TrimPrefix(one, "customfield_")))
	ada.want(400, "POST", grants, `{"permission":"EDIT_ISSUES","holder":{"type":"userCustomField","parameter":"`+one+`","value":"`+many+`"}}`)
	give(ada, "EDIT_ISSUES", kind, many)
	give(ada, "ASSIGN_ISSUES", kind, many)
	commentGrant := give(ada, "ADD_COMMENTS", kind, many)
	edit := fmt.Sprintf(`{"fields":{%q:{"accountId":%q}}}`, one, s.mei)
	mei.want(403, "PUT", path, edit)
	ada.want(204, "PUT", path, edit)
	wantPermission(t, mei, "DEMO-1", id, "EDIT_ISSUES", true)
	// Editing is allowed, but adding yourself cannot authorize an assignment in this save.
	mei.want(403, "PUT", path, fmt.Sprintf(`{"fields":{%q:[{"accountId":%q}],"assignee":{"accountId":%q}}}`, many, s.mei, s.mei))
	wantPermission(t, mei, "DEMO-1", id, "ASSIGN_ISSUES", false)
	mei.want(204, "PUT", path, fmt.Sprintf(`{"fields":{"summary":"Reviewed",%q:null}}`, one))
	wantPermission(t, mei, "DEMO-1", id, "EDIT_ISSUES", false)
	mei.want(403, "PUT", path, edit)
	ada.want(204, "PUT", path, fmt.Sprintf(`{"fields":{%q:[{"accountId":%q},{"accountId":%q}]}}`, many, outside, s.mei))
	wantPermission(t, noam, "DEMO-1", id, "EDIT_ISSUES", true)
	ada.want(204, "DELETE", demoMembers+"/"+outside, "")
	noam.want(404, "PUT", path, edit)
	equal(t, "outside", len(ada.want(200, "GET", demoAccess+outside, "").at("permissions").([]any)), 0)
	wantPermission(t, mei, "DEMO-1", id, "ADD_COMMENTS", true)
	equal(t, "why", reasons(ada.want(200, "GET", demoAccess+s.mei, ""), "ADD_COMMENTS"), kind)
	_, level := secureDemo(ada, `{"name":"Secret","members":[]}`)
	ada.want(204, "PUT", path, `{"fields":{"security":{"id":"`+level+`"}}}`)
	mei.want(404, "GET", path, "")
	mei.want(404, "PUT", path, edit)
	ada.want(204, "PUT", path, `{"fields":{"security":null}}`)
	field := fieldPath + "/" + many
	ada.want(200, "POST", field+"/trash", "")
	wantPermission(t, mei, "DEMO-1", id, "ADD_COMMENTS", false)
	allow(ada, "2", "BROWSE_PROJECTS", "ASSIGNABLE_USER")
	equal(t, "suspended", reasons(ada.want(200, "GET", demoAccess+s.mei, ""), "ADD_COMMENTS"), "")
	equal(t, "distinct schemes", ada.want(200, "GET", "/rest/gidora/1/field/"+many+"/usage", "").at("schemes"), 1.0)
	ada.want(400, "POST", grants, grant("DELETE_ISSUES", kind, many))
	ada.want(200, "POST", field+"/restore", "")
	wantPermission(t, mei, "DEMO-1", id, "ADD_COMMENTS", true)
	ada.want(200, "POST", field+"/trash", "")
	ada.want(303, "DELETE", field, "")
	ada.want(404, "GET", commentGrant, "")
	equal(t, "gone", reasons(ada.want(200, "GET", demoAccess+s.mei, ""), "ADD_COMMENTS"), "")
}
