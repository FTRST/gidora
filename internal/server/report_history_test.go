package server

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/reports"
)

// now is the time of the database, which writes the history.
func (s *site) now() (now time.Time) {
	s.t.Helper()
	if err := s.db.QueryRow(s.t.Context(), "SELECT clock_timestamp()").Scan(&now); err != nil {
		s.t.Fatal(err)
	}
	return now
}

// past returns a line for each issue of DEMO that viewer sees, with the status, its category, the
// sprint and the estimate at each moment. A question mark follows what is only a guess.
func (s *site) past(viewer, sprint string, moments ...time.Time) string {
	s.t.Helper()
	var project int64
	if err := s.db.QueryRow(s.t.Context(), "SELECT id FROM projects WHERE key = 'DEMO'").Scan(&project); err != nil {
		s.t.Fatal(err)
	}
	var only []int64
	if id, err := strconv.ParseInt(sprint, 10, 64); err == nil {
		only = []int64{id}
	}
	var lines []string
	err := reports.Read(s.t.Context(), s.db, auth.User{AccountID: viewer}, project, only, moments, func(_ int64, states []reports.State) error {
		var line []string
		for _, state := range states {
			if !state.Exists {
				line = append(line, "none")
				continue
			}
			mark := func(unsure bool) string {
				if unsure {
					return "?"
				}
				return ""
			}
			text := fmt.Sprintf("%s%s %s", state.Status.Name, mark(state.Unsure.Status), state.Status.Category)
			if state.Sprint != 0 || state.Unsure.Sprint {
				text += fmt.Sprintf(" in %d%s", state.Sprint, mark(state.Unsure.Sprint))
			}
			if state.Estimate != nil {
				text += " of " + state.Estimate.RatString()
			}
			line = append(line, text+mark(state.Unsure.Estimate))
		}
		lines = append(lines, strings.Join(line, " | "))
		return nil
	})
	if err != nil {
		s.t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

func TestPastOfAnIssue(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	useEstimates(ada)
	moments := []time.Time{s.now()}
	then := func() { moments = append(moments, s.now()) }
	mei.issues(1)
	then()
	p := mei.planner()
	sprint := p.create("Week 1")
	p.add(sprint, "DEMO-1")
	p.setEstimate("DEMO-1", "0.5")
	then()
	mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveTo("2"))
	p.setEstimate("DEMO-1", "3")
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Nothing that counts"}}`)
	then()
	mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveTo("3"))
	p.setEstimate("DEMO-1", "")
	mei.want(204, "POST", fmt.Sprintf("/rest/agile/1.0/backlog/%v/issue", p.id), `{"issues":["DEMO-1"]}`)
	then()
	want := []string{"none", "To Do new", "To Do new in " + sprint + " of 1/2", "In Progress indeterminate in " + sprint + " of 3", "Done done"}
	equal(t, "all at once", s.past(s.mei, "", moments...), strings.Join(want, " | "))
	for n, moment := range moments {
		equal(t, fmt.Sprint("moment ", n), s.past(s.mei, "", moment), want[n])
	}
	equal(t, "no moments", s.past(s.mei, ""), "")
	err := reports.Read(t.Context(), s.db, auth.User{AccountID: s.mei}, 1, nil, []time.Time{moments[1], moments[0]}, nil)
	if err == nil {
		t.Error("took moments that aren't in order")
	}
}

func TestPastIsPrivate(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, noamID := newIssueSite(t)
	mei.issues(3)
	p := mei.planner()
	sprint := p.create("Week 1")
	p.add(sprint, "DEMO-1", "DEMO-2", "DEMO-3")
	now := s.now()
	in := "To Do new in " + sprint
	all := strings.Join([]string{in, in, in}, "\n")
	equal(t, "administrator", s.past(s.ada, "", now), all)
	equal(t, "member", s.past(s.mei, sprint, now), all)
	equal(t, "outsider", s.past(noamID, "", now), "")
	equal(t, "outsider, sprint", s.past(noamID, sprint, now), "")

	// Today's rights count, also for the time before.
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+noamID+`"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"security":{"id":"`+level+`"}}}`)
	equal(t, "hidden", s.past(s.mei, "", now), in+"\n"+in)
	equal(t, "hidden, sprint", s.past(s.mei, sprint, now), in+"\n"+in)
	equal(t, "still outside", s.past(noamID, "", now), "")

	ada.want(204, "DELETE", issuePath+"/DEMO-3", "")
	equal(t, "deleted", s.past(s.mei, "", now), in)
	ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	equal(t, "trash", s.past(s.ada, "", now), "")
}

func TestPastSprints(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	mei.issues(4)
	p := mei.planner()
	first, second := p.create("Week 1"), p.create("Week 2")
	p.add(first, "DEMO-1", "DEMO-2", "DEMO-3")
	during := s.now()
	mei.want(204, "POST", fmt.Sprintf("/rest/agile/1.0/backlog/%v/issue", p.id), `{"issues":["DEMO-3"]}`)
	mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveTo("3"))
	p.start(first)
	mei.want(204, "POST", "/rest/gidora/1/sprint/"+first+"/complete", `{"finished":1,"unfinished":1,"moveTo":`+second+`}`)
	var completed time.Time
	if err := s.db.QueryRow(t.Context(), "SELECT completed_at FROM sprints WHERE id::text = $1", first).Scan(&completed); err != nil {
		t.Fatal(err)
	}
	after := s.now()
	in := func(status, sprint string) string {
		if sprint == "" {
			return status
		}
		return status + " in " + sprint
	}
	const open, done = "To Do new", "Done done"
	was := []string{
		in(open, first) + " | " + in(done, first) + " | " + done,
		in(open, first) + " | " + in(open, first) + " | " + in(open, second),
		in(open, first) + " | " + open + " | " + open,
	}
	equal(t, "everything", s.past(s.mei, "", during, completed, after), strings.Join(append(was, open+" | "+open+" | "+open), "\n"))
	equal(t, "ever in the first", s.past(s.mei, first, during, completed, after), strings.Join(was, "\n"))
	equal(t, "ever in the second", s.past(s.mei, second, during, completed, after), was[1])

	// The finished one goes on to another sprint and ends there too.
	p.add(second, "DEMO-1")
	p.start(second)
	mei.want(200, "POST", sprintPath+"/"+second, `{"state":"closed"}`)
	equal(t, "between", strings.Split(s.past(s.mei, first, after), "\n")[0], done)

	// Without the sprint nothing says who was in it.
	ada.want(204, "DELETE", sprintPath+"/"+first, "")
	equal(t, "deleted sprint", s.past(s.mei, "", during), strings.Join([]string{open, open, open, open}, "\n"))
}

// A sub-task moves with its parent, and reports on sprints count the parent.
func TestPastOfSubtasks(t *testing.T) {
	t.Parallel()
	s, _, mei, _ := newFamily(t)
	p := mei.planner()
	sprint := p.create("Week 1")
	p.add(sprint, "DEMO-2", "DEMO-5")
	now := s.now()
	const plain = "To Do new"
	in := plain + " in " + sprint
	equal(t, "everything", s.past(s.mei, "", now), strings.Join([]string{plain, in, plain, plain, in}, "\n"))
	equal(t, "sprint", s.past(s.mei, sprint, now), in+"\n"+in)
}

func TestPastStatuses(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	const statuses = "/rest/api/3/statuses"
	mei.issues(1)
	before := s.now()
	waiting := ada.want(200, "POST", statuses, `{"scope":{"type":"GLOBAL"},"statuses":[{"name":"Waiting","statusCategory":"TODO"}]}`).at(0, "id").(string)
	remap := func(version int, from, to string) {
		t.Helper()
		id := ada.want(200, "GET", projectFlow, "").at("workflowId").(string)
		ada.want(200, "POST", flows+"/update", fmt.Sprintf(`{"workflows":[{"id":%q,"version":{"versionNumber":%d},
			"statuses":[{"statusReference":%q}],"transitions":[{"id":"9","name":"Begin","type":"INITIAL","toStatusReference":%q}],
			"defaultStatusMappings":[{"oldStatusReference":%q,"newStatusReference":%q}]}]}`, id, version, to, to, from, to))
	}
	remap(1, "1", waiting)
	todo := s.now()
	ada.want(204, "PUT", statuses, `{"statuses":[{"id":"`+waiting+`","name":"Shipped","statusCategory":"DONE"}]}`)
	done := s.now()
	const past = "To Do new | Shipped new | Shipped done"
	equal(t, "categories of that time", s.past(s.mei, "", before, todo, done), past)
	ada.want(204, "PUT", statuses, `{"statuses":[{"id":"`+waiting+`","name":"Shipped","statusCategory":"DONE","description":"Same category"}]}`)

	remap(2, waiting, "2")
	ada.want(204, "DELETE", statuses+"?id="+waiting, "")
	// The history has the name of the time when it was replaced.
	equal(t, "deleted status", s.past(s.mei, "", before, todo, done, s.now()), past+" | In Progress indeterminate")

	// Nobody knows about statuses that were deleted before categories were kept.
	s.exec("DELETE FROM status_categories WHERE status_id = $1::integer", waiting)
	equal(t, "unknown category", s.past(s.mei, "", done), "Shipped ")
}

func TestPastEstimates(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	number := func(name string) string {
		t.Helper()
		return ada.want(201, "POST", fieldPath, `{"name":"`+name+`","type":"`+fieldType+`float"}`).at("id").(string)
	}
	// Names that the history uses for other things.
	one, two := number("status"), number("sprint")
	choose := func(field string) { ada.want(204, "PUT", estimationPath, `{"fieldId":"`+field+`"}`) }
	mei.issues(1)
	start := s.now()
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"`+one+`":1,"`+two+`":20}}`)
	middle := s.now()
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"`+one+`":2,"`+two+`":null}}`)
	end := s.now()
	const none = "To Do new"
	equal(t, "no field", s.past(s.mei, "", start, middle, end), none+" | "+none+" | "+none)
	choose(one)
	equal(t, "one", s.past(s.mei, "", start, middle, end), none+" | "+none+" of 1 | "+none+" of 2")
	choose(two)
	equal(t, "today's field for all days", s.past(s.mei, "", start, middle, end), none+" | "+none+" of 20 | "+none)
	equal(t, "no sprint of that number", s.past(s.mei, "20", middle), "")

	ada.want(200, "POST", fieldPath+"/"+two+"/trash", "")
	equal(t, "in the trash", s.past(s.mei, "", middle), none)
	ada.want(200, "POST", fieldPath+"/"+two+"/restore", "")
	equal(t, "restored", s.past(s.mei, "", middle), none+" of 20")
	s.exec("UPDATE field_contexts SET type_ids = '{2}' WHERE 'customfield_' || field_id = $1", two)
	equal(t, "not for this type", s.past(s.mei, "", middle), none)
}

func TestPastOfImportedIssues(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	field := useEstimates(ada)
	mei.issues(3)
	p := mei.planner()
	p.setEstimate("DEMO-1", "5")
	p.setEstimate("DEMO-2", "5")
	mei.want(204, "POST", issuePath+"/DEMO-1/transitions", moveTo("2"))
	sprint := p.create("Week 1")
	// As if the first two came with an import that ended now. Only the first had a history.
	s.exec(`DELETE FROM issue_changes`)
	s.exec(`INSERT INTO jira_originals SELECT id, '{}' FROM issues WHERE number < 3`)
	s.exec(`UPDATE issues SET created_at = '2020-01-01Z' WHERE number < 3`)
	s.exec(`UPDATE sprints SET state = 'closed', completed_at = '2020-03-01Z' WHERE id = $1::bigint`, sprint)
	s.exec(`INSERT INTO sprint_issues SELECT id, $1::bigint, false FROM issues WHERE number = 1`, sprint)
	s.exec(`INSERT INTO issue_changes (issue_id, author_account_id, created_at, items) SELECT id, $1, '2020-02-01Z',
		jsonb_build_array('{"field":"status","fromString":"Old name","to":"2","toString":"In Progress"}'::jsonb,
			jsonb_build_object('field', 'Extra', 'fieldId', $2::text, 'fromString', '3,5', 'toString', '5')) FROM issues WHERE number = 1`, s.ada, field)
	s.exec(`UPDATE projects SET created_at = clock_timestamp() WHERE key = 'DEMO'`)
	early, late := time.Date(2020, 1, 15, 0, 0, 0, 0, time.UTC), time.Date(2020, 4, 1, 0, 0, 0, 0, time.UTC)
	imported := s.now()
	mei.want(204, "POST", issuePath+"/DEMO-2/transitions", moveTo("3"))
	equal(t, "states", s.past(s.mei, "", early, late, imported, s.now()), strings.Join([]string{
		"Old name  in " + sprint + "?? | In Progress indeterminate in 0? of 5 | In Progress indeterminate of 5 | In Progress indeterminate of 5",
		"To Do? new in 0? of 5? | To Do? new in 0? of 5? | To Do new of 5 | Done done of 5",
		"none | none | To Do new | To Do new",
	}, "\n"))
}
