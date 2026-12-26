package server

import (
	"fmt"
	"strings"
	"testing"
)

const (
	groupPath   = restPath + "/group"
	groupUsers  = groupPath + "/user?groupId="
	ownGroups   = "/rest/gidora/1/group"
	demoMembers = "/rest/gidora/1/project/DEMO/member"
	demoRoles   = restPath + "/project/DEMO/role"
)

func person(id string) string { return `{"accountId":"` + id + `"}` }

func TestManageGroups(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, noamID := newIssueSite(t)
	const everyone = "b8b30fb4-69f9-4f8a-9425-ff97a5c96037"

	made := ada.want(201, "POST", groupPath, `{"name":" Support ","description":"ignored"}`)
	id := made.at("groupId").(string)
	equal(t, "trimmed", made.at("name"), "Support")
	for _, bad := range []string{`{}`, `{"name":" "}`, `{"name":"support"}`, `{"name":"a\u0000"}`, `{"name":"` + strings.Repeat("a", 256) + `"}`} {
		ada.want(400, "POST", groupPath, bad)
	}
	ada.want(201, "POST", groupUsers+id, person(noamID))
	ada.want(201, "POST", groupPath+"/user?groupname=Support", person(noamID))
	ada.want(404, "POST", groupUsers+id, person("missing"))
	ada.want(400, "POST", groupUsers+id, `{}`)
	ada.want(404, "POST", groupUsers+"missing", person(noamID))

	// Nothing about groups can be changed by others, and built-in ones by nobody.
	for _, change := range [][3]string{
		{"POST", groupPath, `{"name":"Mine"}`},
		{"DELETE", groupPath + "?groupId=" + id, ""},
		{"POST", groupUsers + id, person(s.mei)},
		{"DELETE", groupUsers + id + "&accountId=" + noamID, ""},
		{"PUT", ownGroups + "/" + id, `{"name":"Mine"}`},
		{"GET", ownGroups, ""},
	} {
		mei.want(403, change[0], change[1], change[2])
		s.anonymous().want(401, change[0], change[1], change[2])
		if strings.Contains(change[1], id) {
			ada.want(400, change[0], strings.Replace(change[1], id, everyone, 1), change[2])
		}
	}

	ada.want(204, "PUT", ownGroups+"/"+id, `{"name":"Helpers"}`)
	ada.want(204, "PUT", ownGroups+"/"+id, `{"name":"HELPERS"}`)
	ada.want(400, "PUT", ownGroups+"/"+id, `{"name":"gidora-USERS"}`)
	all := ada.want(200, "GET", ownGroups, "")
	equal(t, "names", all.texts(all.body, "name"), "gidora-administrators, gidora-users, HELPERS")
	equal(t, "members", all.texts(all.body, "members"), "1, 3, 1")
	equal(t, "built in", all.texts(all.body, "builtIn"), "true, true, false")

	const of = restPath + "/user/groups?accountId="
	theirs := ada.want(200, "GET", of+noamID, "")
	equal(t, "groups of Noam", theirs.texts(theirs.body, "name"), "gidora-users, HELPERS")
	mei.want(403, "GET", of+noamID, "")
	mei.want(200, "GET", of+s.mei, "")
	ada.want(404, "GET", of+"missing", "")

	// Inactive people are in no group, but come back to theirs.
	s.deactivate(noamID)
	members := groupPath + "/member?groupId=" + id
	equal(t, "active", len(ada.want(200, "GET", members, "").at("values").([]any)), 0)
	equal(t, "inactive", len(ada.want(200, "GET", members+"&includeInactiveUsers=true", "").at("values").([]any)), 1)

	ada.want(200, "DELETE", groupUsers+id+"&accountId="+noamID, "")
	ada.want(404, "DELETE", groupUsers+id+"&accountId="+noamID, "")
	ada.want(404, "DELETE", groupPath+"?groupId="+id+"&swapGroupId=missing", "")
	ada.want(400, "DELETE", groupPath+"?groupId="+id+"&swapGroupId="+id, "")
	ada.want(200, "DELETE", groupPath+"?groupId="+id+"&swapGroupId="+everyone, "")
	ada.want(404, "DELETE", groupPath+"?groupId="+id, "")
}

func TestGroupRoles(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("First"))
	id := ada.want(201, "POST", groupPath, `{"name":"Support"}`).at("groupId").(string)
	give := `{"groupId":["` + id + `"]}`
	noam.want(404, "GET", issuePath+"/DEMO-1", "")

	mei.want(403, "POST", demoRoles+"/3", give)
	ada.want(404, "POST", demoRoles+"/3", `{"groupId":["`+id+`","missing"]}`)
	actors := ada.want(200, "POST", demoRoles+"/3", give)
	equal(t, "actor", actors.at("actors", 0, "actorGroup", "name"), "Support")
	noam.want(404, "GET", issuePath+"/DEMO-1", "")

	// Joining the group gives access, and nothing more than the role allows.
	ada.want(201, "POST", groupUsers+id, person(noamID))
	noam.want(200, "GET", issuePath+"/DEMO-1", "")
	noam.want(403, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Mine"}}`)
	equal(t, "search", len(noam.want(200, "GET", restPath+"/search/jql?jql=project%3DDEMO", "").at("issues").([]any)), 1)
	names := func(c *client) string {
		all := c.want(200, "GET", restPath+"/users/search", "")
		return all.texts(all.body, "displayName")
	}
	equal(t, "Noam sees the members", names(noam), "Ada Bello, Mei Tanaka, Noam Levy")
	equal(t, "and they see Noam", names(mei), "Ada Bello, Mei Tanaka, Noam Levy")
	list := mei.want(200, "GET", demoMembers, "")
	equal(t, "direct roles", list.texts(list.body, "role"), "Administrator, Member, ")
	equal(t, "through", list.at(2, "groups", 0, "role"), "Viewer")
	equal(t, "group", list.at(2, "groups", 0, "name"), "Support")
	equal(t, "of the project", mei.want(200, "GET", "/rest/gidora/1/project/DEMO/group", "").at(0, "role"), "Viewer")

	// Several roles add up.
	assignable := restPath + "/user/assignable/search?project=DEMO&accountId=" + noamID
	equal(t, "not assignable", len(mei.want(200, "GET", assignable, "").body.([]any)), 0)
	ada.want(200, "POST", demoRoles+"/2", give)
	equal(t, "assignable", len(mei.want(200, "GET", assignable, "").body.([]any)), 1)
	noam.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Mine"}}`)
	ada.want(200, "POST", demoRoles+"/3", `{"user":["`+noamID+`"]}`)
	noam.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Still"}}`)
	ada.want(204, "DELETE", demoMembers+"/"+noamID, "")
	noam.want(200, "GET", issuePath+"/DEMO-1", "")

	// Deleting a role counts and moves its groups too.
	extra := fmt.Sprint(ada.want(200, "POST", restPath+"/role", `{"name":"Guest"}`).at("id"))
	ada.want(200, "POST", demoRoles+"/"+extra, give)
	equal(t, "used", ada.want(200, "GET", "/rest/gidora/1/role/"+extra+"/permissions", "").at("members"), 1.0)
	ada.want(409, "DELETE", restPath+"/role/"+extra, "")
	ada.want(204, "DELETE", restPath+"/role/"+extra+"?swap=3", "")
	equal(t, "moved", mei.want(200, "GET", "/rest/gidora/1/project/DEMO/group", "").at(0, "role"), "Viewer")

	// Leaving the group ends the access, as does taking the role or deleting the group.
	ada.want(200, "DELETE", groupUsers+id+"&accountId="+noamID, "")
	noam.want(404, "GET", issuePath+"/DEMO-1", "")
	ada.want(201, "POST", groupUsers+id, person(noamID))
	ada.want(404, "DELETE", demoRoles+"/2?groupId="+id, "")
	ada.want(204, "DELETE", demoRoles+"/3?groupId="+id, "")
	noam.want(404, "GET", issuePath+"/DEMO-1", "")
	ada.want(200, "POST", demoRoles+"/3", `{"group":["Support"]}`)
	noam.want(200, "GET", issuePath+"/DEMO-1", "")
	ada.want(200, "DELETE", groupPath+"?groupname=Support", "")
	noam.want(404, "GET", issuePath+"/DEMO-1", "")

	// Built-in groups can have roles as well.
	ada.want(200, "POST", demoRoles+"/3", `{"group":["gidora-users"]}`)
	noam.want(200, "GET", issuePath+"/DEMO-1", "")
	s.deactivate(noamID)
	list = mei.want(200, "GET", demoMembers, "")
	equal(t, "without inactive people", list.texts(list.body, "displayName"), "Ada Bello, Mei Tanaka")
}
