package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/occupysaas/gidora/internal/notifications"
)

func TestScheduledClock(t *testing.T) {
	zone, ok := notifications.Zone("Europe/Berlin")
	if !ok {
		t.Fatal("missing zone")
	}
	for _, c := range [][2]string{
		{"2026-03-28T23:00Z", "2026-03-29T01:00Z"},
		{"2026-10-24T23:00Z", "2026-10-25T00:15Z"},
		{"2026-10-25T00:15Z", "2026-11-01T01:15Z"},
		{"2026-10-25T01:00Z", "2026-11-01T01:15Z"},
	} {
		const layout = "2006-01-02T15:04Z"
		after, err := time.Parse(layout, c[0])
		if err != nil {
			t.Fatal(err)
		}
		equal(t, c[0], notifications.NextOn(zone, []time.Weekday{time.Sunday}, "02:15", after).UTC().Format(layout), c[1])
	}
}

const scheduledBody = `{"event":"scheduled","name":"Reminder","schedule":{"days":["monday","friday"],"time":"09:15","timeZone":"Asia/Tokyo"},"jql":"project = DEMO ORDER BY key DESC","actions":[{"ruleKey":"gidora:comment","parameters":{"text":"Reminder"}}]}`

func TestScheduledRule(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	for _, bad := range [][2]string{
		{"09:15", "09:05"}, {"09:15", "24:00"}, {"Asia/Tokyo", "Local"}, {"Asia/Tokyo", "Mars"},
		{"monday", "friday"}, {"monday", "today"}, {`"monday","friday"`, ""}, {"scheduled", "created"},
		{"project = DEMO ORDER BY key DESC", "  "}, {"project = DEMO", "project ="}, {"DEMO", `DEMO\u0000`},
	} {
		r.mei.want(400, "POST", rulePath, strings.Replace(scheduledBody, bad[0], bad[1], 1))
	}
	r.mei.want(400, "POST", rulePath, ruleBody("scheduled", "project = DEMO", ruleComment("hi")))
	r.noam.want(404, "POST", rulePath, scheduledBody)
	_, level := secureDemo(r.ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+r.noamID+`"}]}`)
	first, second, hidden := r.issue("One"), r.issue("Two"), r.issue("Hidden")
	r.ada.want(204, "PUT", issuePath+"/"+hidden, `{"fields":{"security":{"id":"`+level+`"}}}`)
	made := r.mei.want(201, "POST", rulePath, scheduledBody)
	id := made.at("id").(string)
	path := rulePath + "/" + id
	if next, _ := made.at("nextRun").(string); !strings.HasSuffix(next, "Z") {
		t.Fatalf("the next time is %q, not one in UTC", next)
	}
	equal(t, "zone", made.at("schedule", "timeZone"), "Asia/Tokyo")
	r.noam.want(404, "POST", path+"/try", "{}")
	trial := r.mei.want(200, "POST", path+"/try", "{}")
	equal(t, "visible", trial.at("total"), float64(2))
	equal(t, "first key", trial.at("keys", 0), second)
	equal(t, "Ada", r.ada.want(200, "POST", path+"/try", "{}").at("total"), float64(3))
	equal(t, "trial changed nothing", r.count("SELECT count(*) FROM comments"), 0)
	chain := r.rule(r.mei, "commented", "", labelled("reminded"))
	r.exec("UPDATE automation_rules SET next_run = '2000-01-01' WHERE event = 'scheduled'")
	var workers sync.WaitGroup
	for range 3 {
		workers.Go(func() {
			if err := r.rules.RunDue(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	r.run()
	equal(t, "once", r.count("SELECT count(*) FROM comments"), 2)
	equal(t, "chain", r.total(r.mei, chain), float64(2))
	equal(t, "last", r.mei.want(200, "GET", path+"/runs", "").at("values", 0, "issue", "key"), first)
	equal(t, "hidden", r.labels(hidden), "[]")
	off := r.mei.want(200, "PUT", path, `{"version":1,"active":false}`)
	equal(t, "off", off.at("nextRun"), nil)
	changed := r.mei.want(200, "PUT", path, `{"version":2,"event":"created"}`)
	equal(t, "no schedule", changed.at("schedule"), nil)
}

func TestScheduleLimit(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	for n := range 101 {
		r.issue(fmt.Sprint(n))
	}
	r.ada.want(201, "POST", "/rest/api/3/project", `{"key":"OTHER","name":"Other"}`)
	r.ada.want(201, "POST", issuePath, strings.Replace(newIssueBody("Elsewhere"), "DEMO", "OTHER", 1))
	body := strings.Replace(scheduledBody, "project = DEMO ORDER BY key DESC", "type = Task", 1)
	id := r.mei.want(201, "POST", rulePath, body).at("id").(string)
	path := rulePath + "/" + id
	trial := r.mei.want(200, "POST", path+"/try", "{}")
	equal(t, "all", trial.at("total"), float64(101))
	equal(t, "only this project", r.ada.want(200, "POST", path+"/try", "{}").at("total"), float64(101))
	equal(t, "sample", len(trial.at("keys").([]any)), 5)
	equal(t, "oldest", trial.at("keys", 0), "DEMO-1")
	r.exec("UPDATE automation_rules SET next_run = '2000-01-01'")
	r.run()
	equal(t, "limit", r.count("SELECT count(*) FROM comments"), 100)
	equal(t, "warning", r.mei.want(200, "GET", path+"/runs", "").at("values", 0, "limited"), true)
	_, level := secureDemo(r.ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+r.noamID+`"}]}`)
	r.ada.want(204, "PUT", issuePath+"/DEMO-101", `{"fields":{"security":{"id":"`+level+`"}}}`)
	equal(t, "no hint of issue 101", r.mei.want(200, "GET", path+"/runs", "").at("values", 0, "limited"), nil)
}

func TestScheduleLostRights(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	id := r.mei.want(201, "POST", rulePath, scheduledBody).at("id").(string)
	r.ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"leadAccountId":"`+r.site.ada+`"}`)
	r.exec("UPDATE project_members SET role_id = 2 WHERE account_id = $1", r.site.mei)
	r.mei.want(403, "POST", rulePath+"/"+id+"/try", "{}")
	r.exec("UPDATE automation_rules SET next_run = '2000-01-01'")
	r.run()
	r.stopped(id, "permission", "ADMINISTER_PROJECTS")
}

// Leave one event pending as if the worker had stopped after the first issue.
func TestScheduleResumes(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	id := r.mei.want(201, "POST", rulePath, scheduledBody).at("id").(string)
	path := rulePath + "/" + id
	due := func() { r.exec("UPDATE automation_rules SET next_run = '2000-01-01'"); r.run() }
	due()
	equal(t, "empty run", r.count("SELECT count(*) FROM automation_rules WHERE next_run = '2000-01-01'"), 0)
	r.issue("Last")
	r.issue("First")
	r.exec(`CREATE FUNCTION hold_last() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF EXISTS (SELECT 1 FROM automation_events WHERE rule_id = NEW.rule_id) THEN
			NEW.due_at := 'infinity';
		END IF;
		RETURN NEW;
	END $$`)
	r.exec("CREATE TRIGGER hold_last BEFORE INSERT ON automation_events FOR EACH ROW EXECUTE FUNCTION hold_last()")
	due()
	equal(t, "done", r.count("SELECT count(*) FROM comments"), 1)
	equal(t, "pending", r.count("SELECT count(*) FROM automation_events"), 1)
	r.exec("UPDATE automation_events SET due_at = now()")
	r.run()
	equal(t, "finished", r.count("SELECT count(*) FROM comments"), 2)
	equal(t, "once each", r.count("SELECT count(DISTINCT issue_id) FROM comments"), 2)
	due()
	r.mei.want(200, "PUT", path, `{"version":1,"active":false}`)
	equal(t, "cancelled", r.count("SELECT count(*) FROM automation_events"), 0)
	equal(t, "already done stays", r.count("SELECT count(*) FROM comments"), 3)
}

func TestScheduledFailures(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	for range 11 {
		r.issue("Too long")
	}
	body := strings.Replace(scheduledBody, ruleComment("Reminder"), ruleComment("Reminder")+","+updateField("summary", "append", strings.Repeat("x", 250)), 1)
	id := r.mei.want(201, "POST", rulePath, body).at("id").(string)
	r.exec("UPDATE automation_rules SET next_run = '2000-01-01'")
	r.run()
	r.stopped(id, "failing", nil)
	equal(t, "ten failures", r.total(r.mei, id), float64(10))
	equal(t, "undone", r.count("SELECT count(*) FROM comments"), 0)
}
