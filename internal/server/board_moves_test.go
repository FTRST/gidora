package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

const rankPath = "/rest/agile/1.0/issue/rank"

func TestIssueTransitions(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	id := mei.want(201, "POST", issuePath, newIssueBody("One")).at("id").(string)
	const issue = issuePath + "/DEMO-1"
	const path = issue + "/transitions"
	const done = `{"transition":{"id":"3"}}`
	s.anonymous().want(401, "POST", path, done)
	for _, method := range []string{"GET", "POST"} {
		hidden := noam.want(404, method, path, done)
		missing := mei.want(404, method, issuePath+"/DEMO-2/transitions", done)
		equal(t, "private", hidden.at("errorMessages", 0), missing.at("errorMessages", 0))
	}
	options := mei.want(200, "GET", path, "")
	equal(t, "choices", len(options.at("transitions").([]any)), 2)
	equal(t, "first", options.at("transitions", 0, "name"), "In Progress")
	equal(t, "target", options.at("transitions", 1, "to", "id"), "3")
	filtered := mei.want(200, "GET", path+"?transitionId=3&expand=transitions.fields", "")
	equal(t, "filtered", len(filtered.at("transitions").([]any)), 1)
	equal(t, "fields", len(filtered.at("transitions", 0, "fields").(map[string]any)), 0)
	for _, body := range []string{`{}`, `{"transition":{"id":"0"}}`, `{"transition":{"id":"1"}}`,
		`{"transition":{"id":"3"},"fields":{"summary":"x"}}`, `{"transition":{"id":"3"},"update":{"labels":[]}}`, `{"transition":{"id":"3"},"other":{}}`} {
		mei.want(400, "POST", path, body)
	}
	mei.want(400, "POST", path+"?extra=true", done)
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"key":"SHOW"}`)
	mei.want(204, "POST", path, done)
	got := mei.want(200, "GET", issue, "")
	equal(t, "status", got.at("fields", "status", "name"), "Done")
	equal(t, "resolution", got.at("fields", "resolution", "name"), "Done")
	mei.want(400, "POST", path, done)
	ada.want(204, "POST", issuePath+"/"+id+"/transitions", `{"transition":{"id":"2","name":"In Progress"},"fields":{},"update":null}`)
	log := mei.want(200, "GET", issue+"/changelog", "")
	equal(t, "entries", log.at("total"), 2.0)
	equal(t, "from", log.at("values", 0, "items", 0, "fromString"), "To Do")
	equal(t, "to", log.at("values", 1, "items", 0, "toString"), "In Progress")
	equal(t, "reopened", mei.want(200, "GET", issue, "").at("fields", "resolution"), nil)
}

func TestRankIssues(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	for _, summary := range []string{"One", "Two", "Three", "Four"} {
		mei.want(201, "POST", issuePath, newIssueBody(summary))
	}
	id := mei.want(200, "GET", boardPath, "").at("values", 0, "id")
	cards := fmt.Sprintf("/rest/software/1.0/board/%v/issue", id)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	ada.want(201, "POST", issuePath, strings.Replace(newIssueBody("Other"), "DEMO", "SHOP", 1))
	const batch = `{"issues":["DEMO-4","demo-2"],"rankBeforeIssue":"DEMO-1"}`
	s.anonymous().want(401, "PUT", rankPath, batch)
	noam.want(404, "PUT", rankPath, batch)
	mei.want(404, "PUT", rankPath, `{"issues":["DEMO-1"],"rankAfterIssue":"SHOP-1"}`)
	mei.want(404, "PUT", rankPath, `{"issues":["SHOP-1"],"rankAfterIssue":"DEMO-1"}`)
	for _, body := range []string{
		`{"issues":["SHOP-1"],"rankAfterIssue":"DEMO-1"}`,
		`{"issues":["DEMO-1"],"rankBeforeIssue":"DEMO-1"}`,
		`{"issues":["DEMO-2","demo-2"],"rankBeforeIssue":"DEMO-1"}`,
		`{"issues":[],"rankBeforeIssue":"DEMO-1"}`,
		`{"issues":["DEMO-2"]}`,
		`{"issues":["DEMO-2"],"rankBeforeIssue":"DEMO-1","rankAfterIssue":"DEMO-3"}`,
		`{"issues":["DEMO-2"],"rankBeforeIssue":"DEMO-1","rankCustomFieldId":1}`,
	} {
		ada.want(400, "PUT", rankPath, body)
	}
	before := mei.want(200, "GET", issuePath+"/DEMO-4", "").at("fields", "updated")
	mei.want(204, "PUT", rankPath, batch)
	equal(t, "unchanged", mei.want(200, "GET", issuePath+"/DEMO-4", "").at("fields", "updated"), before)
	first := mei.want(200, "GET", cards+"?maxResults=1", "")
	equal(t, "first", first.at("issues", 0, "key"), "DEMO-4")
	ada.want(204, "DELETE", issuePath+"/DEMO-4", "")
	rest := mei.want(200, "GET", cards+"?nextPageToken="+first.at("nextPageToken").(string), "")
	equal(t, "second", rest.at("issues", 0, "key"), "DEMO-2")
	equal(t, "anchor", rest.at("issues", 1, "key"), "DEMO-1")
	for _, token := range []string{"1.0", "1.-1", "1.2.3", "01.2", "1.9223372036854775808", "1.2&nextPageToken=3.4"} {
		mei.want(400, "GET", cards+"?nextPageToken="+token, "")
	}
	for _, key := range []string{"SHOP-1", "NONE-1"} {
		mixed := mei.want(207, "PUT", rankPath, `{"issues":["DEMO-2","`+key+`"],"rankAfterIssue":"DEMO-3"}`)
		equal(t, "moved", mixed.at("entries", 0, "status"), float64(204))
		equal(t, "missing", mixed.at("entries", 1, "status"), float64(404))
	}
	mei.want(201, "POST", issuePath, newIssueBody("Last"))
	last := mei.want(200, "GET", cards, "")
	equal(t, "after", last.at("issues", 2, "key"), "DEMO-2")
	equal(t, "new", last.at("issues", 3, "key"), "DEMO-5")
}

func TestConcurrentRanks(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	var keys []string
	for range 52 {
		keys = append(keys, mei.want(201, "POST", issuePath, newIssueBody("Card")).at("key").(string))
	}
	for _, tc := range []struct{ count, status int }{{50, 204}, {51, 400}} {
		body, _ := json.Marshal(map[string]any{"issues": keys[1 : tc.count+1], "rankAfterIssue": keys[0]})
		mei.want(tc.status, "PUT", rankPath, string(body))
	}
	// Repeatedly halve one gap until the surrounding ranks must spread.
	for _, key := range keys[2:42] {
		mei.want(204, "PUT", rankPath, `{"issues":["`+key+`"],"rankAfterIssue":"DEMO-1"}`)
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for n, c := range []*client{ada, mei} {
		wg.Go(func() {
			<-start
			code, err := c.send("PUT", rankPath, `{"issues":["`+keys[50+n]+`"],"rankAfterIssue":"DEMO-1"}`)
			if err != nil || code != 204 {
				t.Errorf("rank = %d, %v", code, err)
			}
		})
	}
	close(start)
	wg.Wait()
	id := mei.want(200, "GET", boardPath, "").at("values", 0, "id")
	cards := fmt.Sprintf("/rest/software/1.0/board/%v/issue", id)
	seen := map[string]bool{}
	next := cards + "?maxResults=1"
	for n := range 52 {
		page := mei.want(200, "GET", next, "")
		key := page.at("issues", 0, "key").(string)
		if seen[key] {
			t.Fatalf("duplicate %s", key)
		}
		seen[key] = true
		if n == 0 {
			equal(t, "anchor", key, "DEMO-1")
		}
		if n == 2 && (!seen["DEMO-51"] || !seen["DEMO-52"]) {
			t.Fatal("a concurrent move was lost")
		}
		if n == 3 {
			equal(t, "previous neighbour", key, "DEMO-42")
		}
		if n < 51 {
			next = cards + "?nextPageToken=" + page.at("nextPageToken").(string) + "&maxResults=1"
		}
	}
}
