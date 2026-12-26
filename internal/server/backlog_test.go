package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestBacklogMoves(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	id := mei.want(200, "GET", boardPath, "").at("values", 0, "id")
	list := fmt.Sprintf("/rest/software/1.0/board/%v/", id)
	backlog := fmt.Sprintf("/rest/agile/1.0/backlog/%v/issue", id)
	board := fmt.Sprintf("%s/%v/issue", boardPath, id)
	for _, summary := range []string{"First", "Second", "Third"} {
		mei.want(201, "POST", issuePath, newIssueBody(summary))
	}
	const first = `{"issues":["DEMO-1"]}`
	const issue = issuePath + "/DEMO-1"
	noam.want(404, "GET", list+"backlog", "")
	for _, path := range []string{board, backlog} {
		s.anonymous().want(401, "POST", path, first)
		hidden := noam.want(404, "POST", path, first)
		missing := mei.want(404, "POST", strings.Replace(path, fmt.Sprint("/", id, "/"), "/0/", 1), first)
		equal(t, "private", hidden.at("errorMessages", 0), missing.at("errorMessages", 0))
	}
	equal(t, "initial", mei.want(200, "GET", list+"backlog", "").at("isLast"), true)
	mei.want(204, "POST", backlog, first)
	mei.want(204, "POST", backlog, first)
	mei.want(204, "POST", backlog, `{"issues":["DEMO-3"],"rankBeforeIssue":"demo-1"}`)
	equal(t, "location", mei.want(200, "GET", issue, "").at("properties", "inBacklog"), true)
	cards := mei.want(200, "GET", list+"issue", "")
	equal(t, "remaining", len(cards.at("issues").([]any)), 1)
	equal(t, "card", cards.at("issues", 0, "key"), "DEMO-2")
	page := mei.want(200, "GET", list+"backlog?maxResults=1&fields=summary", "")
	equal(t, "rank", page.at("issues", 0, "fields", "summary"), "Third")
	mei.want(204, "POST", board, `{"issues":["DEMO-3"],"rankAfterIssue":"DEMO-2"}`)
	rest := mei.want(200, "GET", list+"backlog?nextPageToken="+page.at("nextPageToken").(string), "")
	equal(t, "next", rest.at("issues", 0, "key"), "DEMO-1")
	equal(t, "back", mei.want(200, "GET", list+"issue", "").at("issues", 1, "key"), "DEMO-3")
	for _, query := range []string{"startAt=0", "maxResults=0", "nextPageToken=invalid", "jql="} {
		mei.want(400, "GET", list+"backlog?"+query, "")
	}
	for _, status := range []string{"2", "3"} {
		mei.want(204, "POST", issue+"/transitions", `{"transition":{"id":"`+status+`"}}`)
		mei.want(400, "POST", backlog, `{"issues":["DEMO-2","DEMO-1"]}`)
		equal(t, "rolled back", mei.want(200, "GET", issuePath+"/DEMO-2/changelog", "").at("total"), 0.0)
		equal(t, "on board", len(mei.want(200, "GET", list+"issue", "").at("issues").([]any)), 3)
	}
	log := ada.want(200, "GET", issue+"/changelog", "")
	equal(t, "one per save", log.at("total"), 3.0)
	equal(t, "field", log.at("values", 0, "items", 0, "fieldId"), "location")
	equal(t, "moved", log.at("values", 0, "items", 0, "toString"), "Backlog")
	equal(t, "returned", log.at("values", 1, "items", 1, "toString"), "Board")
}

func TestBacklogBatches(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	id := mei.want(200, "GET", boardPath, "").at("values", 0, "id")
	backlog := fmt.Sprintf("/rest/agile/1.0/backlog/%v/issue", id)
	board := fmt.Sprintf("%s/%v/issue", boardPath, id)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	ada.want(201, "POST", issuePath, strings.Replace(newIssueBody("Other"), "DEMO", "SHOP", 1))
	var ids []string
	for range 51 {
		ids = append(ids, mei.want(201, "POST", issuePath, newIssueBody("Card")).at("id").(string))
	}
	for _, path := range []string{backlog, board} {
		for _, body := range []string{`{}`, `{"issues":[]}`, `{"issues":["DEMO-1","demo-1"]}`, `{"issues":["SHOP-1"]}`,
			`{"issues":["DEMO-1"],"rankBeforeIssue":"SHOP-1"}`, `{"issues":["DEMO-1"],"rankCustomFieldId":2}`,
			`{"issues":["DEMO-1"],"rankAfterIssue":"DEMO-1"}`, `{"issues":["DEMO-1"],"rankAfterIssue":"DEMO-2","rankBeforeIssue":"DEMO-3"}`} {
			ada.want(400, "POST", path, body)
		}
		mei.want(404, "POST", path, `{"issues":["SHOP-1"]}`)
		mei.want(404, "POST", path, `{"issues":["DEMO-1"],"rankAfterIssue":"SHOP-1"}`)
		mixed := mei.want(207, "POST", path, `{"issues":["SHOP-1","DEMO-1","NONE-1"]}`)
		for n, code := range []float64{404, 204, 404} {
			equal(t, "entry", mixed.at("entries", n, "status"), code)
		}
		for _, tc := range []struct{ size, code int }{{51, 400}, {50, 204}} {
			body, _ := json.Marshal(map[string]any{"issues": ids[:tc.size]})
			mei.want(tc.code, "POST", path, string(body))
		}
	}
}
