package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/automation"
	"github.com/occupysaas/gidora/internal/outbound"
)

func tell(who, text string) string {
	return fmt.Sprintf(`{"ruleKey":"gidora:notify","parameters":{"recipients":%q,"text":%q}}`, who, text)
}

func TestRuleMessages(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	smtp, emails := withMail(r.site)
	for _, bad := range []string{tell("reporter", "{issue.description}"), tell("reporter", strings.Repeat("a", 1001)), tell("nobody", "Hi"), tell("user:"+r.noamID, "Hi")} {
		r.mei.want(400, "POST", rulePath, ruleBody("created", "", bad))
	}
	r.mei.want(400, "POST", rulePath, ruleBody("created", "", `{"ruleKey":"gidora:notify","parameters":{"text":"a\u0000","recipients":"reporter"}}`))
	id := r.rule(r.mei, "created", "", tell("reporter,watchers,user:"+r.site.mei, "{issue.key} {issue.summary} {issue.status} {issue.url}"))
	one := rulePath + "/" + id
	r.noam.want(404, "GET", one, "")
	key := r.issue("<b>{issue.key}</b>")
	trial := r.mei.want(200, "POST", one+"/try", `{"issue":"`+key+`"}`)
	equal(t, "private preview", trial.at("notify"), true)
	unread(r.mei, 0)
	r.run()
	unread(r.mei, 1)
	n := r.mei.want(200, "GET", inbox, "")
	equal(t, "kind", n.at("values", 0, "kind"), "rule")
	equal(t, "source", n.at("values", 0, "ruleName"), "A secret plan")
	text := n.at("values", 0, "message").(string)
	if !strings.HasPrefix(text, key+" <b>{issue.key}</b> ") || !strings.HasSuffix(text, "/browse/"+key) {
		t.Error(text)
	}
	equal(t, "mail", deliver(r.site, emails, smtp), 1)
	data := strings.ReplaceAll(smtp.Messages()[0].Data, "=\r\n", "")
	for _, part := range []string{"A secret plan", "&lt;b&gt;{issue.key}&lt;/b&gt;", "<blockquote"} {
		if !strings.Contains(data, part) {
			t.Errorf("missing %q in email", part)
		}
	}
	r.mei.want(204, "PUT", "/rest/gidora/1/notification-settings", `{"rule":"app"}`)
	r.issue("No email")
	r.run()
	unread(r.mei, 2)
	equal(t, "no mail", deliver(r.site, emails, smtp), 0)
	r.mei.want(204, "PUT", "/rest/gidora/1/notification-settings", `{"rule":"none"}`)
	r.issue("No message")
	r.run()
	unread(r.mei, 2)
	r.exec("UPDATE automation_usage SET targets = 1000")
	r.issue("Over budget")
	r.run()
	equal(t, "limit", r.mei.want(200, "GET", one+"/runs", "").at("values", 0, "action"), float64(1))
}

func TestRuleMessageSecurity(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	_, level := secureDemo(r.ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+r.noamID+`"}]}`)
	id := r.rule(r.ada, "created", "", tell("reporter", "{issue.summary}"))
	key := r.issue("Hidden")
	r.ada.want(204, "PUT", issuePath+"/"+key, `{"fields":{"security":{"id":"`+level+`"}}}`)
	r.run()
	unread(r.mei, 0)
	equal(t, "hidden log", r.total(r.mei, id), float64(0))
	equal(t, "no notification", r.count("SELECT count(*) FROM notifications WHERE kind='rule'"), 0)
}

func TestRuleRequests(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	const secret = "only for this test"
	action := func(address string) string {
		return fmt.Sprintf(`{"ruleKey":"gidora:request","parameters":{"url":%q,"secret":%q}}`, address, secret)
	}
	receive := newReceiver(t)
	url := receive.url + "/hook?private=1"
	r.ada.want(400, "POST", rulePath, ruleBody("created", "", action(url)))
	networks, err := outbound.ReadNetworks("127.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	r.rules.Hooks.Networks = networks
	r.mei.want(403, "POST", rulePath, ruleBody("created", "", action(url)))
	made := r.ada.want(201, "POST", rulePath, ruleBody("created", "", action(url)))
	one := rulePath + "/" + made.at("id").(string)
	equal(t, "write only", made.at("actions", 0, "parameters", "secret"), nil)
	other := r.mei.want(200, "GET", one, "")
	equal(t, "hidden address", other.at("actions", 0, "parameters", "url"), nil)
	equal(t, "host", other.at("actions", 0, "parameters", "host"), strings.TrimPrefix(receive.url, "http://"))
	r.mei.want(403, "PUT", one, `{"version":1,"name":"Mine"}`)
	r.mei.want(403, "PUT", one, `{"version":1,"actions":[`+ruleComment("Instead")+`]}`)
	r.ada.want(400, "PUT", one, `{"version":1,"actions":[{"ruleKey":"gidora:request","parameters":{"url":"https://example.org"}}]}`)
	r.ada.want(200, "PUT", one, `{"version":1,"actions":[{"ruleKey":"gidora:request","parameters":{"url":"`+url+`"}}]}`)
	key := r.issue("Before")
	trial := r.ada.want(200, "POST", one+"/try", `{"issue":"`+key+`"}`)
	if strings.Contains(fmt.Sprint(trial.body), "private") || strings.Contains(fmt.Sprint(trial.body), secret) {
		t.Error("unsafe trial")
	}
	equal(t, "trial", r.count("SELECT count(*) FROM automation_requests"), 0)
	r.run()
	equal(t, "queued", r.ada.want(200, "GET", one+"/runs", "").at("values", 0, "queued"), true)
	equal(t, "not sent", len(receive.take()), 0)
	r.ada.want(204, "PUT", issuePath+"/"+key, `{"fields":{"summary":"After"}}`)
	restarted := &automation.Service{DB: r.db, Hooks: r.rules.Hooks}
	send := func() {
		if err := restarted.SendDue(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	receive.answer(503, "")
	send()
	got := receive.take()
	equal(t, "one request", len(got), 1)
	equal(t, "signed", got[0].signed(secret), true)
	equal(t, "fresh", got[0].at(t, "issue", "fields", "summary"), "After")
	r.exec("UPDATE automation_requests SET due_at=now()")
	receive.answer(400, "")
	send()
	retried := receive.take()
	equal(t, "retry", len(retried), 1)
	equal(t, "same identifier", retried[0].id(), got[0].id())
	equal(t, "given up", r.count("SELECT count(*) FROM automation_requests"), 0)
	equal(t, "failed", r.ada.want(200, "GET", one+"/runs", "").at("values", 0, "action"), float64(1))
	r.mei.want(200, "PUT", one, `{"version":2,"active":false}`)
	r.mei.want(403, "PUT", one, `{"version":3,"active":true}`)
	r.mei.want(204, "DELETE", one, "")
}

func TestRuleMessageLimit(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	group := newGroup(r.ada, "Readers", r.site.mei)
	r.ada.want(200, "POST", demoRoles+"/3", viewing(group))
	r.crowd(group, 99)
	id := r.rule(r.mei, "created", "", tell("reporter", "First"), tell("group:"+group+",reporter", "Second"))
	r.issue("At the limit")
	r.run()
	unread(r.mei, 2)
	equal(t, "once per action", r.count("SELECT count(*) FROM notifications WHERE kind = 'rule'"), 101)
	r.crowd(group, 1)
	r.issue("Too many")
	r.run()
	equal(t, "rolled back", r.count("SELECT count(*) FROM notifications WHERE kind = 'rule'"), 101)
	equal(t, "which failed", r.mei.want(200, "GET", rulePath+"/"+id+"/runs", "").at("values", 0, "action"), float64(2))
}

func TestRuleMessageAccessAtSend(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	smtp, emails := withMail(r.site)
	_, level := secureDemo(r.ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+r.noamID+`"}]}`)
	r.rule(r.ada, "created", "", tell("reporter", "{issue.summary}"))
	key := r.issue("Hidden before mail")
	r.run()
	unread(r.mei, 1)
	r.ada.want(204, "PUT", issuePath+"/"+key, `{"fields":{"security":{"id":"`+level+`"}}}`)
	unread(r.mei, 0)
	equal(t, "hidden before mail", deliver(r.site, emails, smtp), 0)
	r.issue("Inactive reporter")
	r.exec("UPDATE users SET active = false WHERE account_id = $1", r.site.mei)
	r.run()
	equal(t, "no new notification", r.count("SELECT count(*) FROM notifications WHERE kind = 'rule'"), 1)
}

func TestRuleRequestStops(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	receive := newReceiver(t)
	networks, err := outbound.ReadNetworks("127.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	r.rules.Hooks.Networks = networks
	action := `{"ruleKey":"gidora:request","parameters":{"url":"` + receive.url + `","secret":"only for this test"}}`
	id := r.rule(r.ada, "created", "", action)
	send := func() {
		if err := r.rules.SendDue(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	key := r.issue("Deleted")
	r.run()
	r.ada.want(204, "DELETE", issuePath+"/"+key, "")
	send()
	equal(t, "deleted", len(receive.take()), 0)
	receive.answer(400, "")
	for range 10 {
		r.issue("Undeliverable")
		r.run()
		send()
	}
	r.stopped(id, "failing", nil)
	equal(t, "ten attempts", len(receive.take()), 10)
	id = r.rule(r.ada, "created", "", action)
	r.issue("Lost rights")
	r.run()
	r.exec("UPDATE users SET administrator = false WHERE account_id = $1", r.site.ada)
	send()
	equal(t, "no request", len(receive.take()), 0)
	got := r.mei.want(200, "GET", rulePath+"/"+id, "")
	equal(t, "lost rights", got.at("stopped"), "permission")
	equal(t, "no url", got.at("actions", 0, "parameters", "url"), nil)
}
