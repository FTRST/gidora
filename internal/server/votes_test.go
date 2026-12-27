package server

import "testing"

const votesPath = issuePath + "/DEMO-1/votes"

func TestIssueVotes(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	const one = issuePath + "/DEMO-1"
	id := ada.want(201, "POST", issuePath, newIssueBody("Vote")).at("id").(string)
	member := "/rest/gidora/1/project/DEMO/member/" + s.mei
	ada.want(204, "PUT", member+"?role=Viewer", "")
	before := ada.want(200, "GET", one, "").at("fields", "updated")
	for _, method := range []string{"GET", "POST", "DELETE"} {
		s.anonymous().want(401, method, votesPath, "")
		noam.want(404, method, votesPath, "")
	}
	ada.want(400, "PUT", one, `{"fields":{"votes":2}}`)
	ada.want(204, "POST", issuePath+"/"+id+"/votes", "")
	ada.want(400, "POST", votesPath, "")
	mei.want(404, "DELETE", votesPath, "")
	mei.want(204, "POST", votesPath, "")
	got := mei.want(200, "GET", votesPath, "")
	equal(t, "people", got.texts(got.at("voters"), "displayName"), "Ada Bello, Mei Tanaka")
	equal(t, "private", got.at("voters", 0, "emailAddress"), nil)
	equal(t, "total", got.at("votes"), float64(2))
	equal(t, "mine", got.at("hasVoted"), true)
	fields := mei.want(200, "GET", one, "")
	equal(t, "watch", fields.at("fields", "watches", "isWatching"), false)
	equal(t, "updated", fields.at("fields", "updated"), before)
	equal(t, "history", ada.want(200, "GET", one+"/changelog", "").at("total"), float64(0))
	ada.want(204, "DELETE", member, "")
	equal(t, "lost access", ada.want(200, "GET", one+"?fields=votes", "").at("fields", "votes", "votes"), float64(1))
	ada.want(204, "PUT", member+"?role=Viewer", "")
	equal(t, "restored", mei.want(200, "GET", votesPath, "").at("hasVoted"), true)
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"active":false}`)
	equal(t, "inactive", ada.want(200, "GET", votesPath, "").at("votes"), float64(1))
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"active":true}`)
	mei = s.signIn("mei@example.com")
	mei.want(204, "DELETE", votesPath, "")
	ada.want(204, "POST", one+"/transitions", moveTo("3"))
	mei.want(400, "POST", votesPath, "")
	ada.want(404, "DELETE", votesPath, "")
	equal(t, "frozen", ada.want(200, "GET", votesPath, "").at("votes"), float64(1))
	ada.want(204, "POST", one+"/transitions", moveTo("2"))
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"key":"SHOP"}`)
	ada.want(204, "DELETE", votesPath, "")
	equal(t, "former key", ada.want(200, "GET", issuePath+"/SHOP-1/votes", "").at("votes"), float64(0))
}

func TestVoteSearch(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, noamID := newIssueSite(t)
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+noamID+`"}]}`)
	ada.want(201, "POST", issuePath, newIssueBody("Two"))
	ada.want(201, "POST", issuePath, newIssueBody("None"))
	ada.want(204, "POST", votesPath, "")
	mei.want(204, "POST", votesPath, "")
	same(t, "people", ada.suggested("voter", "Mei"), "Mei Tanaka")
	for q, n := range map[string]int{
		"votes >= 1 AND voter = currentUser()": 1,
		"votes IN (0,2)":                       2,
		"voter != currentUser()":               0,
		"voter IN membersOf(gidora-users)":     1,
		"voter IS EMPTY":                       1,
		`voter IN ("Mei Tanaka")`:              1,
	} {
		equal(t, q, ada.want(200, "POST", countPath, searchBody(q)).at("count"), float64(n))
	}
	for _, q := range []string{"votes = many", "votes IS EMPTY", "voter > currentUser()"} {
		ada.want(400, "POST", countPath, searchBody(q))
	}
	got := mei.want(200, "POST", searchPath, `{"jql":"ORDER BY votes DESC","fields":["votes"]}`)
	equal(t, "first", got.at("issues", 0, "fields", "votes", "votes"), float64(2))
	equal(t, "last", got.at("issues", 1, "fields", "votes", "votes"), float64(0))
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"security":{"id":"`+level+`"}}}`)
	for _, method := range []string{"GET", "POST", "DELETE"} {
		mei.want(404, method, votesPath, "")
	}
	got = ada.want(200, "GET", votesPath, "")
	equal(t, "hidden voter", got.texts(got.at("voters"), "displayName"), "Ada Bello")
	equal(t, "hidden match", ada.want(200, "POST", countPath, searchBody(`voter = "Mei Tanaka" OR votes > 1`)).at("count"), float64(0))
	equal(t, "hidden project", noam.want(200, "POST", countPath, searchBody("votes >= 0")).at("count"), float64(0))
}

func TestVoteOutsideDirectory(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("noam@example.com", "Noam Levy", true)
	ada, mei, noam := s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.signIn("noam@example.com")
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"DEMO","name":"Demo"}`)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+s.mei, "")
	ada.want(201, "POST", issuePath, newIssueBody("Vote"))
	noam.want(204, "POST", votesPath, "")
	got := mei.want(200, "GET", votesPath, "")
	equal(t, "total", got.at("votes"), float64(1))
	equal(t, "hidden", got.texts(got.at("voters"), "displayName"), "")
	equal(t, "directory", mei.want(200, "POST", countPath, searchBody("voter IS EMPTY AND votes = 1")).at("count"), float64(1))
}

func TestSimultaneousVotes(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Vote"))
	codes := make(chan int, 2)
	for range 2 {
		go func() {
			code, err := ada.send("POST", votesPath, "")
			if err != nil {
				t.Error(err)
			}
			codes <- code
		}()
	}
	a, b := <-codes, <-codes
	equal(t, "added", min(a, b), 204)
	equal(t, "duplicate", max(a, b), 400)
	equal(t, "one vote", ada.want(200, "GET", votesPath, "").at("votes"), float64(1))
}
