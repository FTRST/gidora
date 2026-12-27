package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/events"
)

// delivery is a request that a receiver got.
type delivery struct {
	path   string
	header http.Header
	raw    []byte
	body   map[string]any
}

func (d delivery) kind() string { return fmt.Sprint(d.body["webhookEvent"]) }
func (d delivery) id() string   { return d.header.Get("X-Atlassian-Webhook-Identifier") }

func (d delivery) signed(secret string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(d.raw)
	return d.header.Get("X-Hub-Signature") == "sha256="+hex.EncodeToString(mac.Sum(nil))
}

// at follows map keys and list positions into the body.
func (d delivery) at(t *testing.T, path ...any) any {
	t.Helper()
	return reply{t, d.body}.at(path...)
}

func kinds(all []delivery) string {
	names := []string{}
	for _, d := range all {
		names = append(names, d.kind())
	}
	return strings.Join(names, " ")
}

// receiver takes every event until answer says otherwise.
type receiver struct {
	url    string
	mu     sync.Mutex
	got    []delivery
	status int
	retry  string
	during func(path string)
}

func newReceiver(t *testing.T) *receiver {
	r := &receiver{status: 200}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, err := io.ReadAll(req.Body)
		d := delivery{path: req.URL.Path, header: req.Header, raw: raw}
		if err = errors.Join(err, json.Unmarshal(raw, &d.body)); err != nil {
			t.Error(err)
		}
		r.mu.Lock()
		r.got = append(r.got, d)
		status, retry, during := r.status, r.retry, r.during
		r.mu.Unlock()
		if during != nil {
			during(d.path)
		}
		if retry != "" {
			w.Header().Set("Retry-After", retry)
		}
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "private details")
	}))
	t.Cleanup(srv.Close)
	r.url = srv.URL
	return r
}

func (r *receiver) answer(status int, retry string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status, r.retry = status, retry
}

// meanwhile sets what to do while the sender waits for the answer.
func (r *receiver) meanwhile(do func(path string)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.during = do
}

func (r *receiver) take() []delivery {
	r.mu.Lock()
	defer r.mu.Unlock()
	got := r.got
	r.got = nil
	return got
}

const everything = "jira:issue_created jira:issue_updated jira:issue_deleted comment_created comment_updated comment_deleted attachment_created attachment_deleted " +
	"sprint_created sprint_updated sprint_started sprint_closed sprint_deleted " +
	"project_created project_updated project_soft_deleted project_restored_deleted project_deleted"

func summary(text string) string { return fmt.Sprintf(`{"fields":{"summary":%q}}`, text) }

func TestIssueEvents(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.hook("/a", everything, `,"secret":"a very quiet secret"`)
	h.mei.want(201, "POST", issuePath, newIssueBody("First"))
	made := h.deliver()
	equal(t, "creating", kinds(made), "jira:issue_created")
	d := made[0]
	equal(t, "signature", d.signed("a very quiet secret"), true)
	equal(t, "content type", d.header.Get("Content-Type"), "application/json")
	equal(t, "first try", d.header.Get("X-Atlassian-Webhook-Retry"), "")
	equal(t, "actor", d.at(t, "user", "accountId"), h.site.mei)
	if at, ok := d.body["timestamp"].(float64); !ok || time.Since(time.UnixMilli(int64(at))).Abs() > time.Hour {
		t.Errorf("timestamp = %v", d.body["timestamp"])
	}

	// The issue looks as in our own answer, but without addresses of people.
	h.ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":"`+h.site.mei+`"}`)
	h.deliver()
	h.mei.want(204, "PUT", watchedIssue, `{"fields":{"summary":"Second","labels":["a"]}}`)
	sent := h.deliver()
	equal(t, "editing", kinds(sent), "jira:issue_updated")
	shown := h.ada.want(200, "GET", watchedIssue, "")
	for _, name := range []string{"summary", "labels", "status", "created", "updated", "issuetype", "priority"} {
		equal(t, name, fmt.Sprint(sent[0].at(t, "issue", "fields", name)), strings.ReplaceAll(fmt.Sprint(shown.at("fields", name)), h.url, "http://gidora.test"))
	}
	for name := range shown.at("fields").(map[string]any) {
		if _, ok := sent[0].at(t, "issue", "fields").(map[string]any)[name]; !ok {
			t.Errorf("the event has no %s", name)
		}
	}
	equal(t, "assignee", sent[0].at(t, "issue", "fields", "assignee", "displayName"), "Mei Tanaka")
	equal(t, "changes", len(sent[0].at(t, "changelog", "items").([]any)), 2)
	equal(t, "field", sent[0].at(t, "changelog", "items", 0, "field"), "summary")
	equal(t, "before", sent[0].at(t, "changelog", "items", 0, "fromString"), "First")
	equal(t, "after", sent[0].at(t, "changelog", "items", 0, "toString"), "Second")
	for _, d := range append(made, sent...) {
		if strings.Contains(string(d.raw), "@example.com") || strings.Contains(string(d.raw), "emailAddress") {
			t.Errorf("an email address was sent: %s", d.raw)
		}
	}
	// A save that changes nothing is no event.
	h.mei.want(204, "PUT", watchedIssue, summary("Second"))
	equal(t, "nothing", kinds(h.deliver()), "")

	h.mei.want(204, "POST", watchedIssue+"/transitions", `{"transition":{"id":"2"}}`)
	moved := h.deliver()
	equal(t, "moving", kinds(moved), "jira:issue_updated")
	equal(t, "status", moved[0].at(t, "changelog", "items", 0, "field"), "status")

	text := h.mei.want(201, "POST", watchedIssue+"/comment", commentBody("Hello")).at("id").(string)
	added := h.deliver()
	equal(t, "commenting", kinds(added), "comment_created")
	equal(t, "comment", added[0].at(t, "comment", "id"), text)
	equal(t, "its issue", added[0].at(t, "issue", "key"), "DEMO-1")
	h.mei.want(200, "PUT", watchedIssue+"/comment/"+text, commentBody("Bye"))
	equal(t, "editing a comment", kinds(h.deliver()), "comment_updated")
	h.ada.want(204, "DELETE", watchedIssue+"/comment/"+text, "")
	gone := h.deliver()
	equal(t, "deleting a comment", kinds(gone), "comment_deleted")
	equal(t, "who", gone[0].at(t, "user", "accountId"), h.site.ada)
	equal(t, "its author", gone[0].at(t, "comment", "author", "accountId"), h.site.mei)

	file := fmt.Sprint(h.mei.want(200, "POST", filesPath, form("a.txt", "text/plain", "a")).at(0, "id"))
	files := h.deliver()
	equal(t, "adding a file", kinds(files), "jira:issue_updated attachment_created")
	equal(t, "name", files[1].at(t, "attachment", "filename"), "a.txt")
	h.mei.want(204, "DELETE", filePath+file, "")
	files = h.deliver()
	equal(t, "deleting a file", kinds(files), "jira:issue_updated attachment_deleted")
	equal(t, "name", files[1].at(t, "attachment", "filename"), "a.txt")

	h.ada.want(204, "DELETE", watchedIssue, "")
	last := h.deliver()
	equal(t, "deleting", kinds(last), "jira:issue_deleted")
	equal(t, "what it was", last[0].at(t, "issue", "fields", "summary"), "Second")
	equal(t, "left", h.waiting(), 0)
}

func TestSprintAndProjectEvents(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.hook("/a", everything, "")
	plan := h.ada.planner()
	h.ada.issues(2)
	h.deliver()
	id := plan.create("One")
	equal(t, "create", kinds(h.deliver()), "sprint_created")
	plan.add(id, "DEMO-1", "DEMO-2")
	moved := h.deliver()
	equal(t, "add issues", kinds(moved), "jira:issue_updated jira:issue_updated")
	equal(t, "field", moved[0].at(t, "changelog", "items", 0, "field"), "sprint")
	plan.start(id)
	started := h.deliver()
	equal(t, "start", kinds(started), "sprint_started")
	equal(t, "state", started[0].at(t, "sprint", "state"), "active")
	h.ada.want(200, "POST", sprintPath+"/"+id, `{"goal":"More"}`)
	equal(t, "edit", kinds(h.deliver()), "sprint_updated")
	h.ada.want(204, "POST", "/rest/gidora/1/sprint/"+id+"/complete", `{"finished":0,"unfinished":2}`)
	equal(t, "close, without its issues", kinds(h.deliver()), "sprint_closed")
	h.ada.want(204, "DELETE", sprintPath+"/"+id, "")
	gone := h.deliver()
	equal(t, "delete", kinds(gone), "sprint_deleted")
	equal(t, "name", gone[0].at(t, "sprint", "name"), "One")

	h.ada.want(201, "POST", "/rest/api/3/project", `{"key":"NEW","name":"New"}`)
	made := h.deliver()
	equal(t, "new project", kinds(made), "project_created")
	equal(t, "lead", made[0].at(t, "project", "projectLead", "accountId"), h.site.ada)
	h.ada.want(200, "PUT", "/rest/api/3/project/NEW", `{"name":"Newer"}`)
	equal(t, "rename", kinds(h.deliver()), "project_updated")
	h.ada.want(204, "DELETE", "/rest/api/3/project/NEW", "")
	trashed := h.deliver()
	equal(t, "to the trash", kinds(trashed), "project_soft_deleted")
	equal(t, "name", trashed[0].at(t, "project", "name"), "Newer")
	project := trashed[0].at(t, "project", "id").(string)
	h.ada.want(200, "POST", "/rest/api/3/project/"+project+"/restore", "")
	equal(t, "back", kinds(h.deliver()), "project_restored_deleted")
	h.ada.want(204, "DELETE", "/rest/api/3/project/NEW", "")
	h.ada.want(204, "DELETE", "/rest/api/3/project/"+project+"?enableUndo=false", "")
	equal(t, "for good from the trash", kinds(h.deliver()), "project_soft_deleted project_deleted")
	h.ada.want(204, "DELETE", "/rest/api/3/project/DEMO?enableUndo=false", "")
	equal(t, "for good at once", kinds(h.deliver()), "project_deleted")
}

func TestWebhookQueue(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.mei.want(201, "POST", issuePath, newIssueBody("First"))
	equal(t, "without webhooks", h.waiting(), 0)
	off := h.hook("/off", everything, `,"active":false`)
	h.hook("/comments", "comment_created", "")
	h.mei.want(204, "PUT", watchedIssue, summary("Second"))
	equal(t, "without one that listens", h.waiting(), 0)

	// What is rolled back never happened.
	h.hook("/a", "jira:issue_updated", "")
	undo := errors.New("undo")
	err := pgx.BeginFunc(t.Context(), h.db, func(tx pgx.Tx) error {
		if err := events.Queue(t.Context(), tx, events.Event{Kind: events.IssueUpdated, Actor: h.site.ada, Issue: 10000}); err != nil {
			t.Error(err)
		}
		return undo
	})
	if !errors.Is(err, undo) {
		t.Fatal(err)
	}
	equal(t, "rolled back", h.waiting(), 0)

	// A webhook that is being deleted doesn't hold up or break an edit.
	h.mei.want(204, "PUT", watchedIssue, summary("Third"))
	equal(t, "one waits", h.waiting(), 1)
	h.exec("DELETE FROM webhooks WHERE name = '/a'")
	equal(t, "gone with its webhook", h.waiting(), 0)
	h.mei.want(204, "PUT", watchedIssue, summary("Fourth"))
	equal(t, "off", h.state(off).at("waiting"), float64(0))
	equal(t, "nothing arrived", len(h.deliver()), 0)
}

// What the owner can't see any more when it is sent isn't sent.
func TestWebhookOwner(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.mei.want(201, "POST", issuePath, newIssueBody("First"))
	id := h.hook("/a", everything, "")
	h.exec("UPDATE users SET administrator = true WHERE account_id = $1", h.site.mei)

	for _, lose := range []string{"administrator = false", "active = false"} {
		h.mei.want(204, "PUT", watchedIssue, summary("Before "+lose))
		h.exec("UPDATE users SET "+lose+" WHERE account_id = $1", h.site.ada)
		equal(t, lose, kinds(h.deliver()), "")
		h.mei.want(204, "PUT", watchedIssue, summary("After "+lose))
		seen := h.mei.want(200, "GET", webhookPath+"/"+id, "")
		equal(t, "state", seen.at("state"), "ownerLost")
		equal(t, "waiting", seen.at("waiting"), float64(1))
		h.exec("UPDATE users SET administrator = true, active = true WHERE account_id = $1", h.site.ada)
		equal(t, "with rights again", kinds(h.deliver()), "jira:issue_updated")
	}

	// Another change doesn't make someone the owner. Taking over does.
	h.exec("UPDATE users SET administrator = false WHERE account_id = $1", h.site.ada)
	equal(t, "renamed", h.mei.want(200, "PUT", webhookPath+"/"+id, `{"name":"Mine"}`).at("state"), "ownerLost")
	taken := h.mei.want(200, "PUT", webhookPath+"/"+id, `{"takeOver":true}`)
	equal(t, "state", taken.at("state"), "on")
	equal(t, "owner", taken.at("owner", "accountId"), h.site.mei)
	h.mei.want(204, "PUT", watchedIssue, summary("Mine"))
	equal(t, "sent for Mei", kinds(h.deliver()), "jira:issue_updated")
}

func TestWebhookPrivacy(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.mei.want(201, "POST", issuePath, newIssueBody("First"))
	h.hook("/a", everything, "")

	// An administrator can read limited comments, and the event says that it is one.
	body := limitedBody(mentioning(), `{"type":"role","value":"Member"}`)
	comment := h.mei.want(201, "POST", watchedIssue+"/comment", body).at("id").(string)
	got := h.deliver()
	equal(t, "limited", kinds(got), "comment_created")
	equal(t, "visibility", got[0].at(t, "comment", "visibility", "type"), "role")

	// Deleted before its turn: only the deletion is told.
	h.mei.want(200, "PUT", watchedIssue+"/comment/"+comment, commentBody("Changed"))
	h.mei.want(204, "DELETE", watchedIssue+"/comment/"+comment, "")
	equal(t, "comment", kinds(h.deliver()), "comment_deleted")
	h.mei.want(204, "PUT", watchedIssue, summary("Second"))
	h.ada.want(204, "DELETE", watchedIssue, "")
	equal(t, "issue", kinds(h.deliver()), "jira:issue_deleted")

	// Nobody sees what is in the trash.
	h.mei.want(201, "POST", issuePath, newIssueBody("Third"))
	h.ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	equal(t, "trash", kinds(h.deliver()), "project_soft_deleted")
	equal(t, "left", h.waiting(), 0)
}

func TestWebhookQuery(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	id := h.hook("/a", everything, `,"jql":"summary ~ zebra ORDER BY created"`)
	h.mei.want(201, "POST", issuePath, newIssueBody("A zebra"))
	h.mei.want(201, "POST", issuePath, newIssueBody("A horse"))
	equal(t, "matching", kinds(h.deliver()), "jira:issue_created")
	h.mei.want(201, "POST", issuePath+"/DEMO-2/comment", commentBody("Hello"))
	equal(t, "a comment elsewhere", kinds(h.deliver()), "")
	// It counts how the issue is afterwards.
	h.mei.want(204, "PUT", watchedIssue, summary("A donkey"))
	equal(t, "no longer matching", kinds(h.deliver()), "")
	h.mei.want(204, "PUT", watchedIssue, summary("A zebra again"))
	equal(t, "matching again", kinds(h.deliver()), "jira:issue_updated")
	h.ada.want(204, "DELETE", issuePath+"/DEMO-2", "")
	h.ada.want(204, "DELETE", watchedIssue, "")
	gone := h.deliver()
	equal(t, "deleted", kinds(gone), "jira:issue_deleted")
	equal(t, "which", gone[0].at(t, "issue", "key"), "DEMO-1")
	h.ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"name":"Zoo"}`)
	equal(t, "without an issue", kinds(h.deliver()), "project_updated")
	equal(t, "still on", h.state(id).at("state"), "on")

	// A query that has stopped working turns the webhook off, whoever notices first.
	h.mei.want(201, "POST", issuePath, newIssueBody("Another"))
	h.mei.want(201, "POST", issuePath, newIssueBody("And another"))
	for _, notice := range []func(){
		func() { h.mei.want(204, "PUT", issuePath+"/DEMO-3", summary("Changed")); h.deliver() },
		func() { h.ada.want(204, "DELETE", issuePath+"/DEMO-3", "") },
	} {
		h.ada.want(200, "PUT", webhookPath+"/"+id, `{"active":true,"jql":""}`)
		h.exec("UPDATE webhooks SET jql = 'project = GONE'")
		notice()
		seen := h.state(id)
		equal(t, "state", seen.at("state"), "invalidQuery")
		equal(t, "active", seen.at("active"), false)
		if text, _ := seen.at("queryProblem").(string); !strings.Contains(text, "project") {
			t.Errorf("the problem is %q", text)
		}
		h.ada.want(400, "PUT", webhookPath+"/"+id, `{"active":true}`)
	}
	equal(t, "nothing arrived", kinds(h.receiver.take()), "")
	fixed := h.ada.want(200, "PUT", webhookPath+"/"+id, `{"active":true,"jql":"project = DEMO"}`)
	equal(t, "state", fixed.at("state"), "on")
	equal(t, "problem", fixed.at("queryProblem"), nil)
}

func TestWebhookRetries(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.ada.issues(2)
	id := h.hook("/a", "jira:issue_updated", "")
	h.receiver.answer(503, "")
	for _, text := range []string{"A", "B"} {
		h.mei.want(204, "PUT", watchedIssue, summary(text))
	}
	h.mei.want(204, "PUT", issuePath+"/DEMO-2", summary("C"))
	first := h.deliver()
	equal(t, "one try, then a pause", len(first), 1)
	equal(t, "state", h.state(id).at("state"), "failing")
	equal(t, "status", h.state(id).at("lastTry", "status"), float64(503))

	// B waits for A, and the other issue doesn't.
	other := h.after(11 * time.Second)
	equal(t, "one more", len(other), 1)
	equal(t, "of the other issue", other[0].at(t, "issue", "key"), "DEMO-2")
	h.receiver.answer(200, "")
	rest := h.after(2 * time.Minute)
	names := []string{}
	for _, d := range rest {
		names = append(names, fmt.Sprint(d.at(t, "changelog", "items", 0, "toString")))
	}
	equal(t, "in order", strings.Join(names, ""), "ABC")
	equal(t, "the same event", rest[0].id(), first[0].id())
	equal(t, "says that it is a retry", rest[0].header.Get("X-Atlassian-Webhook-Retry"), "1")
	if first[0].id() == "" || rest[1].id() == rest[0].id() {
		t.Error("each event needs an ID of its own")
	}
	equal(t, "state", h.state(id).at("state"), "on")
	equal(t, "failing since", h.state(id).at("failingSince"), nil)

	// A conflict can pass.
	h.receiver.answer(409, "")
	h.mei.want(204, "PUT", watchedIssue, summary("Conflict"))
	equal(t, "409", len(h.deliver()), 1)
	h.receiver.answer(200, "")
	equal(t, "after 409", len(h.after(2*time.Minute)), 1)

	// These answers won't change, and a redirect isn't followed.
	for n, status := range []int{400, 404, 410, 302, 307} {
		h.receiver.answer(status, "")
		h.mei.want(204, "PUT", watchedIssue, summary(fmt.Sprint("Refused ", status)))
		got := h.deliver()
		equal(t, fmt.Sprint(status), len(got), 1)
		equal(t, "where", got[0].path, "/a")
		equal(t, "given up", h.waiting(), 0)
		equal(t, "lost", h.state(id).at("lost"), float64(n+1))
	}

	// The receiver says when, within limits.
	for wait, limit := range map[string]time.Duration{"7200": 2 * time.Hour, "9999999": 6 * time.Hour} {
		h.receiver.answer(429, wait)
		h.mei.want(204, "PUT", watchedIssue, summary("Slowly "+wait))
		equal(t, "a try", len(h.deliver()), 1)
		h.receiver.answer(200, "")
		equal(t, "too early", len(h.after(limit-time.Minute)), 0)
		equal(t, "in time", len(h.after(2*time.Minute)), 1)
	}
}

func TestWebhookGivesUp(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.ada.issues(1)
	id := h.hook("/a", "jira:issue_updated", "")
	h.receiver.answer(500, "")
	h.mei.want(204, "PUT", watchedIssue, summary("A"))
	tries := len(h.deliver())
	for range 60 {
		tries += len(h.after(30 * time.Minute))
	}
	equal(t, "tries", tries, 8)
	equal(t, "waiting", h.waiting(), 0)
	equal(t, "lost", h.state(id).at("lost"), float64(1))
	equal(t, "state", h.state(id).at("state"), "failing")

	// Three days without a success.
	h.later = 73 * time.Hour
	h.mei.want(204, "PUT", watchedIssue, summary("B"))
	h.mei.want(204, "PUT", watchedIssue, summary("C"))
	h.exec("UPDATE webhook_events SET created_at = now() + interval '73 hours'")
	equal(t, "a last try", len(h.deliver()), 1)
	seen := h.state(id)
	equal(t, "state", seen.at("state"), "unreachable")
	equal(t, "lost", seen.at("lost"), float64(3))
	h.mei.want(204, "PUT", watchedIssue, summary("D"))
	equal(t, "nothing is queued", h.waiting(), 0)
	h.receiver.answer(200, "")
	seen = h.ada.want(200, "PUT", webhookPath+"/"+id, `{"active":true}`)
	equal(t, "state", seen.at("state"), "on")
	equal(t, "lost", seen.at("lost"), float64(0))

	// Events that waited too long.
	h.later = 0
	h.mei.want(204, "PUT", watchedIssue, summary("E"))
	h.exec("UPDATE webhook_events SET created_at = now() - interval '49 hours'")
	h.mei.want(204, "PUT", watchedIssue, summary("F"))
	left := h.deliver()
	equal(t, "only the new one", len(left), 1)
	equal(t, "which", left[0].at(t, "changelog", "items", 0, "toString"), "F")
	equal(t, "lost", h.state(id).at("lost"), float64(1))
	h.exec(`INSERT INTO webhook_events (webhook_id, kind, actor, about, project_id)
		SELECT $1::bigint, 'project_updated', 'nobody', 'project ' || n, 999999 FROM generate_series(1, 10003) n`, id)
	h.mei.want(204, "PUT", watchedIssue, summary("G"))
	h.exec("UPDATE webhook_events SET due_at = now() + interval '1 day' WHERE kind = 'project_updated' AND id < (SELECT max(id) - 1 FROM webhook_events)")
	h.deliver()
	equal(t, "too many", h.state(id).at("lost"), float64(5))
}

// Two senders share the work: each event goes out once, and in order.
func TestTwoWebhookSenders(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.ada.issues(1)
	h.hook("/a", "jira:issue_updated", "")
	h.hook("/b", "jira:issue_updated", "")
	var mu sync.Mutex
	busy := map[string]int{}
	h.receiver.meanwhile(func(path string) {
		mu.Lock()
		if busy[path]++; busy[path] > 1 {
			t.Errorf("two requests to %s at once", path)
		}
		mu.Unlock()
		time.Sleep(5 * time.Millisecond)
		mu.Lock()
		busy[path]--
		mu.Unlock()
	})
	for n := range 10 {
		h.mei.want(204, "PUT", watchedIssue, summary(fmt.Sprint(n)))
	}
	// A sender ends when the other one has the last webhook, so both may have to look again.
	for h.waiting() > 0 {
		var both sync.WaitGroup
		for range 2 {
			both.Go(func() {
				if err := h.hooks.SendDue(t.Context()); err != nil {
					t.Error(err)
				}
			})
		}
		both.Wait()
	}
	got := map[string][]string{}
	for _, d := range h.receiver.take() {
		got[d.path] = append(got[d.path], fmt.Sprint(d.at(t, "changelog", "items", 0, "toString")))
	}
	want := []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}
	if !slices.Equal(got["/a"], want) || !slices.Equal(got["/b"], want) {
		t.Errorf("got %v", got)
	}
}

// A webhook that changes while its event is on the way.
func TestWebhookChangesWhileSending(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.ada.issues(1)
	id := h.hook("/a", "jira:issue_updated", "")
	h.receiver.answer(500, "")
	h.receiver.meanwhile(func(string) {
		if status, err := h.ada.send("PUT", webhookPath+"/"+id, `{"active":false}`); err != nil || status != 200 {
			t.Errorf("turning off: %d %v", status, err)
		}
	})
	h.mei.want(204, "PUT", watchedIssue, summary("A"))
	h.mei.want(204, "PUT", watchedIssue, summary("B"))
	equal(t, "the one on the way", len(h.deliver()), 1)
	equal(t, "state", h.state(id).at("state"), "off")
	equal(t, "failures don't count", h.state(id).at("lastTry"), nil)
	equal(t, "waiting", h.waiting(), 0)
}
