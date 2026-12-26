package server

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func TestMembersOf(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	id := ada.want(201, "POST", groupPath, `{"name":"Day team"}`).at("groupId").(string)
	addField(ada, "userpicker")
	addField(ada, "multiuserpicker")
	mei.want(201, "POST", issuePath, newIssueBody("Assigned"))
	ada.want(201, "POST", issuePath, newIssueBody("Unassigned"))
	ada.want(204, "PUT", watchedIssue, fmt.Sprintf(`{"fields":{"assignee":{"accountId":%q},
 "customfield_10001":{"accountId":%q},"customfield_10002":[{"accountId":%q},{"accountId":%q}]}}`, s.mei, s.mei, s.ada, s.mei))
	check := func(q string, n int) {
		t.Helper()
		equal(t, q, ada.want(200, "POST", countPath, searchBody(q)).at("count"), float64(n))
		equal(t, q, len(ada.want(200, "GET", searchPath+"?jql="+url.QueryEscape(q), "").at("issues").([]any)), n)
	}
	const in = ` IN membersOf("Day team")`
	const out = ` NOT IN membersOf("Day team")`
	check("assignee"+out, 1)
	check("NOT assignee"+in, 1)
	ada.want(201, "POST", groupUsers+id, person(s.mei))
	for _, f := range []string{"assignee", "reporter", "watcher", "cf[10001]", "cf[10002]"} {
		check(f+in, 1)
	}
	check("cf[10002]"+out, 0)
	check("assignee"+out, 0)
	check("reporter"+out, 1)
	check("reporter in membersOf(gidora-users)", 2)
	check("reporter in membersOf(gidora-administrators)", 1)
	got := ada.want(200, "POST", parsePath, `{"queries":["assignee in membersOf('Day team')"]}`)
	equal(t, "function", got.at("queries", 0, "structure", "where", "operand", "function"), "membersOf")
	equal(t, "name", got.at("queries", 0, "structure", "where", "operand", "arguments", 0), "Day team")
	for _, name := range []string{"missing", id, "day team"} {
		msg := ada.want(400, "POST", searchPath, searchBody(fmt.Sprintf("reporter in membersOf(%q)", name))).at("errorMessages", 0)
		if !strings.Contains(msg.(string), "unknown group") {
			t.Fatal(msg)
		}
	}
	ada.want(204, "DELETE", demoMembers+"/"+s.mei, "")
	check("watcher"+in, 0)
	check("reporter"+in, 1)
	s.deactivate(s.mei)
	check("reporter"+in, 0)
	check("reporter in membersOf(gidora-users)", 1)
	ada.want(204, "DELETE", restPath+"/project/DEMO", "")
	check("reporter in membersOf(gidora-users) OR assignee IS EMPTY", 0)
}

func TestMembersOfPrivacy(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	id := ada.want(201, "POST", groupPath, `{"name":"Support"}`).at("groupId").(string)
	ada.want(201, "POST", groupUsers+id, person(s.mei))
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Administrator", "")
	const saved = `{"name":"Team","jql":"reporter in membersOf(Support)"}`
	filter := ada.want(200, "POST", filterPath, saved)
	mei.want(404, "GET", filterPath+"/"+filter.at("id").(string), "")
	want := mei.want(400, "POST", filterPath, saved).at("errors", "jql")
	if !strings.Contains(want.(string), "administrator") {
		t.Fatal(want)
	}
	for _, viewer := range []*client{mei, noam} {
		for _, name := range []string{"Support", "Missing", "gidora-users"} {
			q := "reporter in membersOf(" + name + ")"
			for _, path := range []string{searchPath, countPath} {
				equal(t, path, viewer.want(400, "POST", path, searchBody(q)).at("errorMessages", 0), want)
			}
			for _, mode := range []string{"strict", "warn", "none"} {
				got := viewer.want(400, "POST", parsePath+"?validation="+mode, fmt.Sprintf(`{"queries":[%q]}`, q))
				equal(t, mode, got.at("errorMessages", 0), want)
			}
		}
	}
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"administrator":true}`)
	ada.want(204, "PUT", peoplePath+"/"+s.ada, `{"administrator":false}`)
	q := ada.want(200, "GET", filterPath+"/"+filter.at("id").(string), "").at("jql").(string)
	equal(t, "lost administrator rights", ada.want(400, "POST", searchPath, searchBody(q)).at("errorMessages", 0), want)
}
