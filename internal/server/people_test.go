package server

import (
	"fmt"
	"strings"
	"testing"
)

const peoplePath = "/rest/gidora/1/people"
const passwordPath = "/rest/gidora/1/password"

func TestProjectRoles(t *testing.T) {
	for _, role := range []string{"Administrator", "Member", "Viewer", "outside"} {
		t.Run(role, func(t *testing.T) {
			t.Parallel()
			s, ada, mei, _, noam := newIssueSite(t)
			const project = "/rest/api/3/project/DEMO"
			const members = "/rest/gidora/1/project/DEMO/member/"
			const one = issuePath + "/DEMO-1"
			const actors = project + "/role/2"
			ada.want(201, "POST", issuePath, newIssueBody("One"))
			ada.want(201, "POST", issuePath, newIssueBody("Two"))
			byAda := addComment(ada, "DEMO-1", "Hers")
			board := ada.want(200, "GET", boardPath, "").at("values", 0, "id")
			if role == "outside" {
				ada.want(204, "DELETE", members+s.mei, "")
			} else {
				ada.want(204, "PUT", members+s.mei+"?role="+role, "")
			}
			for _, op := range []struct {
				method, path, body string
				success            int
				admin              bool
			}{
				{"GET", project + "/role", "", 200, false},
				{"GET", actors, "", 200, false},
				{"GET", one, "", 200, false},
				{"POST", issuePath, newIssueBody("Three"), 201, false},
				{"GET", one + "/comment", "", 200, false},
				{"POST", one + "/comment", commentBody("Mine"), 201, false},
				{"DELETE", one + "/comment/" + byAda, "", 204, true},
				{"POST", one + "/transitions", `{"transition":{"id":"3"}}`, 204, false},
				{"POST", fmt.Sprintf("/rest/agile/1.0/backlog/%v/issue", board), `{"issues":["DEMO-2"]}`, 204, false},
				{"POST", fmt.Sprintf("%s/%v/issue", boardPath, board), `{"issues":["DEMO-2"]}`, 204, false},
				{"PUT", "/rest/agile/1.0/issue/rank", `{"issues":["DEMO-1"],"rankAfterIssue":"DEMO-2"}`, 204, false},
				{"PUT", one, `{"fields":{"summary":"Three"}}`, 204, false},
				{"PUT", one + "/assignee", `{"accountId":"` + s.mei + `"}`, 204, false},
				{"DELETE", one, "", 204, false},
				{"PUT", project, `{"name":"Renamed"}`, 200, true},
				{"PUT", members + noam, "", 204, true},
				{"DELETE", members + noam, "", 204, true},
				{"POST", actors, `{"user":["` + noam + `"]}`, 200, true},
				{"DELETE", actors + "?user=" + noam, "", 204, true},
				{"DELETE", project, "", 204, true},
			} {
				want := op.success
				if role == "outside" {
					want = 404
				} else if op.method != "GET" && (role == "Viewer" || op.admin && role == "Member") {
					want = 403
				}
				mei.want(want, op.method, op.path, op.body)
			}
		})
	}
}

// A former member who can only read keeps the comments, but can't change them.
func TestViewersOwnComment(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	mine := issuePath + "/DEMO-1/comment/" + addComment(mei, "DEMO-1", "Mine")
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+s.mei+"?role=Viewer", "")
	mei.want(403, "PUT", mine, commentBody("Changed"))
	mei.want(403, "DELETE", mine, "")
	mei.want(200, "GET", mine, "")
}

func TestRoleActors(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, noam := newIssueSite(t)
	const roles = "/rest/api/3/project/DEMO/role"
	const members = "/rest/gidora/1/project/DEMO/member"
	equal(t, "roles", len(mei.want(200, "GET", "/rest/api/3/role", "").body.([]any)), 3)
	ada.want(404, "POST", roles+"/1", `{"group":["none"]}`)
	ada.want(404, "DELETE", roles+"/1?groupId=none", "")
	ada.want(400, "POST", roles+"/2", `{"user":["`+s.ada+`"]}`)
	ada.want(404, "POST", roles+"/3", `{"user":["`+noam+`","missing"]}`)
	equal(t, "atomic", len(ada.want(200, "GET", members, "").body.([]any)), 2)
	ada.want(400, "PUT", members+"/"+s.mei+"?role=Unknown", "")
	ada.want(404, "GET", roles+"/4", "")
	got := ada.want(200, "POST", roles+"/3", `{"user":["`+s.mei+`"]}`)
	equal(t, "viewer", got.at("actors", 0, "actorUser", "accountId"), s.mei)
	equal(t, "role", mei.want(200, "GET", members, "").at(1, "role"), "Viewer")
	equal(t, "own role", mei.want(200, "GET", members+"?mine=true", "").at(0, "role"), "Viewer")
	equal(t, "previous role", len(mei.want(200, "GET", roles+"/2", "").at("actors").([]any)), 0)
	equal(t, "create choices", mei.want(200, "GET", "/rest/api/3/project/search?action=create", "").at("total"), 0.0)
	equal(t, "assignees", mei.names("/user/assignable/search?project=DEMO"), "Ada Bello")
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	ada.want(400, "PUT", issuePath+"/DEMO-1/assignee", `{"accountId":"`+s.mei+`"}`)
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"leadAccountId":"`+s.mei+`","key":"SHOP"}`)
	equal(t, "new lead", mei.want(200, "GET", members, "").at(1, "role"), "Administrator")
	mei.want(400, "DELETE", roles+"/1?user="+s.mei, "")
}

func TestPeople(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	account := peoplePath + "/" + s.mei
	for _, op := range [][2]string{{"GET", peoplePath}, {"POST", peoplePath}, {"PUT", account}, {"POST", account + "/link"}, {"POST", "/rest/api/3/user"}} {
		mei.want(403, op[0], op[1], "{}")
	}
	ada.want(400, "POST", peoplePath, `{"name":"Ada","email":"bad"}`)
	ada.want(400, "POST", peoplePath, `{"name":"Ada","email":"ADA@example.com"}`)
	ada.want(400, "PUT", account, "{}")
	ada.want(404, "PUT", peoplePath+"/missing", `{"active":false}`)
	ada.want(201, "POST", "/rest/api/3/user", `{"emailAddress":"new@example.com","products":[]}`)
	equal(t, "page", ada.want(200, "GET", peoplePath+"?startAt=1&maxResults=1", "").at(0, "user", "accountId"), s.mei)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	token := mei.want(201, "POST", "/rest/gidora/1/tokens", `{"name":"Demo"}`).at("token").(string)
	script := s.withToken("mei@example.com", token)
	ada.want(204, "PUT", account, `{"active":false}`)
	equal(t, "name", ada.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "reporter", "displayName"), "Mei Tanaka")
	equal(t, "inactive", ada.want(200, "GET", peoplePath+"?query=MEI", "").at(0, "user", "active"), false)
	ada.want(404, "POST", account+"/link", "")
	ada.want(204, "PUT", account, `{"active":true,"administrator":true}`)
	for _, c := range []*client{mei, script} {
		c.want(401, "GET", "/rest/api/3/myself", "")
	}
	s.signIn("mei@example.com").want(200, "GET", peoplePath, "")
}

func TestPasswordLinks(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	reset := func(status int, token, value string) {
		s.anonymous().want(status, "POST", passwordPath, fmt.Sprintf(`{"token":%q,"password":%q}`, token, value))
	}
	token := ada.want(200, "POST", peoplePath, `{"name":"Noam Levy","email":"noam@example.com","administrator":false}`).at("token").(string)
	reset(400, token, strings.Repeat("a", 11))
	reset(400, token, strings.Repeat("a", 129))
	reset(204, token, password)
	reset(400, token, password)
	s.signIn("noam@example.com")
	link := func() string { return ada.want(200, "POST", peoplePath+"/"+s.mei+"/link", "").at("token").(string) }
	old, next := link(), link()
	reset(400, old, password)
	if _, err := s.db.Exec(t.Context(), "UPDATE users SET reset_until=now() WHERE account_id=$1", s.mei); err != nil {
		t.Fatal(err)
	}
	reset(400, next, password)
	// Even simultaneous submissions can only consume the link once.
	body := fmt.Sprintf(`{"token":%q,"password":%q}`, link(), password)
	results := make(chan int, 2)
	for range 2 {
		go func() {
			status, err := s.anonymous().send("POST", passwordPath, body)
			if err != nil {
				t.Error(err)
			}
			results <- status
		}()
	}
	a, b := <-results, <-results
	if !(a == 204 && b == 400 || a == 400 && b == 204) {
		t.Fatalf("got %d and %d for one link", a, b)
	}
	mei.want(401, "GET", "/rest/api/3/myself", "")
	mei, other := s.signIn("mei@example.com"), s.signIn("mei@example.com")
	old = link()
	mei.want(400, "PUT", passwordPath, `{"current":"wrong","password":"`+password+`"}`)
	mei.want(204, "PUT", passwordPath, `{"current":"`+password+`","password":"`+strings.Repeat("א", 12)+`"}`)
	reset(400, old, password)
	mei.want(200, "GET", "/rest/api/3/myself", "")
	other.want(401, "GET", "/rest/api/3/myself", "")
}

func TestLastAdministrator(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	ada.want(400, "PUT", peoplePath+"/"+s.ada, `{"active":false}`)
	ada.want(400, "PUT", peoplePath+"/"+s.ada, `{"administrator":false}`)
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"administrator":true}`)
	results := make(chan int, 2)
	change := func(c *client, id, body string) {
		status, err := c.send("PUT", peoplePath+"/"+id, body)
		if err != nil {
			t.Error(err)
		}
		results <- status
	}
	go change(ada, s.ada, `{"administrator":false}`)
	go change(mei, s.mei, `{"active":false}`)
	a, b := <-results, <-results
	if !(a == 204 && b == 400 || a == 400 && b == 204) {
		t.Fatalf("got %d and %d, want one success and one refusal", a, b)
	}
}
