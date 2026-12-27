package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/issues"
)

func TestBulkCreateAndRead(t *testing.T) {
	t.Parallel()
	_, ada, _, noam, _ := newIssueSite(t)
	got := ada.want(201, "POST", issuePath+"/bulk", `{"issueUpdates":[`+newIssueBody("One")+`,{}]}`)
	equal(t, "created", got.at("issues", 0, "key"), "DEMO-1")
	equal(t, "bad row", got.at("errors", 0, "failedElementNumber"), float64(1))
	noam.want(400, "POST", issuePath+"/bulk", `{"issueUpdates":[]}`)
}

func bulkStep(t *testing.T, s *site) {
	t.Helper()
	if _, err := issues.BulkStep(t.Context(), s.db); err != nil {
		t.Fatal(err)
	}
}

const bulkPath = "/rest/api/3/bulk/"
const bulkJobs = "/rest/gidora/1/bulk"

func TestBulkJob(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	one := ada.want(201, "POST", issuePath, newIssueBody("One")).at("id").(string)
	ada.want(201, "POST", issuePath, newIssueBody("Two"))
	const watch = bulkPath + "issues/watch"
	body := `{"selectedIssueIdsOrKeys":["DEMO-1","DEMO-2","DEMO-99","` + one + `"]}`
	mei.want(400, "POST", watch, `{"selectedIssueIdsOrKeys":["\u0000"]}`)
	id := mei.want(201, "POST", watch, body).at("taskId").(string)
	mei.want(409, "POST", watch, body)
	task := "/rest/api/3/task/" + id
	ada.want(404, "GET", task, "")
	noam.want(404, "GET", bulkPath+"queue/"+id, "")
	ada.want(404, "POST", task+"/cancel", "")
	bulkStep(t, s)
	equal(t, "done", mei.want(200, "GET", bulkJobs, "").at(0, "done"), float64(1))
	mei.want(202, "POST", task+"/cancel", "")
	bulkStep(t, s)
	equal(t, "cancelled", mei.want(200, "GET", task, "").at("status"), "CANCELLED")
	equal(t, "watch stays", mei.want(200, "POST", issuePath+"/watching", `{"issueIds":["`+one+`"]}`).at("issuesIsWatching", one), true)
	id = noam.want(201, "POST", watch, body).at("taskId").(string)
	for range 4 {
		bulkStep(t, s)
	}
	equal(t, "hidden", noam.want(200, "GET", bulkPath+"queue/"+id, "").at("invalidOrInaccessibleIssueCount"), float64(4))
	equal(t, "no key", noam.want(200, "GET", bulkJobs, "").at(0, "failures", 0, "key"), "")
}

func TestBulkEditAndPermissions(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	const body = `{"selectedIssueIdsOrKeys":["DEMO-1"],"selectedActions":["labels"],"editedFieldsInput":{"labelsFields":[{"fieldId":"labels","bulkEditMultiSelectFieldOption":"ADD","labels":[{"name":"review"}]}]}}`
	mei.want(201, "POST", bulkPath+"issues/fields", body)
	bulkStep(t, s)
	got := mei.want(200, "POST", issuePath+"/bulkfetch", `{"issueIdsOrKeys":["DEMO-1","DEMO-99"],"fields":["labels"]}`)
	equal(t, "label", got.at("issues", 0, "fields", "labels", 0), "review")
	equal(t, "missing", got.at("issueErrors", 0, "errorMessage"), "Issue not found.")
	mei.want(201, "POST", bulkPath+"issues/delete", `{"selectedIssueIdsOrKeys":["DEMO-1"]}`)
	allow(ada, "2", "BROWSE_PROJECTS")
	bulkStep(t, s)
	equal(t, "denied", mei.want(200, "GET", bulkJobs, "").at(0, "failed"), float64(1))
	ada.want(200, "GET", issuePath+"/DEMO-1", "")
}

func TestBulkSummaries(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	smtp, emails := withMail(s)
	for _, name := range []string{"One", "Two"} {
		ada.want(201, "POST", issuePath, newIssueBody(name))
	}
	ada.want(201, "POST", bulkPath+"issues/fields", `{"selectedActions":["assignee"],"selectedIssueIdsOrKeys":["DEMO-1","DEMO-2"],"editedFieldsInput":{"singleSelectClearableUserPickerFields":[{"fieldId":"assignee","user":{"accountId":"`+s.mei+`"}}]}}`)
	bulkStep(t, s)
	unread(mei, 0)
	bulkStep(t, s)
	unread(mei, 1)
	got := mei.want(200, "GET", inbox, "")
	equal(t, "both", len(got.at("values", 0, "bulkIds").([]any)), 2)
	equal(t, "one email", deliver(s, emails, smtp), 1)
	if !strings.Contains(strings.ReplaceAll(smtp.Messages()[0].Data, "=\r\n", ""), "/search?jql") {
		t.Error("no search link")
	}
	moves := ada.want(200, "GET", bulkPath+"issues/transition?issueIdsOrKeys=DEMO-1,DEMO-2", "")
	move := fmt.Sprint(moves.at("availableTransitions", 0, "transitions", 0, "transitionId"))
	ada.want(201, "POST", bulkPath+"issues/transition", `{"sendBulkNotification":false,"bulkTransitionInputs":[{"transitionId":"`+move+`","selectedIssueIdsOrKeys":["DEMO-1","DEMO-2"]}]}`)
	bulkStep(t, s)
	bulkStep(t, s)
	equal(t, "moved", ada.want(200, "GET", bulkJobs, "").at(0, "done"), float64(2))
	unread(mei, 1)
	equal(t, "silent", deliver(s, emails, smtp), 0)
}

func TestBulkComponentsAndRules(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	key := r.issue("One")
	part := newComponent(r.ada, "DEMO", "Shop", "")
	r.rule(r.mei, "changed", "", labelled("unexpected"))
	for _, mode := range []string{"ADD", "REMOVE", "REPLACE"} {
		r.ada.want(201, "POST", bulkPath+"issues/fields", `{"selectedActions":["components"],"selectedIssueIdsOrKeys":["`+key+`"],"editedFieldsInput":{"multiselectComponents":{"fieldId":"components","bulkEditMultiSelectFieldOption":"`+mode+`","components":[{"componentId":`+part+`}]}}}`)
		bulkStep(t, r.site)
		want := "Shop"
		if mode == "REMOVE" {
			want = ""
		}
		equal(t, mode, parts(r.ada, key), want)
	}
	equal(t, "no rules", r.count("SELECT count(*) FROM automation_events"), 0)
}

func TestBulkVersions(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	one, two := newVersion(ada, "DEMO", "1.0", ""), newVersion(ada, "DEMO", "2.0", "")
	set := func(mode, version string) string {
		return `{"selectedActions":["fixVersions"],"selectedIssueIdsOrKeys":["DEMO-1"],"editedFieldsInput":{"multipleVersionPickerFields":[{"fieldId":"fixVersions","bulkEditMultiSelectFieldOption":"` + mode + `","versions":[{"versionId":"` + version + `"}]}]}}`
	}
	for _, step := range [][3]string{{"ADD", one, "1.0"}, {"ADD", two, "1.0, 2.0"}, {"REMOVE", one, "2.0"}, {"REPLACE", one, "1.0"}} {
		ada.want(201, "POST", bulkPath+"issues/fields", set(step[0], step[1]))
		bulkStep(t, s)
		var names []string
		for _, v := range ada.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "fixVersions").([]any) {
			names = append(names, v.(map[string]any)["name"].(string))
		}
		equal(t, step[0], strings.Join(names, ", "), step[2])
	}
	ada.want(400, "POST", bulkPath+"issues/fields", strings.Replace(set("ADD", one), `"fieldId":"fixVersions"`, `"fieldId":"summary"`, 1))
}

// One issue that always fails must not hold up the others, or other people.
func TestBulkUnexpectedFailure(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	id := ada.want(201, "POST", issuePath, newIssueBody("One")).at("id").(string)
	ada.want(201, "POST", issuePath, newIssueBody("Two"))
	if _, err := s.db.Exec(t.Context(), `CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'broken'; END $$;
		CREATE TRIGGER refuse BEFORE INSERT OR UPDATE ON issue_watchers FOR EACH ROW WHEN (NEW.issue_id = `+id+`) EXECUTE FUNCTION refuse()`); err != nil {
		t.Fatal(err)
	}
	mei.want(201, "POST", bulkPath+"issues/watch", `{"selectedIssueIdsOrKeys":["DEMO-1","DEMO-2"]}`)
	bulkStep(t, s)
	bulkStep(t, s)
	job := mei.want(200, "GET", bulkJobs, "")
	equal(t, "failed", job.at(0, "failed"), float64(1))
	equal(t, "done", job.at(0, "done"), float64(1))
	equal(t, "status", job.at(0, "status"), "COMPLETE")
}

func TestBulkDisabledAndExpired(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	task := mei.want(201, "POST", bulkPath+"issues/delete", `{"selectedIssueIdsOrKeys":["DEMO-1"]}`).at("taskId").(string)
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"active":false}`)
	bulkStep(t, s)
	ada.want(200, "GET", issuePath+"/DEMO-1", "")
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"active":true}`)
	mei = s.signIn("mei@example.com")
	equal(t, "cancelled", mei.want(200, "GET", bulkPath+"queue/"+task, "").at("status"), "CANCELLED")
	if _, err := s.db.Exec(t.Context(), `UPDATE bulk_jobs SET finished=now()-interval '15 days'`); err != nil {
		t.Fatal(err)
	}
	mei.want(404, "GET", bulkPath+"queue/"+task, "")
	bulkStep(t, s)
	var count int
	if err := s.db.QueryRow(t.Context(), "SELECT count(*) FROM bulk_items").Scan(&count); err != nil {
		t.Fatal(err)
	}
	equal(t, "expired", count, 0)
}

func TestBulkLimitsAndPrivacy(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Private"))
	tooMany := func(n int) string { return "[" + strings.Repeat(`"DEMO-1",`, n-1) + `"DEMO-1"]` }
	ada.want(400, "POST", bulkPath+"issues/watch", `{"selectedIssueIdsOrKeys":`+tooMany(1001)+"}")
	ada.want(400, "POST", issuePath+"/bulkfetch", `{"issueIdsOrKeys":`+tooMany(101)+"}")
	ada.want(400, "POST", issuePath+"/bulk", `{"issueUpdates":[`+strings.Repeat("{},", 50)+"{}]}")
	ada.want(400, "POST", bulkPath+"issues/fields", `{"selectedIssueIdsOrKeys":["DEMO-1"],"selectedActions":["summary"],"editedFieldsInput":{"singleLineTextFields":[{"fieldId":"summary","text":"a\u0000b"}]}}`)
	for _, key := range []string{"DEMO-1", "DEMO-99"} {
		got := noam.want(200, "POST", issuePath+"/bulkfetch", `{"issueIdsOrKeys":["`+key+`"]}`)
		equal(t, "no results", len(got.at("issues").([]any)), 0)
		equal(t, "missing", got.at("issueErrors", 0, "errorMessage"), "Issue not found.")
		fields := noam.want(200, "GET", bulkPath+"issues/fields?issueIdsOrKeys="+key, "")
		equal(t, "no fields", len(fields.at("fields").([]any)), 0)
	}
	task := mei.want(201, "POST", bulkPath+"issues/transition", `{"bulkTransitionInputs":[{"selectedIssueIdsOrKeys":["DEMO-1"],"transitionId":"unknown"}]}`).at("taskId").(string)
	bulkStep(t, s)
	equal(t, "visible", mei.want(200, "GET", bulkJobs, "").at(0, "failures", 0, "key"), "DEMO-1")
	ada.want(204, "DELETE", "/rest/gidora/1/project/DEMO/member/"+s.mei, "")
	equal(t, "now hidden", mei.want(200, "GET", bulkJobs, "").at(0, "failures", 0, "key"), "")
	equal(t, "no accessible errors", len(mei.want(200, "GET", bulkPath+"queue/"+task, "").at("failedAccessibleIssues").(map[string]any)), 0)
}

func TestBulkWatchAndDelete(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	id := ada.want(201, "POST", issuePath, newIssueBody("One")).at("id").(string)
	selection := `{"selectedIssueIdsOrKeys":["DEMO-1","demo-1","` + id + `","DEMO-99"]}`
	for _, action := range []string{"watch", "unwatch", "delete"} {
		c := mei
		if action == "delete" {
			c = ada
		}
		task := c.want(201, "POST", bulkPath+"issues/"+action, selection).at("taskId").(string)
		bulkStep(t, s)
		bulkStep(t, s)
		result := c.want(200, "GET", "/rest/api/3/task/"+task, "")
		equal(t, "aliases counted once", result.at("result", "done"), float64(1))
		equal(t, "one missing", result.at("result", "failed"), float64(1))
		if action != "delete" {
			check := mei.want(200, "POST", issuePath+"/watching", `{"issueIds":["`+id+`"]}`)
			equal(t, action, check.at("issuesIsWatching", id), action == "watch")
		}
	}
	ada.want(404, "GET", issuePath+"/DEMO-1", "")
}
