package server

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func reportPath(sprint, zone string) string {
	return "/rest/gidora/1/sprint/" + sprint + "/report?timeZone=" + strings.ReplaceAll(zone, "+", "%2B")
}

// noonZone names a time zone where it's about noon, so that no day ends during a test.
func (s *site) noonZone() (string, *time.Location) {
	s.t.Helper()
	name := fmt.Sprintf("Etc/GMT%+d", s.now().UTC().Hour()-12)
	zone, err := time.LoadLocation(name)
	if err != nil {
		s.t.Fatal(err)
	}
	return name, zone
}

// dayPasses moves everything that happened so far to a day earlier.
func (s *site) dayPasses() {
	s.t.Helper()
	const day = " - interval '24 hours'"
	s.exec("UPDATE issue_changes SET created_at = created_at" + day)
	s.exec("UPDATE issues SET created_at = created_at" + day)
	s.exec("UPDATE status_categories SET since = since" + day)
	s.exec("UPDATE sprints SET started_at = started_at" + day + ", start_at = start_at" + day + ", end_at = end_at" + day + ", completed_at = completed_at" + day)
}

func (p planner) startUntil(sprint string, days int) {
	p.site.t.Helper()
	now := p.site.now()
	p.want(200, "POST", sprintPath+"/"+sprint, fmt.Sprintf(`{"state":"active","startDate":%q,"endDate":%q}`,
		now.Format(time.RFC3339), now.AddDate(0, 0, days).Format(time.RFC3339)))
}

func (p planner) toBacklog(issue string) {
	p.site.t.Helper()
	p.want(204, "POST", fmt.Sprintf("/rest/agile/1.0/backlog/%v/issue", p.id), `{"issues":["`+issue+`"]}`)
}

// workText writes issues, their estimate and how many have none.
func workText(value any) string {
	w, ok := value.(map[string]any)
	if !ok {
		return "none"
	}
	if w["estimate"] == nil {
		return fmt.Sprint(w["issues"])
	}
	return fmt.Sprintf("%v=%v-%v", w["issues"], w["estimate"], w["missing"])
}

func progressText(value any) string {
	p, ok := value.(map[string]any)
	if !ok {
		return "later"
	}
	return workText(p["open"]) + " " + workText(p["finished"])
}

func daysText(r reply) string {
	r.t.Helper()
	out := []string{progressText(r.at("atStart"))}
	for _, day := range r.at("days").([]any) {
		out = append(out, progressText(day.(map[string]any)["progress"]))
	}
	return strings.Join(out, " | ")
}

func outcomesText(r reply) string {
	r.t.Helper()
	out := []string{}
	for _, value := range r.at("issues").([]any) {
		i := value.(map[string]any)
		text := fmt.Sprint(i["key"], " ", i["outcome"])
		if i["added"] == true {
			text += " added"
		}
		if i["estimate"] != nil {
			text += fmt.Sprint(" ", i["estimate"])
		}
		out = append(out, text)
	}
	return strings.Join(out, ", ")
}

func TestSprintReport(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	useEstimates(ada)
	name, zone := s.noonZone()
	mei.issues(7)
	p := mei.planner()
	for issue, value := range map[string]string{"DEMO-1": "3", "DEMO-2": "5", "DEMO-3": "0.1", "DEMO-4": "0.2", "DEMO-6": "1"} {
		p.setEstimate(issue, value)
	}
	sprint := p.create("Week 1")
	path := reportPath(sprint, name)
	equal(t, "before", mei.want(200, "GET", path, "").at("noBurndown"), "notStarted")
	p.add(sprint, "DEMO-1", "DEMO-2", "DEMO-3", "DEMO-7")
	p.toBacklog("DEMO-7") // before it began
	mei.moveIssue("DEMO-3", "3")
	p.startUntil(sprint, 5)
	first := s.now().In(zone)
	s.dayPasses()

	p.add(sprint, "DEMO-4")
	mei.moveIssue("DEMO-1", "3")
	s.dayPasses()

	p.toBacklog("DEMO-2")
	p.add(sprint, "DEMO-5", "DEMO-6")
	s.dayPasses()

	p.toBacklog("DEMO-6")
	p.setEstimate("DEMO-4", "0.3")
	mei.moveIssue("DEMO-4", "3")
	// Within a day: no trace.
	p.add(sprint, "DEMO-7")
	p.toBacklog("DEMO-7")

	const history = "2=8-0 1=0.1-0 | 2=8-0 1=0.1-0 | 2=5.2-0 2=3.1-0 | 3=1.2-1 2=3.1-0 | 1=0-1 3=3.4-0 | later | later"
	active := mei.want(200, "GET", path, "")
	equal(t, "active", daysText(active), history)
	equal(t, "recorded", active.at("recorded"), true)
	equal(t, "guessed", active.at("guessed"), false)
	equal(t, "first day", active.at("days", 0, "day"), first.AddDate(0, 0, -3).Format(time.DateOnly))
	equal(t, "planned day", active.at("plannedDay"), first.AddDate(0, 0, 2).Format(time.DateOnly))
	equal(t, "no lists yet", active.at("issues"), nil)
	equal(t, "project", active.at("projectKey"), "DEMO")

	mei.want(200, "POST", sprintPath+"/"+sprint, `{"state":"closed"}`)
	s.dayPasses()
	// What happens later changes nothing.
	mei.moveIssue("DEMO-1", "1")
	mei.moveIssue("DEMO-5", "3")
	p.setEstimate("DEMO-5", "9")
	next := p.create("Week 2")
	p.add(next, "DEMO-4", "DEMO-5")
	closed := mei.want(200, "GET", path, "")
	equal(t, "closed", daysText(closed), history)
	const outcomes = "DEMO-1 finished 3, DEMO-2 removed 5, DEMO-3 finished 0.1, DEMO-4 finished added 0.3, DEMO-5 unfinished added, DEMO-6 removed added 1"
	equal(t, "outcomes", outcomesText(closed), outcomes)
	totals := func(r reply) string {
		var out []string
		for _, part := range []string{"finished", "unfinished", "added", "removed"} {
			out = append(out, workText(r.at("totals", part)))
		}
		return strings.Join(out, " | ")
	}
	equal(t, "totals", totals(closed), "3=3.4-0 | 1=0-1 | 3=1.3-1 | 2=6-0")

	// Rights of today, without a word about what is hidden.
	noam.want(404, "GET", path, "")
	s.anonymous().want(401, "GET", path, "")
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+noamID+`"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"security":{"id":"`+level+`"}}}`)
	hidden := mei.want(200, "GET", path, "")
	equal(t, "hidden", daysText(hidden), strings.NewReplacer("2=8-0", "1=3-0", "2=5.2-0", "1=0.2-0").Replace(history))
	equal(t, "hidden outcomes", outcomesText(hidden), strings.Replace(outcomes, "DEMO-2 removed 5, ", "", 1))
	equal(t, "hidden totals", totals(hidden), "3=3.4-0 | 1=0-1 | 3=1.3-1 | 1=1-0")
	equal(t, "hidden note", hidden.at("guessed"), false)

	// Without estimates there are only numbers of issues.
	ada.want(204, "PUT", estimationPath, `{"fieldId":null}`)
	plain := mei.want(200, "GET", path, "")
	equal(t, "field", plain.at("field"), nil)
	equal(t, "plain", daysText(plain), "1 1 | 1 1 | 1 2 | 3 2 | 1 3 | later | later")

	ada.want(204, "DELETE", sprintPath+"/"+sprint, "")
	mei.want(404, "GET", path, "")
}

func TestSprintReportInput(t *testing.T) {
	t.Parallel()
	_, _, mei, _, _ := newIssueSite(t)
	p := mei.planner()
	sprint := p.create("Week 1")
	for _, zone := range []string{"", "Local", "Mars/Base", "../etc/passwd"} {
		mei.want(400, "GET", reportPath(sprint, zone), "")
	}
	mei.want(400, "GET", "/rest/gidora/1/sprint/"+sprint+"/report", "")
	mei.want(404, "GET", reportPath("999999", "UTC"), "")
	mei.want(404, "GET", reportPath("x", "UTC"), "")
}

// The moment of starting counts, and the start date only if nobody knows it.
func TestSprintReportStart(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	name, zone := s.noonZone()
	mei.issues(2)
	p := mei.planner()
	sprint := p.create("Week 1")
	path := reportPath(sprint, name)
	p.add(sprint, "DEMO-1")
	s.dayPasses()
	p.startUntil(sprint, 3)
	s.dayPasses()
	p.add(sprint, "DEMO-2")
	today := s.now().In(zone)
	day := func(n int) string { return today.AddDate(0, 0, n).Format(time.DateOnly) }

	// Someone edits the date.
	mei.want(200, "POST", sprintPath+"/"+sprint, `{"startDate":"`+today.AddDate(0, 0, 1).Format(time.RFC3339)+`"}`)
	mei.want(200, "POST", sprintPath+"/"+sprint, `{"goal":"Another"}`)
	got := mei.want(200, "GET", path, "")
	equal(t, "edited", daysText(got), "1 0 | 1 0 | 2 0 | later | later")
	equal(t, "still recorded", got.at("recorded"), true)
	equal(t, "first day", got.at("days", 0, "day"), day(-1))

	// A sprint from before the moment was kept.
	s.exec("UPDATE sprints SET started_at = NULL")
	got = mei.want(200, "GET", path, "")
	equal(t, "future start date", got.at("noBurndown"), "unknown")
	equal(t, "no start", got.at("start"), nil)
	mei.want(200, "POST", sprintPath+"/"+sprint, `{"startDate":"`+today.Add(-time.Hour).Format(time.RFC3339)+`"}`)
	got = mei.want(200, "GET", path, "")
	equal(t, "start date", daysText(got), "1 0 | 2 0 | later | later")
	equal(t, "not recorded", got.at("recorded"), false)

	// Too long because of the plan only.
	mei.want(200, "POST", sprintPath+"/"+sprint, `{"endDate":"`+today.AddDate(2, 0, 0).Format(time.RFC3339)+`"}`)
	mei.want(200, "POST", sprintPath+"/"+sprint, `{"state":"closed"}`)
	got = mei.want(200, "GET", path, "")
	equal(t, "too long", got.at("noBurndown"), "tooLong")
	equal(t, "too long, days", len(got.at("days").([]any)), 0)
	equal(t, "too long, issues", outcomesText(got), "DEMO-1 unfinished, DEMO-2 unfinished added")

	// Imports can lack dates.
	s.exec("UPDATE sprints SET start_at = NULL")
	got = mei.want(200, "GET", path, "")
	equal(t, "no start date", got.at("noBurndown"), "unknown")
	equal(t, "nobody knows what was added", outcomesText(got), "DEMO-1 unfinished, DEMO-2 unfinished")
	equal(t, "no total of added", got.at("totals", "added"), nil)
	s.exec("UPDATE sprints SET completed_at = NULL")
	got = mei.want(200, "GET", path, "")
	equal(t, "no end", got.at("noBurndown"), "unknown")
	equal(t, "no lists", got.at("issues"), nil)
}

func TestSprintReportOfAnImport(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	mei.issues(1)
	p := mei.planner()
	sprint := p.create("Week 1")
	mei.moveIssue("DEMO-1", "3")
	// As if a closed sprint with one issue came with an import that ended now.
	s.exec(`DELETE FROM issue_changes`)
	s.exec(`INSERT INTO jira_originals SELECT id, '{}' FROM issues`)
	s.exec(`UPDATE issues SET created_at = '2020-01-01Z'`)
	s.exec(`UPDATE sprints SET state = 'closed', start_at = '2020-02-03T08:00Z', end_at = '2020-02-05T08:00Z', completed_at = '2020-02-05T00:00Z' WHERE id = $1::bigint`, sprint)
	s.exec(`INSERT INTO sprint_issues SELECT id, $1::bigint, true FROM issues`, sprint)
	s.exec(`UPDATE projects SET created_at = clock_timestamp() WHERE key = 'DEMO'`)
	got := mei.want(200, "GET", reportPath(sprint, "UTC"), "")
	// It ended with the 4th, so the planned 5th has no numbers.
	equal(t, "days", daysText(got), "0 1 | 0 1 | 0 1 | later")
	equal(t, "guessed", got.at("guessed"), true)
	equal(t, "outcomes", outcomesText(got), "DEMO-1 finished")
	// Elsewhere it began on another day.
	equal(t, "Honolulu", mei.want(200, "GET", reportPath(sprint, "Pacific/Honolulu"), "").at("days", 0, "day"), "2020-02-02")
}
