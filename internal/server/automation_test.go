package server

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/occupysaas/gidora/internal/automation"
)

const rulePath = "/rest/gidora/1/project/DEMO/rule"

// ruleSite is a site whose project belongs to Mei. Ada administers the server.
type ruleSite struct {
	*site
	ada, mei, noam *client
	noamID         string
	rules          *automation.Service
}

func newRuleSite(t *testing.T) *ruleSite {
	t.Helper()
	s, ada, mei, noam, noamID := newIssueSite(t)
	r := &ruleSite{site: s, ada: ada, mei: mei, noam: noam, noamID: noamID, rules: &automation.Service{DB: s.db}}
	handler, err := New(Config{App: fstest.MapFS{}, DB: s.db, FileLimit: fileLimit, Automation: r.rules})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	s.url = srv.URL
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"leadAccountId":"`+s.mei+`"}`)
	return r
}

func ruleBody(event, jql string, actions ...string) string {
	return fmt.Sprintf(`{"name":"A secret plan","event":%q,"jql":%q,"actions":[%s]}`, event, jql, strings.Join(actions, ","))
}

func ruleMove(status string) string {
	return `{"ruleKey":"gidora:move","parameters":{"statusId":"` + status + `"}}`
}

func ruleComment(text string) string {
	return fmt.Sprintf(`{"ruleKey":"gidora:comment","parameters":{"text":%q}}`, text)
}

// rule adds one for a person and returns its ID.
func (r *ruleSite) rule(c *client, event, jql string, actions ...string) string {
	r.t.Helper()
	return c.want(201, "POST", rulePath, ruleBody(event, jql, actions...)).at("id").(string)
}

// issue adds one as Mei and returns its key.
func (r *ruleSite) issue(summary string) string {
	r.t.Helper()
	return r.mei.want(201, "POST", issuePath, newIssueBody(summary)).at("key").(string)
}

// run carries out what is due.
func (r *ruleSite) run() {
	r.t.Helper()
	if err := r.rules.RunDue(r.t.Context()); err != nil {
		r.t.Fatal(err)
	}
}

func (r *ruleSite) field(key, name string) any {
	r.t.Helper()
	return r.ada.want(200, "GET", issuePath+"/"+key, "").at("fields", name)
}

func (r *ruleSite) labels(key string) string { r.t.Helper(); return fmt.Sprint(r.field(key, "labels")) }

// total is the length of a rule's log for c.
func (r *ruleSite) total(c *client, id string) any {
	r.t.Helper()
	return c.want(200, "GET", rulePath+"/"+id+"/runs", "").at("total")
}

// stopped checks that the server turned the rule off for this reason.
func (r *ruleSite) stopped(id, reason string, problem any) {
	r.t.Helper()
	got := r.ada.want(200, "GET", rulePath+"/"+id, "")
	equal(r.t, reason+": active", got.at("active"), false)
	equal(r.t, "stopped", got.at("stopped"), reason)
	if problem != nil {
		equal(r.t, reason+": problem", got.at("problem"), problem)
	}
	equal(r.t, reason+": waiting", r.count("SELECT count(*) FROM automation_events"), 0)
}

func TestManageRules(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	key := r.issue("One")
	made := r.mei.want(201, "POST", rulePath, ruleBody("changed", " labels = urgent ", assignTo("to-selected-user", r.site.mei), ruleComment("Hello")))
	id := made.at("id").(string)
	one := rulePath + "/" + id
	equal(t, "query", made.at("jql"), "labels = urgent")
	equal(t, "active", made.at("active"), true)
	equal(t, "person", made.at("person", "accountId"), r.site.mei)
	equal(t, "version", made.at("version"), float64(1))
	equal(t, "action", made.at("actions", 1, "parameters", "text"), "Hello")

	// Caio is a member and Noam can't see the project.
	r.addUser("caio@example.com", "Caio Nogueira", false)
	caio := r.signIn("caio@example.com")
	r.ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+caio.want(200, "GET", "/rest/api/3/myself", "").at("accountId").(string), "")
	for _, call := range [][3]string{
		{"GET", rulePath}, {"POST", rulePath, ruleBody("created", "", ruleComment("x"))}, {"GET", one},
		{"PUT", one, `{"version":1,"active":false}`}, {"DELETE", one}, {"GET", one + "/runs"}, {"POST", one + "/try", `{"issue":"` + key + `"}`},
	} {
		r.anonymous().want(401, call[0], call[1], call[2])
		caio.want(403, call[0], call[1], call[2])
		r.noam.want(404, call[0], call[1], call[2])
	}
	for _, missing := range []string{"999", "x", "99999999999999999999"} {
		r.mei.want(404, "GET", rulePath+"/"+missing, "")
		r.mei.want(404, "PUT", rulePath+"/"+missing, `{"version":1}`)
		r.mei.want(404, "DELETE", rulePath+"/"+missing, "")
		r.mei.want(404, "GET", rulePath+"/"+missing+"/runs", "")
		r.mei.want(404, "POST", rulePath+"/"+missing+"/try", `{"issue":"`+key+`"}`)
	}
	// A rule belongs to one project.
	r.ada.want(201, "POST", "/rest/api/3/project", `{"key":"OTHER","name":"Other"}`)
	r.ada.want(404, "GET", "/rest/gidora/1/project/OTHER/rule/"+id, "")
	equal(t, "rules there", len(r.ada.want(200, "GET", "/rest/gidora/1/project/OTHER/rule", "").body.([]any)), 0)

	// Turning it off takes nothing over, and anything else does.
	off := r.ada.want(200, "PUT", one, `{"version":1,"active":false}`)
	equal(t, "still for", off.at("person", "accountId"), r.site.mei)
	equal(t, "nothing taken over", off.at("takenOver"), nil)
	r.ada.want(409, "PUT", one, `{"version":1,"active":true}`)
	r.ada.want(409, "PUT", one, `{"active":true}`)
	on := r.ada.want(200, "PUT", one, `{"version":2,"active":true}`)
	equal(t, "now for", on.at("person", "accountId"), r.site.ada)
	equal(t, "taken over", on.at("takenOver"), true)
	equal(t, "the same query", on.at("jql"), "labels = urgent")
	equal(t, "for herself", r.ada.want(200, "PUT", one, `{"version":3,"name":"New"}`).at("takenOver"), nil)
	equal(t, "email address", r.mei.want(200, "GET", one, "").at("person", "emailAddress"), nil)
	equal(t, "list", r.mei.want(200, "GET", rulePath, "").at(0, "name"), "New")
	r.mei.want(204, "DELETE", one, "")
	r.mei.want(404, "GET", one, "")
}

func TestRuleErrors(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	hello := ruleComment("Hello")
	id := r.rule(r.mei, "created", "", hello)
	for body, field := range map[string]string{
		`{"name":" ","event":"created","actions":[` + hello + `]}`:                                              "name",
		`{"name":"` + strings.Repeat("a", 101) + `","event":"created","actions":[` + hello + `]}`:               "name",
		ruleBody("deleted", "", hello):                                                                          "event",
		ruleBody("created", "project =", hello):                                                                 "jql",
		ruleBody("created", "nothing = 1", hello):                                                               "jql",
		ruleBody("created", `project = SECRET`, hello):                                                          "jql",
		ruleBody("created", ""):                                                                                 "actions",
		ruleBody("created", "", strings.Split(strings.Repeat(hello+"|", 10)+hello, "|")...):                     "actions",
		ruleBody("created", "", ruleComment(" ")):                                                               "actions",
		ruleBody("created", "", ruleComment(strings.Repeat("a", 10001))):                                        "actions",
		ruleBody("created", "", `{"ruleKey":"gidora:comment","parameters":{"text":"a\u0000b"}}`):                "actions",
		ruleBody("created", "", ruleMove("999")):                                                                "actions",
		ruleBody("created", "", `{"ruleKey":"gidora:move","parameters":{"statusId":"1","text":"x"}}`):           "actions",
		ruleBody("created", "", `{"ruleKey":"gidora:email","parameters":{}}`):                                   "actions",
		ruleBody("created", "", `{"ruleKey":"gidora:move"}`):                                                    "actions",
		ruleBody("created", "", assignTo("to-selected-user", r.noamID)):                                         "actions",
		ruleBody("created", "", assignTo("to-selected-user", "nobody")):                                         "actions",
		ruleBody("created", "", `{"ruleKey":"system:change-assignee","parameters":{"type":"to-current-user"}}`): "actions",
		ruleBody("created", "", updateField("priority", "replace", "99")):                                       "actions",
		ruleBody("created", "", updateField("priority", "append", "1")):                                         "actions",
		ruleBody("created", "", updateField("duedate", "replace", "tomorrow")):                                  "actions",
		ruleBody("created", "", updateField("security", "replace", "1")):                                        "actions",
		ruleBody("created", "", updateField("customfield_999", "replace", "1")):                                 "actions",
		ruleBody("created", "", updateField("summary", "often", "x")):                                           "actions",
	} {
		if message := r.mei.want(400, "POST", rulePath, body).at("errors", field); message == nil {
			t.Errorf("no error of %s for %.200s", field, body)
		}
	}
	r.mei.want(400, "PUT", rulePath+"/"+id, `{"version":1,"actions":[]}`)
	r.mei.want(400, "GET", rulePath+"/"+id+"/runs?startAt=-1", "")
	r.mei.want(404, "POST", rulePath+"/"+id+"/try", `{"issue":"DEMO-99"}`)
	equal(t, "nothing changed", r.mei.want(200, "GET", rulePath+"/"+id, "").at("version"), float64(1))

	// Nobody makes a rule that does more than they may.
	allow(r.ada, "2", "BROWSE_PROJECTS", "ADMINISTER_PROJECTS", "ADD_COMMENTS")
	r.ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+r.noamID, "")
	r.noam.want(201, "POST", rulePath, ruleBody("created", "", hello))
	for _, action := range []string{ruleMove("1"), updateField("labels", "append", "a"), assignTo("to-unassigned", "")} {
		if message := r.noam.want(400, "POST", rulePath, ruleBody("created", "", action)).at("errors", "actions"); message == nil {
			t.Errorf("%s was accepted", action)
		}
	}

	r.exec(`INSERT INTO automation_rules (project_id, name, event, actions, actor, active) SELECT project_id, 'n', 'created', '[]', actor, false
		FROM automation_rules CROSS JOIN generate_series(1, 18) WHERE id = $1`, id)
	r.mei.want(409, "POST", rulePath, ruleBody("created", "", hello))
}

// A query can name what another administrator of the project can't see.
func TestHiddenRuleQuery(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	r.ada.want(201, "POST", "/rest/api/3/project", `{"key":"SECRET","name":"Secret"}`)
	key := r.issue("One")
	id := r.rule(r.ada, "created", "project = SECRET OR project = DEMO", ruleComment("Hello"))
	one := rulePath + "/" + id
	hidden := func(got reply) {
		t.Helper()
		equal(t, "hidden", got.at("jqlHidden"), true)
		if text := fmt.Sprint(got.body); strings.Contains(text, "SECRET") {
			t.Errorf("the project is in %s", text)
		}
	}
	hidden(r.mei.want(200, "GET", one, ""))
	equal(t, "for Ada", r.ada.want(200, "GET", one, "").at("jql"), "project = SECRET OR project = DEMO")
	for _, body := range []string{`{"version":1,"name":"Mine"}`, `{"version":1,"active":true}`} {
		if message := r.mei.want(400, "PUT", one, body).at("errors", "jql"); message == nil || strings.Contains(message.(string), "SECRET") {
			t.Errorf("%s: %v", body, message)
		}
	}
	r.mei.want(409, "POST", one+"/try", `{"issue":"`+key+`"}`)

	// Not even what is wrong with it.
	r.ada.want(204, "DELETE", "/rest/api/3/project/SECRET?enableUndo=false", "")
	r.issue("Two")
	r.run()
	got := r.mei.want(200, "GET", one, "")
	equal(t, "stopped", got.at("stopped"), "invalidQuery")
	equal(t, "problem", got.at("problem"), nil)
	hidden(got)
	if problem, _ := r.ada.want(200, "GET", one, "").at("problem").(string); problem == "" {
		t.Error("Ada doesn't learn what is wrong")
	}
	equal(t, "her own query", r.mei.want(200, "PUT", one, `{"version":1,"jql":"project = DEMO","active":true}`).at("takenOver"), true)
}
