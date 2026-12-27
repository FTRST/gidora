package server

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

const (
	velocityPath = "/rest/gidora/1/project/DEMO/velocity"
	historyPath  = "/rest/gidora/1/project/DEMO/status-history"
)

func progressPath(filter string) string { return "/rest/gidora/1/filter/" + filter + "/progress" }

func period(path, from, to, zone string) string {
	return path + "?" + url.Values{"from": {from}, "to": {to}, "timeZone": {zone}}.Encode()
}

// lastDays is the period of n days until today, in the zone of noonZone.
func (s *site) lastDays(path string, n int) string {
	s.t.Helper()
	name, zone := s.noonZone()
	today := s.now().In(zone)
	return period(path, today.AddDate(0, 0, 1-n).Format(time.DateOnly), today.Format(time.DateOnly), name)
}

// velocityText writes what was planned and finished in each sprint.
func velocityText(r reply) string {
	r.t.Helper()
	out := []string{}
	for _, value := range r.at("sprints").([]any) {
		v := value.(map[string]any)
		out = append(out, fmt.Sprintf("%v: %s, %s", v["sprint"].(map[string]any)["name"], workText(v["planned"]), workText(v["finished"])))
	}
	return strings.Join(out, " | ")
}

// countsText writes the numbers of each status or category by day.
func countsText(r reply, list, name string) string {
	r.t.Helper()
	out := []string{}
	for _, value := range r.at(list).([]any) {
		line := value.(map[string]any)
		out = append(out, fmt.Sprint(line[name], line["counts"]))
	}
	return strings.Join(out, " ")
}

// progressDays writes how many issues were created and finished on each day.
func progressDays(r reply) string {
	r.t.Helper()
	out := []string{}
	for _, value := range r.at("days").([]any) {
		day := value.(map[string]any)
		out = append(out, fmt.Sprintf("%v+%v", day["created"], day["finished"]))
	}
	return strings.Join(out, " ")
}

func (p planner) close(sprint string) {
	p.site.t.Helper()
	p.want(200, "POST", sprintPath+"/"+sprint, `{"state":"closed"}`)
}

func TestVelocity(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	useEstimates(ada)
	name, _ := s.noonZone()
	equal(t, "no sprints", velocityText(mei.want(200, "GET", velocityPath, "")), "")
	mei.issues(6)
	p := mei.planner()
	for issue, value := range map[string]string{"DEMO-1": "0.1", "DEMO-2": "5", "DEMO-3": "0.2", "DEMO-4": "2"} {
		p.setEstimate(issue, value)
	}
	first, second := p.create("Week 1"), p.create("Week 2")
	mei.moveIssue("DEMO-3", "3") // Finished before the start counts in both.
	p.add(first, "DEMO-1", "DEMO-2", "DEMO-3", "DEMO-6")
	p.startUntil(first, 5)
	equal(t, "only an active one", velocityText(mei.want(200, "GET", velocityPath, "")), "")
	s.dayPasses()
	p.toBacklog("DEMO-6")
	p.add(first, "DEMO-4")
	p.setEstimate("DEMO-4", "3")
	mei.moveIssue("DEMO-1", "3")
	mei.moveIssue("DEMO-4", "3")
	p.close(first)
	s.dayPasses()

	// The unfinished one goes on, and a finished one is opened again.
	mei.moveIssue("DEMO-1", "1")
	p.add(second, "DEMO-1", "DEMO-2", "DEMO-5")
	p.startUntil(second, 5)
	s.dayPasses()
	mei.moveIssue("DEMO-2", "3")
	mei.moveIssue("DEMO-5", "3")
	p.close(second)
	s.dayPasses()
	p.setEstimate("DEMO-2", "100")
	mei.moveIssue("DEMO-5", "1")

	const both = "Week 1: 4=5.3-1, 3=3.3-0 | Week 2: 3=5.1-1, 2=5-1"
	got := mei.want(200, "GET", velocityPath, "")
	equal(t, "both", velocityText(got), both)
	equal(t, "guessed", got.at("guessed"), false)
	// The reports of the sprints say the same.
	for n, sprint := range []string{first, second} {
		report := mei.want(200, "GET", reportPath(sprint, name), "")
		equal(t, "finished in "+sprint, workText(got.at("sprints", n, "finished")), workText(report.at("totals", "finished")))
		planned := report.at("atStart", "open", "issues").(float64) + report.at("atStart", "finished", "issues").(float64)
		equal(t, "planned in "+sprint, got.at("sprints", n, "planned", "issues"), planned)
	}
	equal(t, "by former key or ID", velocityText(mei.want(200, "GET", strings.Replace(velocityPath, "DEMO", projectNumber(ada, "DEMO"), 1), "")), both)

	noam.want(404, "GET", velocityPath, "")
	s.anonymous().want(401, "GET", velocityPath, "")
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+noamID+`"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"security":{"id":"`+level+`"}}}`)
	equal(t, "hidden", velocityText(mei.want(200, "GET", velocityPath, "")), "Week 1: 3=0.3-1, 3=3.3-0 | Week 2: 2=0.1-1, 1=0-1")

	ada.want(204, "PUT", estimationPath, `{"fieldId":null}`)
	plain := mei.want(200, "GET", velocityPath, "")
	equal(t, "field", plain.at("field"), nil)
	equal(t, "without estimates", velocityText(plain), "Week 1: 3, 3 | Week 2: 2, 1")

	ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	ada.want(404, "GET", velocityPath, "")
}

func TestVelocityOfOldSprints(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	mei.issues(1)
	p := mei.planner()
	for n := range 12 {
		sprint := p.create(fmt.Sprint("Week ", n+1))
		p.add(sprint, "DEMO-1")
		p.startUntil(sprint, 5)
		p.close(sprint)
	}
	got := mei.want(200, "GET", velocityPath, "")
	equal(t, "at most ten", len(got.at("sprints").([]any)), 10)
	equal(t, "the last ten, oldest first", got.at("sprints", 0, "sprint", "name"), "Week 3")

	// As if they came with an import, which can lack dates and end several at once.
	s.exec("DELETE FROM sprints WHERE name NOT IN ('Week 9', 'Week 10', 'Week 11', 'Week 12')")
	s.exec("UPDATE sprints SET started_at = NULL, start_at = '2020-01-01Z', completed_at = '2030-01-01Z'")
	s.exec("UPDATE sprints SET start_at = NULL WHERE name = 'Week 10'")
	s.exec("UPDATE sprints SET start_at = completed_at WHERE name = 'Week 11'")
	s.exec("UPDATE sprints SET completed_at = NULL WHERE name = 'Week 12'")
	s.exec("DELETE FROM issue_changes")
	s.exec("DELETE FROM sprint_issues")
	s.exec("UPDATE issues SET sprint_id = (SELECT id FROM sprints WHERE name = 'Week 9'), in_backlog = false, created_at = '2019-01-01Z'")
	equal(t, "what isn't known", velocityText(mei.want(200, "GET", velocityPath, "")), "Week 12: none, none | Week 9: 1, 0 | Week 10: none, 0 | Week 11: none, 0")
	s.exec("INSERT INTO jira_originals SELECT id, '{}' FROM issues")
	equal(t, "guessed", mei.want(200, "GET", velocityPath, "").at("guessed"), true)
}

func TestStatusHistory(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	name, zone := s.noonZone()
	review := s.addStatus("Review", "indeterminate", 5)
	newTask(mei, "DEMO", "Story", "")
	newTask(mei, "DEMO", "Sub-task", under("DEMO-1"))
	s.dayPasses()
	mei.moveIssue("DEMO-1", review)
	newTask(mei, "DEMO", "Epic", "")
	s.dayPasses()
	mei.moveIssue("DEMO-2", review)
	mei.moveIssue("DEMO-3", "3")
	// Within a day: no trace.
	mei.moveIssue("DEMO-3", "2")
	mei.moveIssue("DEMO-3", "3")

	got := mei.want(200, "GET", s.lastDays(historyPath, 4), "")
	equal(t, "categories", countsText(got, "categories", "category"), "new[0 2 2 0] indeterminate[0 0 1 2] done[0 0 0 1]")
	equal(t, "statuses", countsText(got, "statuses", "name"), "To Do[0 2 2 0] Done[0 0 0 1] Review[0 0 1 2]")
	equal(t, "last day", got.at("days", 3), s.now().In(zone).Format(time.DateOnly))
	equal(t, "guessed", got.at("guessed"), false)

	// Later days don't exist yet.
	today := s.now().In(zone)
	day := func(n int) string { return today.AddDate(0, 0, n).Format(time.DateOnly) }
	got = mei.want(200, "GET", period(historyPath, day(0), day(5), name), "")
	equal(t, "today", countsText(got, "categories", "category"), "new[0] indeterminate[2] done[1]")
	got = mei.want(200, "GET", period(historyPath, day(2), day(5), name), "")
	equal(t, "future", countsText(got, "categories", "category")+countsText(got, "statuses", "name"), "new[] indeterminate[] done[]")

	// A new name for all days, and a new category from its day on.
	const statuses = "/rest/api/3/statuses"
	s.dayPasses()
	ada.want(204, "PUT", statuses, `{"statuses":[{"id":"`+review+`","name":"Checked","statusCategory":"DONE"}]}`)
	got = mei.want(200, "GET", s.lastDays(historyPath, 4), "")
	equal(t, "categories of the time", countsText(got, "categories", "category"), "new[2 2 0 0] indeterminate[0 1 2 0] done[0 0 1 3]")
	equal(t, "renamed", countsText(got, "statuses", "name"), "To Do[2 2 0 0] Done[0 0 1 1] Checked[0 1 2 2]")

	// Rights of today, for the past too.
	noam.want(404, "GET", s.lastDays(historyPath, 4), "")
	s.anonymous().want(401, "GET", s.lastDays(historyPath, 4), "")
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+noamID+`"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-3", `{"fields":{"security":{"id":"`+level+`"}}}`)
	got = mei.want(200, "GET", s.lastDays(historyPath, 4), "")
	equal(t, "without the hidden one", countsText(got, "statuses", "name"), "To Do[2 1 0 0] Checked[0 1 2 2]")

	id := projectNumber(ada, "DEMO")
	ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	ada.want(404, "GET", s.lastDays(historyPath, 4), "")
	ada.want(200, "POST", "/rest/api/3/project/"+id+"/restore", "")
	// Server administrators see every level.
	equal(t, "restored", countsText(ada.want(200, "GET", s.lastDays(historyPath, 2), ""), "statuses", "name"), "Done[1 1] Checked[2 2]")
}

func TestStatusHistoryOfDeletedStatuses(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	const statuses = "/rest/api/3/statuses"
	waiting := ada.want(200, "POST", statuses, `{"scope":{"type":"GLOBAL"},"statuses":[{"name":"Waiting","statusCategory":"IN_PROGRESS"}]}`).at(0, "id").(string)
	remap := func(version int, from, to string) {
		t.Helper()
		id := ada.want(200, "GET", projectFlow, "").at("workflowId").(string)
		ada.want(200, "POST", flows+"/update", fmt.Sprintf(`{"workflows":[{"id":%q,"version":{"versionNumber":%d},
			"statuses":[{"statusReference":%q}],"transitions":[{"id":"9","name":"Begin","type":"INITIAL","toStatusReference":%q}],
			"defaultStatusMappings":[{"oldStatusReference":%q,"newStatusReference":%q}]}]}`, id, version, to, to, from, to))
	}
	mei.issues(1)
	remap(1, "1", waiting)
	s.dayPasses()
	remap(2, waiting, "1")
	ada.want(204, "DELETE", statuses+"?id="+waiting, "")
	got := mei.want(200, "GET", s.lastDays(historyPath, 2), "")
	equal(t, "deleted", countsText(got, "statuses", "name"), "To Do[0 1] Waiting[1 0]")
	equal(t, "its category", countsText(got, "categories", "category"), "new[0 1] indeterminate[1 0] done[0 0]")

	// Deleted before Gidora kept categories.
	s.exec("DELETE FROM status_categories WHERE status_id = $1::integer", waiting)
	got = mei.want(200, "GET", s.lastDays(historyPath, 2), "")
	equal(t, "no category", countsText(got, "categories", "category"), "new[0 1] indeterminate[0 0] done[0 0] unknown[1 0]")

	// An import knows only names of some.
	s.exec(`UPDATE issue_changes SET items = '[{"field":"status","fromString":"Old name","to":"1","toString":"To Do"}]' WHERE items @> '[{"field":"status"}]'`)
	got = mei.want(200, "GET", s.lastDays(historyPath, 2), "")
	equal(t, "only a name", countsText(got, "statuses", "name"), "To Do[0 1] Old name[1 0]")
	equal(t, "no ID", got.at("statuses", 1, "id"), nil)
}

func TestReportPeriods(t *testing.T) {
	t.Parallel()
	_, _, mei, _, _ := newIssueSite(t)
	_, id := mei.saveFilter("All", "")
	for _, path := range []string{historyPath, progressPath(id)} {
		equal(t, "400 days", len(mei.want(200, "GET", period(path, "2025-01-01", "2026-02-04", "UTC"), "").at("days").([]any)), 400)
		for _, bad := range []struct{ from, to, zone, field string }{
			{"2025-01-01", "2026-02-05", "UTC", "to"}, {"2025-01-02", "2025-01-01", "UTC", "to"}, {"", "2025-01-01", "UTC", "from"},
			{"2025-02-30", "2025-03-01", "UTC", "from"}, {"2025-01-01", "2025-01-01", "", "timeZone"}, {"2025-01-01", "2025-01-01", "Mars/Base", "timeZone"},
		} {
			got := mei.want(400, "GET", period(path, bad.from, bad.to, bad.zone), "")
			if got.at("errors", bad.field) == nil {
				t.Errorf("%s: %v gives %v", path, bad, got.body)
			}
		}
	}
}

func TestFilterProgress(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	mei.issues(4)
	mei.moveIssue("DEMO-1", "3") // Created and finished on one day.
	mei.moveIssue("DEMO-2", "3")
	s.dayPasses()
	mei.moveIssue("DEMO-1", "1") // Opened again,
	mei.moveIssue("DEMO-3", "3") // and one that is finished for an hour.
	mei.moveIssue("DEMO-3", "1")
	s.dayPasses()
	mei.issues(1)
	mei.moveIssue("DEMO-1", "3")

	path, id := mei.saveFilter("All", "")
	report := progressPath(id)
	got := mei.want(200, "GET", s.lastDays(report, 4), "")
	equal(t, "all", progressDays(got), "0+0 4+2 0+0 1+1")
	equal(t, "name", got.at("name"), "All")
	equal(t, "guessed", got.at("guessed"), false)
	equal(t, "what was before", progressDays(mei.want(200, "GET", s.lastDays(report, 2), "")), "0+0 1+1")

	noam.want(404, "GET", s.lastDays(report, 4), "")
	ada.want(404, "GET", s.lastDays(report, 4), "")
	s.anonymous().want(401, "GET", s.lastDays(report, 4), "")
	mei.want(404, "GET", s.lastDays(progressPath("999999"), 4), "")
	mei.want(404, "GET", s.lastDays(progressPath("x"), 4), "")

	query := func(jql string) { mei.want(200, "PUT", path, fmt.Sprintf(`{"name":"All","jql":%q}`, jql)) }
	query("key = DEMO-1 OR key = DEMO-5 ORDER BY created")
	equal(t, "with OR and an order", progressDays(mei.want(200, "GET", s.lastDays(report, 4), "")), "0+0 1+1 0+0 1+1")

	// Everyone gets the issues that they can see, and currentUser() is whoever looks.
	mei.shareWith(path, everyone)
	query("reporter = currentUser()")
	equal(t, "mine", progressDays(mei.want(200, "GET", s.lastDays(report, 4), "")), "0+0 4+2 0+0 1+1")
	equal(t, "Ada's", progressDays(ada.want(200, "GET", s.lastDays(report, 4), "")), "0+0 0+0 0+0 0+0")
	query("")
	equal(t, "another project", progressDays(noam.want(200, "GET", s.lastDays(report, 4), "")), "0+0 0+0 0+0 0+0")
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+noamID+`"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"security":{"id":"`+level+`"}}}`)
	equal(t, "without the hidden one", progressDays(mei.want(200, "GET", s.lastDays(report, 4), "")), "0+0 3+1 0+0 1+1")

	// A status that counts as finished from today on.
	ada.want(204, "PUT", "/rest/api/3/statuses", `{"statuses":[{"id":"1","name":"To Do","statusCategory":"DONE"}]}`)
	equal(t, "new category", progressDays(mei.want(200, "GET", s.lastDays(report, 4), "")), "0+0 3+1 0+0 1+4")

	// Several projects, until one goes to the trash.
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"MORE","name":"More"}`)
	ada.want(201, "POST", issuePath, strings.Replace(newIssueBody("Else"), "DEMO", "MORE", 1))
	_, own := ada.saveFilter("Everything", "assignee IS EMPTY OR assignee IN membersOf(gidora-users)")
	equal(t, "two projects", progressDays(ada.want(200, "GET", s.lastDays(progressPath(own), 1), "")), "2+5")
	ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	equal(t, "one in the trash", progressDays(ada.want(200, "GET", s.lastDays(progressPath(own), 1), "")), "1+1")
}

// One message for all cases, which names nothing.
func TestProgressOfFiltersThatCannotRun(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"HUSH","name":"Hush"}`)
	path, id := ada.saveFilter("Mixed", "")
	ada.shareWith(path, everyone)
	report := s.lastDays(progressPath(id), 2)
	mei.want(200, "GET", report, "")
	var said any
	for _, query := range []string{"project = HUSH OR type = Task", "project = GONE", "assignee IN membersOf(gidora-users)"} {
		ada.want(200, "PUT", path, fmt.Sprintf(`{"name":"Mixed","jql":%q}`, query))
		got := mei.want(400, "GET", report, "").at("errors", "filter")
		if said == nil {
			said = got
		}
		equal(t, query, got, said)
	}
	if said == nil || strings.Contains(strings.ToLower(fmt.Sprint(said)), "hush") {
		t.Errorf("the message is %v", said)
	}
	// Their own filter can break too.
	path, id = mei.saveFilter("Demo", "project = DEMO")
	report = s.lastDays(progressPath(id), 2)
	mei.want(200, "GET", report, "")
	ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	equal(t, "own", mei.want(400, "GET", report, "").at("errors", "filter"), said)
}

func TestProgressOfAnImport(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	mei.issues(2)
	mei.moveIssue("DEMO-1", "3")
	_, id := mei.saveFilter("All", "")
	s.exec(`DELETE FROM issue_changes`)
	s.exec(`INSERT INTO jira_originals SELECT id, '{}' FROM issues`)
	s.exec(`UPDATE issues SET created_at = '2020-01-01T12:00Z'`)
	s.exec(`UPDATE projects SET created_at = clock_timestamp() WHERE key = 'DEMO'`)
	got := mei.want(200, "GET", period(progressPath(id), "2020-01-01", "2020-01-02", "UTC"), "")
	equal(t, "at its creation", progressDays(got), "2+1 0+0")
	equal(t, "guessed", got.at("guessed"), true)
	equal(t, "nothing guessed later", mei.want(200, "GET", period(progressPath(id), "2020-01-02", "2020-01-03", "UTC"), "").at("guessed"), false)
	equal(t, "statuses", mei.want(200, "GET", period(historyPath, "2020-01-01", "2020-01-02", "UTC"), "").at("guessed"), true)
}
