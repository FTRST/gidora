package server

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/occupysaas/gidora/internal/outbound"
	"github.com/occupysaas/gidora/internal/webhooks"
)

const webhookPath = "/rest/gidora/1/webhook"

func webhookBody(name, url, more string) string {
	return fmt.Sprintf(`{"name":%q,"url":%q,"events":["jira:issue_updated"]%s}`, name, url, more)
}

func TestManageWebhooks(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	made := ada.want(201, "POST", webhookPath, webhookBody(" Chat ", "https://chat.example.com/a?b=c", `,"jql":"project = DEMO","secret":"a very quiet secret"`))
	id := made.at("id").(string)
	one := webhookPath + "/" + id

	for _, call := range [][3]string{
		{"GET", webhookPath}, {"POST", webhookPath, webhookBody("x", "https://a.example.com", "")}, {"GET", one},
		{"PUT", one, `{"active":false}`}, {"DELETE", one}, {"POST", one + "/test"}, {"GET", webhookPath + "/999"},
	} {
		s.anonymous().want(401, call[0], call[1], call[2])
		mei.want(403, call[0], call[1], call[2])
	}
	token := ada.want(201, "POST", "/rest/gidora/1/tokens", `{"name":"Script"}`).at("token").(string)
	script := s.withToken("ada@example.com", token)
	for _, missing := range []string{"999", "x", "99999999999999999999"} {
		script.want(404, "GET", webhookPath+"/"+missing, "")
		script.want(404, "PUT", webhookPath+"/"+missing, `{}`)
		script.want(404, "DELETE", webhookPath+"/"+missing, "")
		script.want(404, "POST", webhookPath+"/"+missing+"/test", "")
	}

	equal(t, "name", made.at("name"), "Chat")
	equal(t, "state", made.at("state"), "on")
	equal(t, "signed", made.at("signed"), true)
	equal(t, "owner", made.at("owner", "accountId"), s.ada)
	equal(t, "address", made.at("url"), "https://chat.example.com/a?b=c")
	changed := script.want(200, "PUT", one, `{"name":"Team chat","active":false}`)
	equal(t, "turned off", changed.at("state"), "off")
	equal(t, "still signed", changed.at("signed"), true)
	equal(t, "the same query", changed.at("jql"), "project = DEMO")
	list := ada.want(200, "GET", webhookPath, "")
	equal(t, "how many", len(list.body.([]any)), 1)
	if text := fmt.Sprint(made.body, changed.body, list.body); strings.Contains(text, "quiet secret") {
		t.Errorf("the secret is in %s", text)
	}
	equal(t, "without a secret", ada.want(200, "PUT", one, `{"secret":""}`).at("signed"), false)
	ada.want(204, "DELETE", one, "")
	ada.want(404, "GET", one, "")
}

func TestWebhookErrors(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	const good = "https://chat.example.com/a"
	id := ada.want(201, "POST", webhookPath, webhookBody("Chat", good, "")).at("id").(string)
	for body, field := range map[string]string{
		webhookBody(" ", good, ""):                                         "name",
		webhookBody(strings.Repeat("a", 101), good, ""):                    "name",
		`{"name":"a","url":"` + good + `","events":[]}`:                    "events",
		`{"name":"a","url":"` + good + `"}`:                                "events",
		`{"name":"a","url":"` + good + `","events":["issue_seen"]}`:        "events",
		webhookBody("a", good, `,"secret":"short"`):                        "secret",
		webhookBody("a", good, `,"secret":"`+strings.Repeat("a", 256)+`"`): "secret",
		webhookBody("a", good, `,"jql":"project ="`):                       "jql",
		webhookBody("a", good, `,"jql":"project = NOPE"`):                  "jql",
		webhookBody("a", good, `,"jql":"nothing = 1"`):                     "jql",
	} {
		if message := ada.want(400, "POST", webhookPath, body).at("errors", field); message == nil {
			t.Errorf("no error of %s for %.200s", field, body)
		}
	}
	for _, url := range []string{
		"", "chat.example.com", "ftp://chat.example.com/", "https://", "https:///a", "https://a.example.com:/", "https://me:pass@a.example.com/", "https://a.example.com/#b",
		"http://a.example.com/", "http://127.0.0.1/", "https://127.0.0.1/", "https://10.0.0.1:8443/", "https://169.254.169.254/latest", "https://[::1]/",
		"https://[::ffff:10.0.0.1]/", "https://[fe80::1]/", "https://[fd00:ec2::254]/", "https://a.example.com/" + strings.Repeat("a", 2048),
	} {
		if message := ada.want(400, "POST", webhookPath, webhookBody("a", url, "")).at("errors", "url"); message == nil {
			t.Errorf("%.60s was accepted", url)
		}
		ada.want(400, "PUT", webhookPath+"/"+id, fmt.Sprintf(`{"url":%q}`, url))
	}
	equal(t, "nothing changed", ada.want(200, "GET", webhookPath+"/"+id, "").at("url"), good)

	s.exec(`INSERT INTO webhooks (name, url, events, owner) SELECT 'n', 'https://a.example.com', '{sprint_closed}', $1 FROM generate_series(1, 49)`, s.ada)
	ada.want(409, "POST", webhookPath, webhookBody("One too many", good, ""))
}

// hookSite is a site with a receiver on this computer, which it may reach.
type hookSite struct {
	*site
	ada, mei *client
	hooks    *webhooks.Service
	receiver *receiver
	later    time.Duration
}

func newHookSite(t *testing.T) *hookSite {
	t.Helper()
	s, ada, mei, _, _ := newIssueSite(t)
	h := &hookSite{site: s, ada: ada, mei: mei, receiver: newReceiver(t)}
	h.hooks = h.sender("127.0.0.0/8")
	handler, err := New(Config{App: fstest.MapFS{}, DB: s.db, FileLimit: fileLimit, Webhooks: h.hooks})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return h
}

// sender returns a service that isn't connected to a server yet.
func (h *hookSite) sender(networks string) *webhooks.Service {
	h.t.Helper()
	open, err := outbound.ReadNetworks(networks)
	if err != nil {
		h.t.Fatal(err)
	}
	return &webhooks.Service{DB: h.db, Networks: open, Host: "gidora.test", Now: func() time.Time { return time.Now().Add(h.later) }}
}

// hook adds a webhook of Ada that hears of these events, separated by spaces.
func (h *hookSite) hook(path, events, more string) (id string) {
	h.t.Helper()
	body := fmt.Sprintf(`{"name":%q,"url":%q,"events":["%s"]%s}`, path, h.receiver.url+path, strings.ReplaceAll(events, " ", `","`), more)
	return h.ada.want(201, "POST", webhookPath, body).at("id").(string)
}

func (h *hookSite) state(id string) reply {
	h.t.Helper()
	return h.ada.want(200, "GET", webhookPath+"/"+id, "")
}

// deliver sends what is due and returns what arrived.
func (h *hookSite) deliver() []delivery {
	h.t.Helper()
	if err := h.hooks.SendDue(h.t.Context()); err != nil {
		h.t.Fatal(err)
	}
	return h.receiver.take()
}

// after is deliver at a later time.
func (h *hookSite) after(wait time.Duration) []delivery {
	h.t.Helper()
	h.later += wait
	return h.deliver()
}

func (h *hookSite) waiting() int { return h.count("SELECT count(*) FROM webhook_events") }

func TestWebhookTest(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	id := h.hook("/a", "jira:issue_created", `,"active":false,"secret":"a very quiet secret"`)
	test := func() reply { return h.ada.want(200, "POST", webhookPath+"/"+id+"/test", "") }
	equal(t, "status", test().at("status"), float64(200))
	got := h.receiver.take()
	equal(t, "how many", len(got), 1)
	equal(t, "event", got[0].body["webhookEvent"], "gidora:test")
	equal(t, "signed", got[0].signed("a very quiet secret"), true)

	h.receiver.answer(404, "")
	out := test()
	equal(t, "status", out.at("status"), float64(404))
	if text := fmt.Sprint(out.body); strings.Contains(text, "private details") {
		t.Errorf("the answer is shown: %s", text)
	}
	equal(t, "doesn't count", h.state(id).at("lastTry"), nil)

	// Whatever is wrong with an address, the answer is the same.
	h.hooks = h.sender("10.0.0.0/8")
	handler, err := New(Config{App: fstest.MapFS{}, DB: h.db, Webhooks: h.hooks})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	h.url = srv.URL
	h.receiver.take()
	port := h.receiver.url[strings.LastIndexByte(h.receiver.url, ':'):]
	for _, url := range []string{h.receiver.url, "https://localhost" + port, "http://localhost" + port, "https://127.0.0.1:1", "https://[::ffff:127.0.0.1]" + port, "https://169.254.169.254", "https://nowhere.invalid"} {
		h.exec("UPDATE webhooks SET url = $1", url) // also those that saving refuses
		out := test()
		equal(t, url, out.at("problem"), "address")
		equal(t, url+": status", out.at("status"), nil)
	}
	equal(t, "nothing arrived", len(h.receiver.take()), 0)
}
