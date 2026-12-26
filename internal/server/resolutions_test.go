package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

const resolutionPath = restPath + "/resolution"

// addResolution returns the ID of a new resolution.
func addResolution(ada *client, name string) string {
	ada.site.t.Helper()
	return ada.want(201, "POST", resolutionPath, fmt.Sprintf(`{"name":%q}`, name)).at("id").(string)
}

func resolutionNames(c *client) string {
	c.site.t.Helper()
	got := c.want(200, "GET", resolutionPath+"/search", "")
	return got.texts(got.at("values"), "name")
}

func resolutionOf(c *client, key string) any {
	c.site.t.Helper()
	fields := c.want(200, "GET", issuePath+"/"+key, "").at("fields").(map[string]any)
	if fields["resolution"] == nil {
		return nil
	}
	return fields["resolution"].(map[string]any)["name"]
}

func TestResolutions(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	const one = resolutionPath + "/1"
	for _, r := range [][3]string{
		{"POST", resolutionPath, `{"name":"Duplicate"}`}, {"PUT", one, `{"name":"Fixed"}`}, {"DELETE", one + "?replaceWith=1", ""},
		{"PUT", resolutionPath + "/default", `{"id":"1"}`}, {"PUT", resolutionPath + "/move", `{"ids":["1"],"position":"First"}`},
	} {
		s.anonymous().want(401, r[0], r[1], r[2])
		mei.want(403, r[0], r[1], r[2])
	}
	s.anonymous().want(401, "GET", one, "")
	got := mei.want(200, "GET", one, "")
	equal(t, "name", got.at("name"), "Done")
	equal(t, "self", got.at("self"), s.url+one)
	mei.want(404, "GET", resolutionPath+"/2", "")
	mei.want(404, "GET", resolutionPath+"/x", "")

	for body, field := range map[string]string{
		`{}`: "name", `{"name":" "}`: "name", `{"name":"done"}`: "name", `{"name":"a\nb"}`: "name", `{"name":"` + strings.Repeat("ä", 61) + `"}`: "name",
		`{"name":"x","description":"` + strings.Repeat("a", 256) + `"}`: "description",
	} {
		if ada.want(400, "POST", resolutionPath, body).at("errors", field) == nil {
			t.Errorf("%s: no error for %s", body, field)
		}
	}
	ada.want(400, "POST", resolutionPath, `{"name":"x","iconUrl":"y"}`)
	id := ada.want(201, "POST", resolutionPath, `{"name":" Won't do ","description":"Nobody will."}`).at("id").(string)
	duplicate := addResolution(ada, "Duplicate")
	equal(t, "at the end", resolutionNames(mei), "Done, Won't do, Duplicate")
	same(t, "suggested in JQL", mei.suggested("resolution", "won"), "Won't do")

	ada.want(204, "PUT", resolutionPath+"/"+id, `{"name":"Declined"}`)
	got = mei.want(200, "GET", resolutionPath+"/"+id, "")
	equal(t, "renamed", got.at("name"), "Declined")
	equal(t, "kept", got.at("description"), "Nobody will.")
	ada.want(204, "PUT", resolutionPath+"/"+id, `{"name":"DECLINED","description":""}`)
	ada.want(400, "PUT", resolutionPath+"/"+id, `{"name":"Duplicate"}`)
	ada.want(404, "PUT", resolutionPath+"/2", `{"name":"Other"}`)

	const move = resolutionPath + "/move"
	ada.want(204, "PUT", move, `{"ids":["`+duplicate+`"],"position":"First"}`)
	equal(t, "first", resolutionNames(mei), "Duplicate, Done, DECLINED")
	ada.want(204, "PUT", move, `{"ids":["`+duplicate+`","1"],"after":"`+id+`"}`)
	equal(t, "after", resolutionNames(mei), "DECLINED, Duplicate, Done")
	for _, bad := range []string{
		`{"ids":[],"position":"First"}`, `{"ids":["1"]}`, `{"ids":["1"],"position":"Second"}`, `{"ids":["1","1"],"position":"Last"}`,
		`{"ids":["1"],"after":"1"}`, `{"ids":["1"],"after":"` + id + `","position":"Last"}`,
	} {
		ada.want(400, "PUT", move, bad)
	}
	ada.want(404, "PUT", move, `{"ids":["2"],"position":"Last"}`)
	ada.want(404, "PUT", move, `{"ids":["1"],"after":"2"}`)

	const byDefault = resolutionPath + "/default"
	ada.want(400, "PUT", byDefault, `{"id":null}`)
	ada.want(400, "PUT", byDefault, `{}`)
	ada.want(404, "PUT", byDefault, `{"id":"2"}`)
	ada.want(204, "PUT", byDefault, `{"id":"`+id+`"}`)
	only := mei.want(200, "GET", resolutionPath+"/search?onlyDefault=true", "")
	equal(t, "default", only.texts(only.at("values"), "id"), id)
}

func TestDeleteResolution(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	duplicate, declined := addResolution(ada, "Duplicate"), addResolution(ada, "Declined")
	ada.want(204, "PUT", resolutionPath+"/default", `{"id":"`+duplicate+`"}`)
	for range 2 {
		mei.want(201, "POST", issuePath, newIssueBody("One"))
	}
	mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveTo("3"))
	equal(t, "default", resolutionOf(mei, "DEMO-1"), "Duplicate")
	path := resolutionPath + "/" + duplicate
	for _, query := range []string{"", "?replaceWith=", "?replaceWith=" + duplicate, "?replaceWith=2"} {
		if ada.want(400, "DELETE", path+query, "").at("errors", "replaceWith") == nil {
			t.Error("no error for " + query)
		}
	}
	ada.want(404, "DELETE", resolutionPath+"/2?replaceWith=1", "")

	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	equal(t, "in the trash", ada.want(409, "DELETE", path+"?replaceWith=1", "").at("errors", "trash"), "DEMO")
	ada.want(200, "POST", restorePath(s.trashed("DEMO")), `{}`)
	equal(t, "restored", resolutionOf(mei, "DEMO-1"), "Duplicate")

	done := ada.want(303, "DELETE", path+"?replaceWith="+declined, "")
	equal(t, "task", done.at("status"), "COMPLETE")
	equal(t, "replaced", resolutionOf(mei, "DEMO-1"), "Declined")
	equal(t, "open issue", resolutionOf(mei, "DEMO-2"), nil)
	log := mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "")
	last := len(log.at("values").([]any)) - 1
	equal(t, "field", log.at("values", last, "items", 0, "field"), "resolution")
	equal(t, "from", log.at("values", last, "items", 0, "fromString"), "Duplicate")
	equal(t, "to", log.at("values", last, "items", 0, "to"), declined)
	equal(t, "author", log.at("values", last, "author", "accountId"), s.ada)
	only := mei.want(200, "GET", resolutionPath+"/search?onlyDefault=true", "")
	equal(t, "next default", only.texts(only.at("values"), "name"), "Declined")
	mei.want(400, "POST", searchPath, searchBody("resolution = Duplicate"))
}

// A move sees either the old list or the new one.
func TestDeleteResolutionDuringMoves(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	screen := moveScreen(ada, `{"key":"resolution","create":false,"edit":true,"page":false,"required":false}`)
	for n := range 10 {
		id := addResolution(ada, fmt.Sprintf("Outcome %d", n))
		var wg sync.WaitGroup
		start := make(chan struct{})
		var code int
		wg.Go(func() {
			<-start
			var err error
			code, err = mei.send("POST", issuePath+"/DEMO-1/transitions", `{"transition":{"id":"`+screen+`"},"fields":{"resolution":{"id":"`+id+`"}}}`)
			if err != nil || code != 204 && code != 400 {
				t.Errorf("move = %d, %v", code, err)
			}
		})
		wg.Go(func() {
			<-start
			if got, err := ada.send("DELETE", resolutionPath+"/"+id+"?replaceWith=1", ""); err != nil || got != 303 {
				t.Errorf("delete = %d, %v", got, err)
			}
		})
		close(start)
		wg.Wait()
		want := any(nil)
		if code == 204 {
			want = "Done"
		}
		equal(t, "resolution", resolutionOf(mei, "DEMO-1"), want)
		if code == 204 {
			mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveTo("7"))
		}
	}
}

func TestResolutionFollowsStatus(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	shipped := s.addStatus("Shipped", "done", 9)
	declined := addResolution(ada, "Declined")
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	mei.want(201, "POST", issuePath, newIssueBody("Two"))
	const moves = issuePath + "/DEMO-1/transitions"
	mei.want(400, "PUT", issuePath+"/DEMO-1", `{"fields":{"resolution":{"id":"1"}}}`)
	mei.want(204, "POST", moves, moveTo("3"))
	equal(t, "finished", resolutionOf(mei, "DEMO-1"), "Done")

	// The default decides only when an issue is finished.
	ada.want(204, "PUT", resolutionPath+"/default", `{"id":"`+declined+`"}`)
	mei.want(204, "POST", moves, moveTo(shipped))
	equal(t, "still finished", resolutionOf(mei, "DEMO-1"), "Done")
	mei.want(204, "POST", moves, moveTo("2"))
	equal(t, "reopened", resolutionOf(mei, "DEMO-1"), nil)
	mei.want(204, "POST", moves, moveTo(shipped))
	equal(t, "new default", resolutionOf(mei, "DEMO-1"), "Declined")

	log := mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "")
	for n, want := range []string{"Done", "", "", "Declined"} {
		var got string
		for _, item := range log.at("values", n, "items").([]any) {
			if item := item.(map[string]any); item["field"] == "resolution" {
				got, _ = item["toString"].(string)
			}
		}
		equal(t, fmt.Sprintf("history %d", n), got, want)
	}

	// JQL and its order agree with what people see.
	mei.want(204, "POST", issuePath+"/DEMO-2/transitions", moveTo("3"))
	ada.want(204, "PUT", resolutionPath+"/"+declined, `{"name":"Not planned"}`)
	mei.want(201, "POST", issuePath, newIssueBody("Three"))
	s.exec("UPDATE issue_resolutions SET resolution_id = 1 WHERE issue_id = (SELECT max(issue_id) FROM issue_resolutions)")
	for query, want := range map[string]string{
		`resolution = Done`: "Two", `resolution = "not planned"`: "One", `resolution = ` + declined: "One", `resolution != Done`: "One",
		`resolution IS EMPTY`: "Three", `resolution IN (1, "Not planned")`: "One, Two",
	} {
		page := mei.want(200, "POST", searchPath, fmt.Sprintf(`{"jql":%q,"fields":["summary"]}`, query+" ORDER BY key"))
		var got []string
		for n := range page.at("issues").([]any) {
			got = append(got, page.at("issues", n, "fields", "summary").(string))
		}
		equal(t, query, strings.Join(got, ", "), want)
	}
	sorted := mei.want(200, "POST", searchPath, `{"jql":"project = DEMO ORDER BY resolution","fields":["summary"]}`)
	equal(t, "order", sorted.texts(sorted.at("issues"), "key"), "DEMO-2, DEMO-1, DEMO-3")

	// Administrators can change what a status means.
	const status = restPath + "/statuses"
	ada.want(204, "PUT", status, `{"statuses":[{"id":"`+shipped+`","name":"Shipped","statusCategory":"IN_PROGRESS"}]}`)
	equal(t, "no longer finished", resolutionOf(mei, "DEMO-1"), nil)
	ada.want(204, "PUT", status, `{"statuses":[{"id":"`+shipped+`","name":"Shipped","statusCategory":"DONE"}]}`)
	equal(t, "finished again", resolutionOf(mei, "DEMO-1"), "Not planned")
	log = mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "")
	last := int(log.at("total").(float64)) - 1
	equal(t, "recorded", log.at("values", last, "items", 0, "toString"), "Not planned")
	equal(t, "removal recorded", log.at("values", last-1, "items", 0, "fromString"), "Not planned")

	// The same while the project is in the trash.
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	ada.want(204, "PUT", status, `{"statuses":[{"id":"`+shipped+`","name":"Shipped","statusCategory":"IN_PROGRESS"},{"id":"1","name":"To Do","statusCategory":"DONE"}]}`)
	ada.want(200, "POST", restorePath(s.trashed("DEMO")), `{}`)
	equal(t, "restored", resolutionOf(mei, "DEMO-1"), nil)
	equal(t, "restored and finished", resolutionOf(mei, "DEMO-3"), "Not planned")
	mei.want(201, "POST", issuePath, newIssueBody("Four"))
	equal(t, "created as finished", resolutionOf(mei, "DEMO-4"), "Not planned")
}

func TestResolutionAfterWorkflowChange(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	for range 2 {
		mei.want(201, "POST", issuePath, newIssueBody("One"))
	}
	mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveTo("3"))
	mei.want(204, "POST", issuePath+"/DEMO-2/transitions", moveTo("2"))
	id := ada.want(200, "GET", projectFlow, "").at("workflowId").(string)
	change := func(version int, keep, start string, mappings string) {
		t.Helper()
		ada.want(200, "POST", flows+"/update", fmt.Sprintf(`{"workflows":[{"id":%q,"version":{"versionNumber":%d},"statuses":[%s],
 "transitions":[{"id":"9","name":"Begin","type":"INITIAL","toStatusReference":%q},{"id":"1","name":"Any","type":"GLOBAL","toStatusReference":%q}],"defaultStatusMappings":[%s]}]}`,
			id, version, keep, start, start, mappings))
	}
	change(1, `{"statusReference":"1"}`, "1", `{"oldStatusReference":"3","newStatusReference":"1"},{"oldStatusReference":"2","newStatusReference":"1"}`)
	equal(t, "cleared", resolutionOf(mei, "DEMO-1"), nil)
	change(2, `{"statusReference":"3"}`, "3", `{"oldStatusReference":"1","newStatusReference":"3"}`)
	for _, key := range []string{"DEMO-1", "DEMO-2"} {
		equal(t, key, resolutionOf(mei, key), "Done")
	}
}
