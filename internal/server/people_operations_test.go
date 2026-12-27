package server

import (
	"fmt"
	"testing"
)

func TestPeopleOperations(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, hidden := newIssueSite(t)
	const base = "/rest/api/3/"
	for _, p := range []string{"user/picker", "groupuserpicker"} {
		for _, q := range []string{"Noam", "ada%40", "missing"} {
			out := mei.want(200, "GET", base+p+"?query="+q, "")
			if p == "user/picker" {
				equal(t, q, out.at("total"), float64(0))
			} else {
				equal(t, q, out.at("users", "total"), float64(0))
			}
		}
		noam.want(400, "GET", base+p+"?query=%00", "")
	}
	equal(t, "groups", mei.want(200, "GET", base+"groupuserpicker?query=gidora", "").at("groups", "total"), float64(2))
	equal(t, "alone", len(noam.want(200, "GET", base+"users", "").at().([]any)), 1)
	const multi = base + "user/assignable/multiProjectSearch?projectKeys=DEMO&query="
	noam.want(404, "GET", multi, "")
	equal(t, "beyond limit", len(mei.want(200, "GET", multi+"&startAt=1000", "").at().([]any)), 0)
	equal(t, "private address", mei.want(200, "GET", multi+"Ada", "").at(0, "emailAddress"), nil)
	equal(t, "eligible", mei.want(200, "GET", multi+"Mei", "").at(0, "accountId"), s.mei)
	const perm = base + "user/permission/search?projectKey=DEMO&permissions=BROWSE_PROJECTS,CREATE_ISSUES"
	noam.want(404, "GET", perm, "")
	mei.want(403, "GET", perm, "")
	equal(t, "ineligible", len(ada.want(200, "GET", perm+"&accountId="+hidden, "").at().([]any)), 0)
	equal(t, "grants", ada.want(200, "GET", perm+"&accountId="+s.mei, "").at(0, "accountId"), s.mei)
	const projects = base + "permissions/project"
	for c, n := range map[*client]int{ada: 1, mei: 0, noam: 0} {
		equal(t, "projects", len(c.want(200, "POST", projects, `{"permissions":["BROWSE_PROJECTS","ADMINISTER_PROJECTS"]}`).at("projects").([]any)), n)
	}
	mei.want(400, "POST", projects, `{"permissions":["ADMINISTER"]}`)
	mei.want(201, "POST", issuePath, newIssueBody("Visible"))
	const query = base + "user/search/query?query=is+reporter+of+DEMO"
	equal(t, "reporter", mei.want(200, "GET", query, "").at("values", 0, "accountId"), s.mei)
	noam.want(404, "GET", query, "")
	ada.archive("DEMO-1")
	equal(t, "archived", ada.want(200, "GET", query, "").at("total"), float64(0))
	const zone = base + "mypreferences?key=jira.user.timezone"
	mei.want(400, "PUT", zone, `"Local"`)
	mei.want(204, "PUT", zone, `"Europe/Berlin"`)
	equal(t, "schedule", mei.want(200, "GET", "/rest/gidora/1/email-schedule", "").at("timeZone"), "Europe/Berlin")
	mei.want(204, "DELETE", zone, "")
	equal(t, "UTC", mei.want(200, "GET", zone, "").at(), "UTC")
	const watch = base + "mypreferences?key=autoWatch"
	mei.want(204, "PUT", watch, `"false"`)
	equal(t, "watch", mei.want(200, "GET", "/rest/gidora/1/auto-watch", "").at(), false)
	mei.want(204, "DELETE", watch, "")
	equal(t, "reset", mei.want(200, "GET", watch, "").at(), "true")
	const pref = base + "mypreferences"
	const lang = pref + "?key=jira.user.locale"
	mei.want(400, "PUT", pref+"?key=token", `"bad"`)
	mei.want(400, "PUT", lang, `"zz"`)
	mei.want(204, "PUT", lang, `"he"`)
	equal(t, "language", mei.want(200, "GET", lang, "").at(), "he")
	equal(t, "locale", mei.want(200, "GET", pref+"/locale", "").at("locale"), "he")
	equal(t, "separate", noam.want(200, "GET", pref+"/locale", "").at("locale"), "en")
	mei.want(204, "DELETE", lang, "")
	equal(t, "fallback", mei.want(200, "GET", pref+"/locale", "").at("locale"), "en")
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"active":false}`)
	equal(t, "inactive", ada.want(200, "GET", base+"user/picker?query=Mei", "").at("total"), float64(0))
	equal(t, "inactive assignee", len(ada.want(200, "GET", multi+"Mei", "").at().([]any)), 0)
}

func TestReplaceActors(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	const p = "/rest/api/3/project/DEMO/role"
	const empty = `{"categorisedActors":{}}`
	for c, code := range map[*client]int{mei: 403, noam: 404} {
		c.want(code, "GET", p+"details", "")
		c.want(code, "PUT", p+"/2", empty)
	}
	ada.want(400, "PUT", p+"/1", empty)
	ada.want(400, "PUT", p+"/2", `{"categorisedActors":{"unknown":[]}}`)
	equal(t, "mine", len(ada.want(200, "GET", p+"details?currentMember=true", "").at().([]any)), 1)
	ada.want(404, "PUT", p+"/2", `{"categorisedActors":{"atlassian-user-role-actor":["missing"]}}`)
	equal(t, "unchanged", ada.want(200, "GET", p+"/2", "").at("actors", 0, "actorUser", "accountId"), s.mei)
	equal(t, "group", ada.want(200, "PUT", p+"/2", `{"categorisedActors":{"atlassian-group-role-actor":["gidora-users"]}}`).at("actors", 0, "actorGroup", "name"), "gidora-users")
	equal(t, "empty", len(ada.want(200, "PUT", p+"/2", empty).at("actors").([]any)), 0)
	equal(t, "restored", ada.want(200, "PUT", p+"/2", `{"categorisedActors":{"atlassian-user-role-actor":["`+s.mei+`"]}}`).at("actors", 0, "actorUser", "accountId"), s.mei)
}

func TestSecurityOperations(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	id, l := secureDemo(ada, `{"name":"One"}`)
	one := securityPath + "/" + id
	level := one + "/level/" + l
	for _, c := range []*client{mei, noam} {
		for _, p := range []string{"/search", "/project", "/level", "/" + id + "/members"} {
			c.want(403, "GET", securityPath+p, "")
		}
		for _, p := range []string{one, level, one + "/level", level + "/member", securityPath + "/project", securityPath + "/level/default"} {
			c.want(403, "PUT", p, "{}")
		}
		c.want(403, "DELETE", level, "")
		c.want(403, "DELETE", level+"/member/1", "")
	}
	project := ada.want(200, "GET", securityPath+"/project", "").at("values", 0, "projectId").(string)
	equal(t, "scheme", ada.want(200, "GET", securityPath+"/search?projectId="+project, "").at("values", 0, "name"), "Private")
	ada.want(400, "PUT", one, `{"name":"a\u0000b"}`)
	ada.want(204, "PUT", one, `{"name":"Changed"}`)
	ada.want(409, "PUT", level+"?version=1", `{"name":"Stale"}`)
	ada.want(204, "PUT", level, `{"name":"First"}`)
	ada.want(204, "PUT", level+"/member", `{"members":[{"type":"reporter"}]}`)
	member := ada.want(200, "GET", one+"/members", "").at("values", 0, "id")
	ada.want(204, "DELETE", fmt.Sprintf("%s/member/%.0f", level, member), "")
	ada.want(204, "PUT", one+"/level", `{"levels":[{"name":"Two"}]}`)
	equal(t, "inclusive filters", ada.want(200, "GET", securityPath+"/level?id="+l+"&schemeId="+id, "").at("total"), float64(2))
	ada.want(409, "PUT", saveSecurity, `{"schemeId":`+id+`,"version":1,"name":"Old"}`)
	ada.want(204, "PUT", securityPath+"/level/default", `{"defaultValues":[{"issueSecuritySchemeId":"`+id+`","defaultLevelId":"`+l+`"}]}`)
	equal(t, "default", ada.want(200, "GET", securityPath+"/level?onlyDefault=true", "").at("values", 0, "name"), "First")
	ada.want(400, "PUT", securityPath+"/level/default", `{"defaultValues":[{"issueSecuritySchemeId":"`+id+`","defaultLevelId":null},{"issueSecuritySchemeId":"`+id+`","defaultLevelId":null}]}`)
	ada.want(409, "DELETE", level, "")
	ada.want(201, "POST", issuePath, newIssueBody("Levelled"))
	equal(t, "hidden reporter", mei.want(200, "GET", "/rest/api/3/user/search/query?query=is+reporter+of+DEMO", "").at("total"), float64(0))
	clear := `{"projectId":"` + project + `","schemeId":null`
	ada.want(409, "PUT", securityPath+"/project", clear+"}")
	ada.want(400, "PUT", securityPath+"/project", clear+`,"oldToNewSecurityLevelMappings":[{"oldLevelId":"`+l+`"}]}`)
	mei.want(404, "GET", issuePath+"/DEMO-1", "")
	ada.want(204, "PUT", securityPath+"/project", clear+`,"oldToNewSecurityLevelMappings":[{"oldLevelId":"`+l+`","newLevelId":null}]}`)
	ada.want(204, "PUT", securityPath+"/level/default", `{"defaultValues":[{"issueSecuritySchemeId":"`+id+`","defaultLevelId":null}]}`)
	mei.want(200, "GET", issuePath+"/DEMO-1", "")
	ada.want(204, "DELETE", level, "")
}

func TestSecurityLevelReplacement(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	id, l := secureDemo(ada, `{"name":"Private","isDefault":true},{"name":"Team","members":[{"type":"projectRole","parameter":"2"}]}`)
	ada.want(201, "POST", issuePath, newIssueBody("Replacement"))
	one := securityPath + "/" + id
	other := ada.want(200, "GET", one, "").at("levels", 1, "id").(string)
	path := one + "/level/" + l
	ada.want(400, "PUT", securityPath+"/level/default", `{"defaultValues":[{"issueSecuritySchemeId":"`+id+`"}]}`)
	ada.want(204, "PUT", securityPath+"/level/default", `{"defaultValues":[{"issueSecuritySchemeId":"`+id+`","defaultLevelId":"`+other+`"}]}`)
	ada.want(409, "DELETE", path, "")
	ada.want(400, "DELETE", path+"?replaceWith="+l, "")
	mei.want(404, "GET", issuePath+"/DEMO-1", "")
	ada.want(204, "DELETE", path+"?replaceWith="+other, "")
	equal(t, "replacement", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "security", "id"), other)
	equal(t, "history", ada.want(200, "GET", issuePath+"/DEMO-1/changelog", "").at("values", 0, "items", 0, "field"), "security")
}
