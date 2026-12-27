package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/occupysaas/gidora/internal/api"
)

// tries reads the deliveries of a webhook, newest first.
func (h *hookSite) tries(id, query string) []api.WebhookDelivery {
	h.t.Helper()
	raw, err := json.Marshal(h.ada.want(200, "GET", webhookPath+"/"+id+"/deliveries"+query, "").body)
	var page api.WebhookDeliveries
	if err == nil {
		err = json.Unmarshal(raw, &page)
	}
	if err != nil {
		h.t.Fatal(err)
	}
	return page.Values
}

func (h *hookSite) again(status int, id, delivery string) reply {
	h.t.Helper()
	return h.ada.want(status, "POST", webhookPath+"/"+id+"/deliveries/"+delivery+"/send", "")
}

func aboutName(d api.WebhookDelivery) string {
	if d.About.Name == nil {
		return "(hidden)"
	}
	return *d.About.Name
}

func TestWebhookDeliveries(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.ada.issues(1)
	id := h.hook("/a?key=in-the-address", everything, `,"secret":"a very quiet secret"`)
	path := webhookPath + "/" + id + "/deliveries"
	equal(t, "nothing yet", len(h.tries(id, "")), 0)

	h.receiver.answer(503, "")
	h.mei.want(204, "PUT", watchedIssue, summary("A telling title"))
	first := h.deliver()
	got := h.tries(id, "")
	equal(t, "how many", len(got), 1)
	d := got[0]
	equal(t, "identifier", d.Identifier, first[0].id())
	equal(t, "event", string(d.Event), "jira:issue_updated")
	equal(t, "type", string(d.About.Type), "issue")
	equal(t, "key", aboutName(d), "DEMO-1")
	equal(t, "status", *d.Status, int32(503))
	equal(t, "problem", d.Problem == nil, true)
	equal(t, "attempt", d.Attempt, int32(1))
	equal(t, "waits", d.Waiting, true)
	equal(t, "again", d.Again, false)
	equal(t, "happened", d.Happened.UnixMilli(), int64(first[0].body["timestamp"].(float64)))

	h.receiver.answer(200, "")
	h.after(2 * time.Minute)
	got = h.tries(id, "")
	equal(t, "how many", len(got), 2)
	equal(t, "newest first", *got[0].Status, int32(200))
	equal(t, "second try", got[0].Attempt, int32(2))
	equal(t, "the same event", got[0].Identifier, d.Identifier)
	equal(t, "can be sent again", got[0].Again, true)
	equal(t, "the older try can't", got[1].Again || got[1].Waiting, false)

	// Neither what was sent nor what came back is kept.
	kept := fmt.Sprint(h.ada.want(200, "GET", path, "").body)
	var row string
	if err := h.db.QueryRow(t.Context(), "SELECT string_agg(d::text, ' ') FROM webhook_deliveries d").Scan(&row); err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"telling title", "private details", "quiet secret", "in-the-address", "@example.com"} {
		if strings.Contains(kept+row, private) {
			t.Errorf("%q is in %s %s", private, kept, row)
		}
	}

	// A failed connection.
	h.exec("UPDATE webhooks SET url = 'https://169.254.169.254'")
	h.mei.want(204, "PUT", watchedIssue, summary("B"))
	h.deliver()
	d = h.tries(id, "?maxResults=1")[0]
	equal(t, "problem", string(*d.Problem), "address")
	equal(t, "status", d.Status == nil, true)

	// The test and what the JQL leaves out aren't listed.
	before := len(h.tries(id, ""))
	h.ada.want(200, "POST", webhookPath+"/"+id+"/test", "")
	h.ada.want(200, "PUT", webhookPath+"/"+id, `{"jql":"summary ~ zebra"}`)
	h.mei.want(204, "PUT", watchedIssue, summary("C"))
	h.deliver()
	equal(t, "nothing new", len(h.tries(id, "")), before)

	h.ada.want(204, "DELETE", webhookPath+"/"+id, "")
	h.ada.want(404, "GET", path, "")
	equal(t, "gone with the webhook", h.count("SELECT count(*) FROM webhook_deliveries"), 0)
}

func TestWebhookDeliveryAccess(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.ada.issues(1)
	id, other := h.hook("/a", "jira:issue_updated", ""), h.hook("/b", "sprint_closed", "")
	h.mei.want(204, "PUT", watchedIssue, summary("A"))
	h.deliver()
	delivery := h.tries(id, "")[0].Id
	path := webhookPath + "/" + id + "/deliveries"
	for _, call := range [][2]string{{"GET", path}, {"POST", path + "/" + delivery + "/send"}, {"POST", path + "/999/send"}, {"GET", webhookPath + "/999/deliveries"}} {
		h.anonymous().want(401, call[0], call[1], "")
		h.mei.want(403, call[0], call[1], "")
	}
	for _, missing := range []string{"999", "x", "99999999999999999999"} {
		h.ada.want(404, "GET", webhookPath+"/"+missing+"/deliveries", "")
		h.again(404, missing, delivery)
		h.again(404, id, missing)
	}
	h.again(404, other, delivery)
	for _, wrong := range []string{"startAt=-1", "startAt=x", "maxResults=-1"} {
		h.ada.want(400, "GET", path+"?"+wrong, "")
	}
	equal(t, "nothing was queued", h.waiting(), 0)
}

// Names are there only while whoever asks can see what they name.
func TestWebhookDeliveryNames(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	id := h.hook("/a", everything, "")
	plan := h.ada.planner()
	h.ada.issues(2)
	plan.create("Summer")
	h.ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"name":"Zoo"}`)
	h.deliver()
	names := func() string {
		all := []string{}
		for _, d := range h.tries(id, "") {
			all = append(all, string(d.Event)+" "+aboutName(d))
		}
		return strings.Join(all, ", ")
	}
	equal(t, "names", names(), "project_updated Zoo, sprint_created Summer, jira:issue_created DEMO-2, jira:issue_created DEMO-1")

	h.ada.want(204, "DELETE", watchedIssue, "")
	h.deliver()
	got := h.tries(id, "")
	equal(t, "deletion", string(got[0].Event)+" "+aboutName(got[0]), "jira:issue_deleted (hidden)")
	equal(t, "still an ID", got[0].About.Id, got[4].About.Id)
	equal(t, "can't be sent again", got[0].Again || got[4].Again, false)
	for _, n := range []int{0, 4} {
		if h.again(409, id, got[n].Id).at("errors", "gone") == nil {
			t.Error("no reason")
		}
	}

	h.ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	h.deliver()
	if text := names(); strings.Contains(text, "Zoo") || strings.Contains(text, "Summer") || strings.Contains(text, "DEMO") {
		t.Errorf("the trash shows in %s", text)
	}
}

func TestSendWebhookAgain(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.ada.issues(1)
	id := h.hook("/a", everything, "")
	h.mei.want(204, "PUT", watchedIssue, summary("Old"))
	first := h.deliver()[0]
	h.mei.want(204, "PUT", watchedIssue, summary("New"))
	h.deliver()
	old := h.tries(id, "")[1].Id

	h.again(204, id, old)
	if h.again(409, id, old).at("errors", "waiting") == nil {
		t.Error("no reason")
	}
	equal(t, "once in the queue", h.waiting(), 1)
	h.mei.want(204, "PUT", watchedIssue, summary("Newest"))
	sent := h.deliver()
	equal(t, "how many", len(sent), 2)
	d := sent[0]
	equal(t, "identifier", d.id(), first.id())
	equal(t, "a repetition", d.header.Get("X-Atlassian-Webhook-Retry"), "1")
	equal(t, "timestamp", d.body["timestamp"], first.body["timestamp"])
	equal(t, "who", d.at(t, "user", "accountId"), h.site.mei)
	equal(t, "what changed", d.at(t, "changelog", "items", 0, "toString"), "Old")
	equal(t, "how it is now", d.at(t, "issue", "fields", "summary"), "Newest")
	equal(t, "then the new one", sent[1].at(t, "changelog", "items", 0, "toString"), "Newest")
	got := h.tries(id, "")
	equal(t, "number of the try", got[1].Attempt, int32(2))
	equal(t, "only the last can be sent again", got[3].Again, false)

	// It counts as new, or it would be dropped for its age.
	h.later = 6 * 24 * time.Hour
	h.exec("UPDATE webhook_deliveries SET happened_at = happened_at - interval '6 days'")
	h.again(204, id, got[1].Id)
	h.exec("UPDATE webhook_events SET created_at = created_at + interval '6 days', due_at = due_at + interval '6 days'")
	late := h.deliver()
	equal(t, "after days", len(late), 1)
	equal(t, "third", late[0].header.Get("X-Atlassian-Webhook-Retry"), "2")

	// It is tried as often as any other.
	h.receiver.answer(500, "")
	h.again(204, id, h.tries(id, "")[0].Id)
	h.exec("UPDATE webhook_events SET created_at = created_at + interval '6 days', due_at = due_at + interval '6 days'")
	tries := len(h.deliver())
	for range 60 {
		tries += len(h.after(30 * time.Minute))
	}
	equal(t, "tries", tries, 8)
	equal(t, "number", h.tries(id, "")[0].Attempt, int32(11))
}

func TestSendWebhookAgainRefused(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.ada.issues(1)
	h.exec("UPDATE users SET administrator = true WHERE account_id = $1", h.site.mei)
	id := h.hook("/a", everything, "")
	comment := h.mei.want(201, "POST", watchedIssue+"/comment", commentBody("Hello")).at("id").(string)
	h.deliver()
	delivery := h.tries(id, "")[0].Id
	refused := func(reason string) {
		t.Helper()
		out := h.mei.want(409, "POST", webhookPath+"/"+id+"/deliveries/"+delivery+"/send", "")
		if out.at("errors", reason) == nil {
			t.Errorf("no %s in %v", reason, out.body)
		}
		equal(t, reason+": waiting", h.waiting(), 0)
	}
	change := func(body string) { t.Helper(); h.mei.want(200, "PUT", webhookPath+"/"+id, body) }

	change(`{"active":false}`)
	refused("off")
	change(`{"active":true}`)
	h.exec("UPDATE users SET administrator = false WHERE account_id = $1", h.site.ada)
	refused("owner")
	h.exec("UPDATE users SET administrator = true WHERE account_id = $1", h.site.ada)
	change(`{"jql":"summary ~ zebra"}`)
	refused("gone")
	h.exec("UPDATE webhooks SET jql = 'project = NOPE'")
	refused("jql")
	change(`{"jql":""}`)
	h.mei.want(204, "DELETE", watchedIssue+"/comment/"+comment, "")
	h.deliver()
	refused("gone")

	// Gone between asking and sending.
	h.mei.want(204, "PUT", watchedIssue, summary("A"))
	h.deliver()
	h.again(204, id, h.tries(id, "")[0].Id)
	h.ada.want(204, "DELETE", watchedIssue, "")
	equal(t, "only the deletion", kinds(h.deliver()), "jira:issue_deleted")
}

func TestForgetWebhookDeliveries(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.ada.issues(1)
	id, other := h.hook("/a", "jira:issue_updated", ""), h.hook("/b", "sprint_closed", "")
	add := func(hook string, rows int, age string) {
		h.exec(`INSERT INTO webhook_deliveries (webhook_id, identifier, kind, actor, about, project_id, gone, happened_at, tried_at, took_ms, attempt, status)
			SELECT $1::bigint, gen_random_uuid(), 'project_updated', 'nobody', 'project 1', 1, false, now(), now() - $3::interval, 5, 1, 200 FROM generate_series(1, $2::integer)`, hook, rows, age)
	}
	add(id, 105, "1 hour")
	add(other, 3, "1 hour")
	h.mei.want(204, "PUT", watchedIssue, summary("A"))
	h.deliver()
	equal(t, "the last 100", h.count("SELECT count(*) FROM webhook_deliveries WHERE webhook_id = "+id), 100)
	equal(t, "of this one only", h.count("SELECT count(*) FROM webhook_deliveries WHERE webhook_id = "+other), 3)
	equal(t, "the newest stayed", string(h.tries(id, "")[0].Event), "jira:issue_updated")

	page := h.ada.want(200, "GET", webhookPath+"/"+id+"/deliveries?startAt=95&maxResults=10", "")
	equal(t, "total", page.at("total"), float64(100))
	equal(t, "last page", page.at("isLast"), true)
	equal(t, "on it", len(page.at("values").([]any)), 5)
	equal(t, "first page", h.ada.want(200, "GET", webhookPath+"/"+id+"/deliveries", "").at("isLast"), false)

	// Old ones aren't shown, even before they are removed.
	add(other, 1200, "8 days")
	equal(t, "shown", len(h.tries(other, "?maxResults=100")), 3)
	if err := h.hooks.Forget(t.Context()); err != nil {
		t.Fatal(err)
	}
	equal(t, "left", h.count("SELECT count(*) FROM webhook_deliveries"), 103)
}

// A webhook that is deleted while its event is on the way leaves nothing behind.
func TestDeleteWebhookWhileSending(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.ada.issues(1)
	id := h.hook("/a", "jira:issue_updated", "")
	h.receiver.meanwhile(func(string) {
		if status, err := h.ada.send("DELETE", webhookPath+"/"+id, ""); err != nil || status != 204 {
			t.Errorf("deleting: %d %v", status, err)
		}
	})
	h.mei.want(204, "PUT", watchedIssue, summary("A"))
	equal(t, "the one on the way", len(h.deliver()), 1)
	equal(t, "deliveries", h.count("SELECT count(*) FROM webhook_deliveries"), 0)
	equal(t, "waiting", h.waiting(), 0)
}
