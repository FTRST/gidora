package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/occupysaas/gidora/internal/automation"
)

func labelled(text string) string { return updateField("labels", "append", text) }

func (r *ruleSite) allRuns() int {
	r.t.Helper()
	return r.count("SELECT count(*) FROM automation_runs")
}

func TestRuleEvents(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	for _, event := range []string{"created", "changed", "moved", "commented"} {
		r.rule(r.mei, event, "", updateField("summary", "append", event))
	}
	// Each rule starts others, so only the first in a chain is looked at here.
	r.exec("UPDATE automation_rules SET active = false")
	only := func(event string) {
		r.exec("UPDATE automation_rules SET active = event = $1", event)
	}
	key := r.issue("One")
	r.run()
	equal(t, "all off", r.field(key, "summary"), "One")

	only("created")
	second := r.issue("Two")
	equal(t, "nothing yet", r.field(second, "summary"), "Two")
	r.run()
	equal(t, "created", r.field(second, "summary"), "Two created")
	equal(t, "not the first", r.field(key, "summary"), "One")

	only("commented")
	r.mei.want(204, "PUT", issuePath+"/"+key, `{"fields":{"labels":["a"]}}`)
	addComment(r.mei, key, "Hello")
	r.run()
	equal(t, "commented", r.field(key, "summary"), "One commented")

	only("moved")
	r.mei.want(204, "PUT", issuePath+"/"+key, `{"fields":{"labels":["b"]}}`)
	addComment(r.mei, key, "Hello")
	r.run()
	equal(t, "not moved", r.field(key, "summary"), "One commented")
	r.mei.want(204, "POST", issuePath+"/"+key+"/transitions", moveTo("3"))
	r.run()
	equal(t, "moved", r.field(key, "summary"), "One commented moved")

	only("changed")
	r.mei.want(204, "POST", issuePath+"/"+key+"/transitions", moveTo("1"))
	r.run()
	r.run()
	equal(t, "changed once", r.field(key, "summary"), "One commented moved changed")
	r.mei.want(204, "PUT", issuePath+"/"+key, `{"fields":{"labels":["b"]}}`)
	r.run()
	equal(t, "the same value", r.field(key, "summary"), "One commented moved changed")
	equal(t, "runs", r.allRuns(), 4)
	equal(t, "waiting", r.count("SELECT count(*) FROM automation_events"), 0)
}

func TestRuleActions(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	field := addField(r.ada, "multiselect")
	red, blue := addChoices(r.ada, field)
	note := addField(r.ada, "textarea")
	id := r.rule(r.mei, "created", "summary ~ go",
		updateField("priority", "replace", "1"), updateField("labels", "append", "x y"), updateField("duedate", "replace", "2027-01-31"),
		updateField("description", "append", "First\n\nSecond"), updateField(field, "append", red), updateField(field, "append", blue+" , "+red),
		updateField(note, "append", "A note"), assignTo("to-selected-user", r.site.mei), ruleMove("3"), ruleComment("Done"))
	key, other := r.issue("go"), r.issue("stay")
	r.run()

	equal(t, "labels", r.labels(key), "[x y]")
	equal(t, "due date", r.field(key, "duedate"), "2027-01-31")
	got := r.ada.want(200, "GET", issuePath+"/"+key, "")
	equal(t, "priority", got.at("fields", "priority", "id"), "1")
	equal(t, "assignee", got.at("fields", "assignee", "accountId"), r.site.mei)
	equal(t, "status", got.at("fields", "status", "id"), "3")
	equal(t, "resolution", got.at("fields", "resolution") != nil, true)
	equal(t, "paragraphs", len(got.at("fields", "description", "content").([]any)), 2)
	equal(t, "choices", len(got.at("fields", field).([]any)), 2)
	equal(t, "note", got.at("fields", note, "type"), "doc")
	comments := r.ada.want(200, "GET", issuePath+"/"+key+"/comment", "")
	equal(t, "comment", comments.at("comments", 0, "author", "accountId"), r.site.mei)
	equal(t, "left out", r.labels(other), "[]")
	equal(t, "log", r.total(r.mei, id), float64(1))
	equal(t, "issue in the log", r.mei.want(200, "GET", rulePath+"/"+id+"/runs", "").at("values", 0, "issue", "key"), key)
	equal(t, "nothing is on its way", r.count("SELECT count(*) FROM automation_events"), 0)
	equal(t, "Mei hears nothing", r.count("SELECT count(*) FROM notifications"), 0)
}

// A comment by a rule doesn't make its person watch, and others hear of it.
func TestRuleNotifications(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	r.rule(r.mei, "created", "", ruleComment("Welcome"))
	r.ada.want(201, "POST", issuePath, newIssueBody("One"))
	r.run()
	equal(t, "watchers", r.count("SELECT count(*) FROM issue_watchers WHERE watching"), 1)
	equal(t, "Ada hears", r.ada.want(200, "GET", inbox, "").at("values", 0, "kind"), "comment")
	unread(r.mei, 0)
}

func TestRuleMark(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	r.ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+r.noamID, "")
	id := r.rule(r.mei, "created", "", labelled("x"), ruleComment("Hello"))
	key := r.issue("One")
	r.run()
	r.mei.want(204, "PUT", issuePath+"/"+key, `{"fields":{"labels":["y"]}}`)
	addComment(r.mei, key, "By hand")
	history, comments := issuePath+"/"+key+"/changelog", issuePath+"/"+key+"/comment"
	for _, mark := range []any{
		r.mei.want(200, "GET", history, "").at("values", 0, "historyMetadata", "generator", "displayName"),
		r.mei.want(200, "GET", comments, "").at("comments", 0, "automation", "generator", "displayName"),
	} {
		equal(t, "name for administrators", mark, "A secret plan")
	}
	marked := func(c *client) {
		t.Helper()
		for _, got := range []reply{c.want(200, "GET", history, ""), c.want(200, "GET", comments, "")} {
			if text := fmt.Sprint(got.body); strings.Contains(text, "secret plan") || !strings.Contains(text, "gidora:rule") {
				t.Errorf("the mark is wrong in %s", text)
			}
		}
		list := c.want(200, "GET", history, "")
		equal(t, "author", list.at("values", 0, "author", "accountId"), r.site.mei)
		equal(t, "mark", list.at("values", 0, "historyMetadata", "type"), "gidora:rule")
		equal(t, "no rule", list.at("values", 0, "historyMetadata", "generator"), nil)
		equal(t, "by hand", list.at("values", 1, "historyMetadata"), nil)
		equal(t, "comment by hand", c.want(200, "GET", comments, "").at("comments", 1, "automation"), nil)
	}
	marked(r.noam)
	r.mei.want(204, "DELETE", rulePath+"/"+id, "")
	marked(r.mei) // it stays, without a name
}

// What the person can't see starts nothing, and the log tells nobody about issues
// that they can't see.
func TestRulePrivacy(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	_, level := secureDemo(r.ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+r.noamID+`"}]}`)
	team := r.ada.want(201, "POST", groupPath, `{"name":"Team"}`).at("groupId").(string)
	r.ada.want(201, "POST", groupUsers+team, person(r.site.ada))
	changed := r.rule(r.mei, "changed", "", labelled("changed"))
	commented := r.rule(r.mei, "commented", "", labelled("commented"))
	hers := r.rule(r.ada, "changed", "", labelled("hers"))
	hidden, open := r.issue("Hidden"), r.issue("Open")
	r.ada.want(204, "PUT", issuePath+"/"+hidden, `{"fields":{"security":{"id":"`+level+`"}}}`)
	r.ada.want(201, "POST", issuePath+"/"+open+"/comment", limitedBody(mentioning(), `{"type":"group","identifier":"`+team+`"}`))
	r.run()
	equal(t, "hidden issue", r.labels(hidden), "[hers]")
	equal(t, "limited comment", r.labels(open), "[]")
	equal(t, "still on", r.mei.want(200, "GET", rulePath+"/"+changed, "").at("active"), true)
	equal(t, "Mei's log", r.total(r.mei, changed), float64(0))
	equal(t, "no trace for Ada", r.total(r.ada, changed), float64(0))
	equal(t, "Ada's rule for Mei", r.total(r.mei, hers), float64(0))
	equal(t, "no run for Mei", len(r.mei.want(200, "GET", rulePath+"/"+hers+"/runs", "").at("values").([]any)), 0)
	equal(t, "Ada's rule for Ada", r.total(r.ada, hers), float64(1))
	r.mei.want(404, "POST", rulePath+"/"+hers+"/try", `{"issue":"`+hidden+`"}`)

	// Becoming hidden before the run counts too.
	r.mei.want(204, "PUT", issuePath+"/"+open, `{"fields":{"summary":"Opened"}}`)
	r.ada.want(204, "PUT", issuePath+"/"+open, `{"fields":{"security":{"id":"`+level+`"}}}`)
	r.exec("UPDATE automation_rules SET active = false WHERE id = $1", hers)
	r.run()
	equal(t, "hidden meanwhile", r.total(r.ada, changed), float64(0))
	addComment(r.ada, open, "Not for Mei")
	r.run()
	equal(t, "comment on it", r.total(r.ada, commented), float64(0))
}

func TestRuleLosesPerson(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	r.ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"leadAccountId":"`+r.site.ada+`"}`)
	start := func() string {
		t.Helper()
		r.exec("UPDATE users SET active = true")
		r.exec("INSERT INTO project_members (project_id, account_id, role_id) SELECT id, $1, 1 FROM projects ON CONFLICT (project_id, account_id) DO UPDATE SET role_id = 1", r.site.mei)
		return r.signIn("mei@example.com").want(201, "POST", rulePath, ruleBody("created", "", ruleComment("Hello"))).at("id").(string)
	}
	add := func() { t.Helper(); r.ada.want(201, "POST", issuePath, newIssueBody("One")) }

	// Before the event, and between it and the run.
	for _, late := range []bool{false, true} {
		for reason, sql := range map[string]string{
			"account":    "UPDATE users SET active = false WHERE account_id = $1",
			"access":     "DELETE FROM project_members WHERE account_id = $1",
			"permission": "UPDATE project_members SET role_id = 2 WHERE account_id = $1",
		} {
			id := start()
			if late {
				add()
			}
			r.exec(sql, r.site.mei)
			if !late {
				add()
			}
			r.run()
			r.stopped(id, reason, nil)
			if reason == "permission" {
				equal(t, "which", r.ada.want(200, "GET", rulePath+"/"+id, "").at("problem"), "ADMINISTER_PROJECTS")
			}
		}
	}
	equal(t, "comments", r.count("SELECT count(*) FROM comments"), 0)
	equal(t, "runs", r.allRuns(), 0)

	// Someone else can turn it on, and it is theirs.
	list := r.ada.want(200, "GET", rulePath, "")
	on := r.ada.want(200, "PUT", rulePath+"/"+list.at(0, "id").(string), `{"version":1,"active":true}`)
	equal(t, "taken over", on.at("takenOver"), true)
	equal(t, "no reason", on.at("stopped"), nil)
	add()
	r.run()
	equal(t, "author", r.count("SELECT count(*) FROM comments"), 1)

	// Losing one permission that an action needs.
	allow(r.ada, "2", "BROWSE_PROJECTS", "ADMINISTER_PROJECTS", "ADD_COMMENTS")
	r.ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+r.noamID, "")
	id := r.rule(r.noam, "created", "", ruleComment("Hello"))
	allow(r.ada, "2", "BROWSE_PROJECTS", "ADMINISTER_PROJECTS")
	add()
	r.run()
	r.stopped(id, "permission", "ADD_COMMENTS")
}

func TestRuleReferencesGone(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	field := addField(r.ada, "select")
	red, _ := addChoices(r.ada, field)
	choice := r.rule(r.mei, "created", "", updateField(field, "replace", red))
	key := r.issue("One")
	r.run()
	equal(t, "chosen", r.ada.want(200, "GET", issuePath+"/"+key, "").at("fields", field, "id"), red)

	assign := r.rule(r.mei, "created", "", assignTo("to-selected-user", r.site.ada))
	query := r.rule(r.mei, "created", `"Extra" = Red`, ruleComment("Hello"))
	r.ada.want(200, "POST", fieldPath+"/"+field+"/trash", "")
	r.exec("DELETE FROM project_members WHERE account_id = $1", r.site.ada)
	r.issue("Two")
	r.run()
	r.stopped(choice, "invalidAction", nil)
	r.stopped(assign, "invalidAction", nil)
	r.stopped(query, "invalidQuery", nil)

	// The next one goes on for the project with a new key, and not from the trash.
	good := r.rule(r.mei, "created", "project = DEMO", labelled("good"))
	r.ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"key":"NEW"}`)
	r.exec("UPDATE automation_rules SET active = id = $1", good)
	third := r.mei.want(201, "POST", issuePath, strings.Replace(newIssueBody("Three"), "DEMO", "NEW", 1)).at("key").(string)
	r.run()
	equal(t, "new key", r.labels(third), "[good]")
	r.mei.want(201, "POST", issuePath, strings.Replace(newIssueBody("Four"), "DEMO", "NEW", 1))
	r.ada.want(204, "DELETE", "/rest/api/3/project/NEW?enableUndo=true", "")
	r.ada.want(404, "GET", rulePath, "")
	r.run()
	equal(t, "runs", r.allRuns(), 2)
	equal(t, "waiting", r.count("SELECT count(*) FROM automation_events"), 0)
	r.ada.want(200, "POST", "/rest/api/3/project/NEW/restore", "")
	equal(t, "still on", r.ada.want(200, "GET", rulePath+"/"+good, "").at("active"), true)
	r.ada.want(204, "DELETE", "/rest/api/3/project/NEW?enableUndo=false", "")
	equal(t, "gone with the project", r.count("SELECT count(*) FROM automation_rules"), 0)
}

func TestRuleStatusGone(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	useActing(r.ada, "All", "", "")
	id := r.rule(r.mei, "created", "", ruleMove("3"))
	key := r.issue("One")
	r.run()
	equal(t, "moved", r.ada.want(200, "GET", issuePath+"/"+key, "").at("fields", "status", "id"), "3")
	r.mei.want(204, "DELETE", issuePath+"/"+key, "")
	flow := r.ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Short","statuses":[{"statusReference":"1"}],"transitions":[
		{"id":"0","name":"Create","type":"INITIAL","toStatusReference":"1"}]}]}`).at("workflows", 0, "id").(string)
	r.ada.want(204, "PUT", projectFlow, `{"workflowId":"`+flow+`"}`)
	r.issue("Two")
	r.run()
	r.stopped(id, "invalidAction", nil)
}

func TestRuleFailures(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	// The second action fails, so the first is undone, with its messages.
	long := strings.Repeat("x", 250)
	id := r.rule(r.mei, "created", "", ruleComment("Hello"), updateField("summary", "append", long))
	good := r.rule(r.mei, "created", "", labelled("good"))
	first := r.issue("Too long")
	r.run()
	equal(t, "undone", r.count("SELECT count(*) FROM comments"), 0)
	equal(t, "summary", r.field(first, "summary"), "Too long")
	equal(t, "the other rule", r.labels(first), "[good]")
	run := r.mei.want(200, "GET", rulePath+"/"+id+"/runs", "").at("values", 0)
	equal(t, "action", run.(map[string]any)["action"], float64(2))
	if problem, _ := run.(map[string]any)["problem"].(string); !strings.Contains(problem, "255") {
		t.Errorf("problem = %q", problem)
	}
	for n := range 8 {
		r.issue(fmt.Sprintf("Too long %d", n))
	}
	r.run()
	equal(t, "after 9", r.mei.want(200, "GET", rulePath+"/"+id, "").at("active"), true)
	r.issue("ok") // a success starts the count again
	r.run()
	for n := range 9 {
		r.issue(fmt.Sprintf("Too long %d", n))
	}
	r.run()
	equal(t, "after 9 more", r.mei.want(200, "GET", rulePath+"/"+id, "").at("active"), true)
	r.issue("Too long again")
	r.run()
	r.stopped(id, "failing", nil)
	equal(t, "the other goes on", r.mei.want(200, "GET", rulePath+"/"+good, "").at("active"), true)

	// The log has an end.
	r.exec("INSERT INTO automation_runs (rule_id, issue_id) SELECT $1::bigint, id FROM issues, generate_series(1, 20)", good)
	r.issue("One more")
	r.run()
	equal(t, "log", r.total(r.mei, good), float64(100))
	page := r.mei.want(200, "GET", rulePath+"/"+good+"/runs?maxResults=2&startAt=99", "")
	equal(t, "last page", len(page.at("values").([]any)), 1)
	equal(t, "isLast", page.at("isLast"), true)
}

// What goes wrong in the server isn't the rule's fault, and one project doesn't
// hold up another.
func TestRuleServerErrors(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	r.ada.want(201, "POST", "/rest/api/3/project", `{"key":"OTHER","name":"Other"}`)
	id := r.rule(r.mei, "created", "", labelled("x"))
	r.ada.want(201, "POST", "/rest/gidora/1/project/OTHER/rule", ruleBody("created", "", labelled("other")))
	r.exec(`CREATE FUNCTION break() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE 'broken'; END $$`)
	r.exec(`CREATE TRIGGER break BEFORE INSERT ON automation_runs FOR EACH ROW WHEN (NEW.rule_id = ` + id + ` AND NEW.problem IS NULL) EXECUTE FUNCTION break()`)
	first, second := r.issue("One"), r.issue("Two")
	other := r.ada.want(201, "POST", issuePath, strings.Replace(newIssueBody("There"), "DEMO", "OTHER", 1)).at("key").(string)
	r.run()
	equal(t, "undone", r.labels(first), "[]")
	equal(t, "in order", r.labels(second), "[]")
	equal(t, "other project", r.labels(other), "[other]")
	equal(t, "still waiting", r.count("SELECT count(*) FROM automation_events WHERE attempts > 0"), 1)
	for range 4 {
		r.exec("UPDATE automation_events SET due_at = now()")
		r.run()
	}
	equal(t, "given up", r.total(r.mei, id), float64(1))
	r.exec("DROP TRIGGER break ON automation_runs")
	r.exec("UPDATE automation_events SET due_at = now()")
	r.run()
	equal(t, "the first stays as it was", r.labels(first), "[]")
	equal(t, "the second goes on", r.labels(second), "[x]")
}

func TestRuleChains(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	for _, name := range []string{"a", "b", "c", "d"} {
		// Two changes in one run start another rule once.
		r.rule(r.mei, "changed", "", updateField("summary", "append", name), updateField("priority", "replace", "1"), updateField("priority", "replace", "2"))
	}
	key := r.issue("Start")
	r.run()
	equal(t, "creating isn't changing", r.allRuns(), 0)
	r.mei.want(204, "PUT", issuePath+"/"+key, `{"fields":{"labels":["go"]}}`)
	r.run()
	// Four rules, then the three others after each, then the two others after those.
	equal(t, "runs", r.allRuns(), 4+4*3+4*3*2)
	equal(t, "waiting", r.count("SELECT count(*) FROM automation_events"), 0)
}

func TestRulesAtOnce(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	second := &automation.Service{DB: r.db}
	if _, err := New(Config{DB: r.db, Automation: second}); err != nil {
		t.Fatal(err)
	}
	id := r.rule(r.mei, "created", "", ruleComment("Hello"))
	const issues = 12
	var all sync.WaitGroup
	for range 3 {
		all.Go(func() {
			for range issues / 3 {
				if status, err := r.mei.send("POST", issuePath, newIssueBody("One")); err != nil || status != 201 {
					t.Errorf("status %d, %v", status, err)
				}
			}
		})
	}
	for _, service := range []*automation.Service{r.rules, second, r.rules, second} {
		all.Go(func() {
			for range issues {
				if err := service.RunDue(t.Context()); err != nil {
					t.Error(err)
				}
			}
		})
	}
	all.Wait()
	r.run()
	equal(t, "runs", r.total(r.mei, id), float64(issues))
	equal(t, "comments", r.count("SELECT count(*) FROM comments"), issues)
	equal(t, "one for each issue", r.count("SELECT count(DISTINCT issue_id) FROM comments"), issues)
}

func TestTurningRulesOff(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	id := r.rule(r.mei, "created", "", labelled("x"))
	key := r.issue("One")
	r.ada.want(200, "PUT", rulePath+"/"+id, `{"version":1,"active":false}`)
	r.mei.want(200, "PUT", rulePath+"/"+id, `{"version":2,"active":true}`)
	r.run()
	equal(t, "forgotten", r.labels(key), "[]")
	key = r.issue("Two")
	r.mei.want(200, "PUT", rulePath+"/"+id, `{"version":3,"name":"Other"}`)
	r.run()
	equal(t, "a new name", r.labels(key), "[x]")
	r.issue("Three")
	r.mei.want(204, "DELETE", issuePath+"/DEMO-3", "")
	r.run()
	equal(t, "a deleted issue", r.total(r.mei, id), float64(1))
	r.issue("Four")
	r.mei.want(204, "DELETE", rulePath+"/"+id, "")
	r.run()
	equal(t, "log", r.allRuns(), 0)
}

func TestTryRule(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	off := strings.Replace(ruleBody("moved", "labels = go", labelled("x"), assignTo("to-selected-user", r.site.ada), ruleComment("Hello"), ruleMove("3")), `"event"`, `"active":false,"event"`, 1)
	id := r.mei.want(201, "POST", rulePath, off).at("id").(string)
	key := r.issue("One")
	try := func() reply {
		t.Helper()
		return r.mei.want(200, "POST", rulePath+"/"+id+"/try", `{"issue":"`+key+`"}`)
	}
	equal(t, "no match", try().at("matches"), false)
	r.mei.want(204, "PUT", issuePath+"/"+key, `{"fields":{"labels":["go"]}}`)
	before := fmt.Sprint(r.ada.want(200, "GET", issuePath+"/"+key, "").body)
	got := try()
	equal(t, "match", got.at("matches"), true)
	equal(t, "comments", got.at("comments"), float64(1))
	equal(t, "first change", got.at("changes", 0, "field"), "labels")
	equal(t, "to", got.at("changes", 0, "toString"), "go x")
	equal(t, "second change", got.at("changes", 1, "field"), "assignee")
	equal(t, "nothing changed", fmt.Sprint(r.ada.want(200, "GET", issuePath+"/"+key, "").body), before)
	equal(t, "history", len(r.ada.want(200, "GET", issuePath+"/"+key+"/changelog", "").at("values").([]any)), 1)
	equal(t, "comments left", r.count("SELECT count(*) FROM comments"), 0)
	equal(t, "messages left", r.count("SELECT count(*) FROM notifications"), 0)
	equal(t, "log", r.allRuns(), 0)
	equal(t, "still for Mei", r.ada.want(200, "GET", rulePath+"/"+id, "").at("person", "accountId"), r.site.mei)

	r.mei.want(200, "PUT", rulePath+"/"+id, `{"version":1,"jql":"","actions":[`+ruleComment("a")+`,`+updateField("summary", "append", strings.Repeat("x", 254))+`]}`)
	got = try()
	equal(t, "failing action", got.at("action"), float64(2))
	if problem, _ := got.at("problem").(string); !strings.Contains(problem, "255") {
		t.Errorf("problem = %q", problem)
	}
	equal(t, "no changes", len(got.at("changes").([]any)), 0)
}
