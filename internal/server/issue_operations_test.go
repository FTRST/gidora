package server

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestIssueOperations(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, noamID := newIssueSite(t)
	id := ada.want(201, "POST", issuePath, newIssueBody("Packages")).at("id").(string)
	cid := addComment(ada, "DEMO-1", "First")
	body := `{"ids":[` + cid + `,999999]}`
	const list = restPath + "/comment/list"
	equal(t, "comment", mei.want(200, "POST", list, body).at("values", 0, "id"), cid)
	equal(t, "private", noam.want(200, "POST", list, body).at("total"), float64(0))
	ada.want(400, "POST", list, `{"ids":[`+strings.Repeat("1,", 1000)+"2]}")
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Boxes"}}`)
	log := mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "").at("values", 0, "id").(string)
	byID := issuePath + "/DEMO-1/changelog/list"
	body = `{"changelogIds":[` + log + `]}`
	equal(t, "history", mei.want(200, "POST", byID, body).at("histories", 0, "id"), log)
	noam.want(404, "POST", byID, body)
	const bulk = restPath + "/changelog/bulkfetch"
	body = `{"issueIdsOrKeys":["DEMO-1","UNKNOWN-4"],"fieldIds":["summary"]}`
	equal(t, "filtered", mei.want(200, "POST", bulk, body).at("issueChangeLogs", 0, "issueId"), id)
	equal(t, "private", len(noam.want(200, "POST", bulk, body).at("issueChangeLogs").([]any)), 0)
	ada.want(400, "POST", bulk, `{"issueIdsOrKeys":[]}`)
	ada.want(400, "POST", bulk, `{"issueIdsOrKeys":["DEMO-1"],"maxResults":10001}`)
	ada.want(204, "PUT", oneIssue, `{"fields":{"summary":"Boxes again"}}`)
	page := `{"issueIdsOrKeys":["DEMO-1","DEMO-1"],"fieldIds":["summary"],"maxResults":1`
	first := mei.want(200, "POST", bulk, page+"}")
	second := mei.want(200, "POST", bulk, page+`,"nextPageToken":"`+first.at("nextPageToken").(string)+`"}`)
	equal(t, "next page", second.at("issueChangeLogs", 0, "changeHistories", 0, "items", 0, "toString"), "Boxes again")
	const match = restPath + "/jql/match"
	body = `{"issueIds":[` + id + `],"jqls":["project = DEMO","project ="]}`
	got := mei.want(200, "POST", match, body)
	equal(t, "match", len(got.at("matches", 0, "matchedIssues").([]any)), 1)
	equal(t, "invalid", len(got.at("matches", 1, "errors").([]any)), 1)
	equal(t, "invisible", len(noam.want(200, "POST", match, body).at("matches", 0, "matchedIssues").([]any)), 0)
	const picker = issuePath + "/picker?query=boxes"
	equal(t, "picker", mei.want(200, "GET", picker, "").at("sections", 0, "issues", 0, "key"), "DEMO-1")
	equal(t, "hidden", len(noam.want(200, "GET", picker, "").at("sections", 0, "issues").([]any)), 0)
	const sanitize = restPath + "/jql/sanitize"
	body = fmt.Sprintf(`{"queries":[{"query":"project = DEMO","accountId":%q}]}`, noamID)
	mei.want(403, "POST", sanitize, body)
	mei.want(400, "POST", sanitize, `{"queries":[{"query":"project=DEMO"},{"query":"project=DEMO"}]}`)
	invisible := noam.want(200, "POST", sanitize, `{"queries":[{"query":"project=DEMO"},{"query":"project=MISSING"}]}`)
	equal(t, "unknown and hidden", invisible.at("queries", 0, "errors", "errorMessages", 0), invisible.at("queries", 1, "errors", "errorMessages", 0))
	cleaned := ada.want(200, "POST", sanitize, body).at("queries", 0, "sanitizedQuery").(string)
	if strings.Contains(cleaned, "DEMO") {
		t.Fatal(cleaned)
	}
	mei.want(200, "POST", restPath+"/jql/autocompletedata", "{}")
	mei.want(400, "POST", match, `{"issueIds":[`+strings.Repeat("1,", 50)+`2],"jqls":[""]}`)
	ada.archive("DEMO-1")
	equal(t, "archived", len(mei.want(200, "GET", picker, "").at("sections", 0, "issues").([]any)), 0)
	equal(t, "archived", len(mei.want(200, "POST", match, `{"issueIds":[`+id+`],"jqls":[""]}`).at("matches", 0, "matchedIssues").([]any)), 0)
}

func TestArchiveDirectory(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _, files := newStorageSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Files"))
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	f, err := z.Create("notes.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write([]byte("abc")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	upload := func(data string) string {
		return filePath + ada.want(200, "POST", filesPath, form("files.zip", "application/zip", data)).at(0, "id").(string) + "/expand/"
	}
	path := upload(buf.String())
	equal(t, "entries", mei.want(200, "GET", path+"raw", "").at("totalEntryCount"), float64(1))
	mustMove(t, files)
	equal(t, "name in storage", mei.want(200, "GET", path+"raw", "").at("entries", 0, "name"), "notes.txt")
	equal(t, "file", mei.want(200, "GET", path+"human", "").at("name"), "files.zip")
	noam.want(404, "GET", path+"raw", "")
	ada.want(409, "GET", upload(buf.String()[:buf.Len()-1])+"raw", "")
	forged := bytes.Clone(buf.Bytes())
	forged[len(forged)-12] = 255
	forged[len(forged)-11] = 255
	ada.want(409, "GET", upload(string(forged))+"raw", "")
	unsafe := strings.ReplaceAll(buf.String(), "notes.txt", "../bad.sh")
	ada.want(409, "GET", upload(unsafe)+"human", "")
}

func TestWorkflowOperations(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	body := `{"workflows":[{"name":"Packing",` + graph + `}]}`
	validate := flows + "/create/validation"
	mei.want(403, "POST", validate, `{"payload":`+body+`}`)
	equal(t, "valid", len(ada.want(200, "POST", validate, `{"payload":`+body+`}`).at("errors").([]any)), 0)
	id := ada.want(200, "POST", flows+"/create", body).at("workflows", 0, "id").(string)
	ref := `{"workflowId":"` + id + `"`
	ada.want(200, "POST", flows+"/copy", ref+`,"workflowName":"Shipping"}`)
	const history = restPath + "/workflow/history"
	mei.want(403, "POST", history+"/list", ref+"}")
	equal(t, "stored", ada.want(200, "POST", history, ref+`,"version":1}`).at("workflows", 0, "name"), "Packing")
	update := `{"payload":{"workflows":[{"id":"` + id + `","version":{"versionNumber":1},` + graph + `}]}}`
	equal(t, "trial", len(ada.want(200, "POST", flows+"/update/validation", update).at("errors").([]any)), 0)
	ada.want(200, "PUT", "/rest/gidora/1/workflow/"+id+"/name", `{"version":1,"name":"Ready"}`)
	equal(t, "stale", ada.want(200, "POST", flows+"/update/validation", update).at("errors", 0, "level"), "ERROR")
	equal(t, "two versions", len(ada.want(200, "POST", history+"/list", ref+"}").at("entries").([]any)), 2)
	equal(t, "old name", ada.want(200, "POST", history, ref+`,"version":1}`).at("workflows", 0, "name"), "Packing")
	ada.want(204, "PUT", projectFlow, ref+"}")
	equal(t, "status", mei.want(200, "GET", restPath+"/status/Done", "").at("name"), "Done")
	noam.want(404, "GET", restPath+"/status/Done", "")
	mei.want(200, "GET", restPath+"/statuscategory/done", "")
}

func TestPrivateIssueOperations(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	restricted := l.add(l.mei, quiet)
	public := addComment(l.mei, "DEMO-1", "Visible")
	const list = restPath + "/comment/list"
	body := `{"ids":[` + restricted + "," + public + `]}`
	equal(t, "role", l.lea.want(200, "POST", list, body).at("total"), float64(2))
	equal(t, "member", l.noam.want(200, "POST", list, body).at("total"), float64(1))
	_, level := secureDemo(l.ada, `{"name":"Secret","members":[]}`)
	l.ada.want(204, "PUT", oneIssue, `{"fields":{"security":{"id":"`+level+`"}}}`)
	equal(t, "hidden issue", l.lea.want(200, "POST", list, body).at("total"), float64(0))
	equal(t, "hidden changes", len(l.lea.want(200, "POST", restPath+"/changelog/bulkfetch", named("DEMO-1")).at("issueChangeLogs").([]any)), 0)
	equal(t, "hidden suggestion", len(l.lea.want(200, "GET", issuePath+"/picker?query=DEMO", "").at("sections", 0, "issues").([]any)), 0)
}

func TestWorkflowLookups(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	project := ada.want(200, "GET", demoPath, "").at("id").(string)
	id := ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Packing",`+graph+`}]}`).at("workflows", 0, "id").(string)
	const schemes = restPath + "/workflowscheme"
	scheme := fmt.Sprint(ada.want(201, "POST", schemes, `{"name":"Pair","issueTypeMappings":{"1":"Packing"}}`).at("id"))
	ada.want(204, "PUT", schemes+"/project", `{"workflowSchemeId":"`+scheme+`","projectId":"`+project+`"}`)
	path := restPath + "/workflow/" + id
	equal(t, "project", ada.want(200, "GET", path+"/projectUsages", "").at("projects", "values", 0, "id"), project)
	equal(t, "scheme", ada.want(200, "GET", path+"/workflowSchemes", "").at("workflowSchemes", "values", 0, "id"), scheme)
	suffix := "/project/" + project + "/issueTypeUsages"
	equal(t, "override", ada.want(200, "GET", path+suffix, "").at("issueTypes", "values", 0, "id"), "1")
	noam.want(404, "GET", path+suffix, "")
	mei.want(403, "GET", path+suffix, "")
	const statuses = restPath + "/statuses"
	mei.want(400, "GET", statuses+"/1/projectUsages?maxResults=201", "")
	equal(t, "private", len(noam.want(200, "GET", statuses+"/1/projectUsages", "").at("projects", "values").([]any)), 0)
	equal(t, "status", mei.want(200, "GET", statuses+"/byNames?name=Done&projectId="+project, "").at(0, "name"), "Done")
	noam.want(404, "GET", statuses+"/1"+suffix, "")
	ada.want(200, "GET", statuses+"/1/workflowUsages", "")
	equal(t, "rules", ada.want(200, "GET", flows+"/capabilities?projectId="+project+"&issueTypeId=1", "").at("editorScope"), "GLOBAL")
	body := `{"projectId":"` + project + `","issueTypeIds":["1"]}`
	equal(t, "preview", ada.want(200, "POST", flows+"/preview", body).at("workflows", 0, "id"), id)
	noam.want(404, "POST", flows+"/preview", body)
}

func TestWorkflowVersionRetention(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	id := ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Packing",`+graph+`}]}`).at("workflows", 0, "id").(string)
	for version := 1; version <= 20; version++ {
		ada.want(200, "PUT", "/rest/gidora/1/workflow/"+id+"/name", fmt.Sprintf(`{"version":%d,"name":"Revision %d"}`, version, version))
	}
	const history = restPath + "/workflow/history"
	ref := `{"workflowId":"` + id + `"`
	entries := ada.want(200, "POST", history+"/list", ref+"}")
	equal(t, "versions retained", len(entries.at("entries").([]any)), 20)
	equal(t, "latest version", entries.at("entries", 0, "workflowVersion"), float64(21))
	ada.want(404, "POST", history, ref+`,"version":1}`)
	ada.want(204, "DELETE", restPath+"/workflow/"+id, "")
	equal(t, "cascade", s.scalar("SELECT count(*) FROM workflow_history WHERE workflow_id=$1", id), 0)
}
