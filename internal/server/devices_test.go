package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/occupysaas/gidora/internal/notifications"
	"github.com/occupysaas/gidora/internal/push/pushtest"
)

const (
	devicesPath        = "/rest/gidora/1/devices"
	deviceSettingsPath = "/rest/gidora/1/device-settings"
)

// deviceSite is a site where Mei has a device and is in DEMO, and Ada makes
// things happen on DEMO-1.
type deviceSite struct {
	*site
	ada, mei, noam *client
	noamID         string
	service        *pushtest.Service
	alerts         notifications.Alerts
	browser        pushtest.Browser
}

func newDeviceSite(t *testing.T) *deviceSite {
	t.Helper()
	s, ada, mei, noam, noamID := newIssueSite(t)
	d := &deviceSite{site: s, ada: ada, mei: mei, noam: noam, noamID: noamID, service: &pushtest.Service{}}
	d.service.Answer(201, nil)
	d.alerts = notifications.Alerts{DB: s.db, Site: mailSite, HTTP: d.service}
	d.browser = pushtest.NewBrowser(t, "https://push.example.net/mei")
	ada.want(204, "PUT", deviceSettingsPath, `{"enabled":true}`)
	mei.want(204, "PUT", devicesPath, d.browser.Body("Firefox, Linux"))
	ada.want(201, "POST", issuePath, newIssueBody("A secret plan"))
	mei.want(204, "POST", watchedIssue+"/watchers", `"`+s.mei+`"`)
	return d
}

func (d *deviceSite) assign() {
	d.t.Helper()
	d.ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":null}`)
	d.ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":"`+d.site.mei+`"}`)
}

// deliver sends what waits, as if its time had come, and returns the texts.
func (d *deviceSite) deliver() (texts []map[string]string) {
	d.t.Helper()
	d.exec("UPDATE push_queue SET due_at = now()")
	if err := d.alerts.SendDue(d.t.Context()); err != nil {
		d.t.Fatal(err)
	}
	for _, r := range d.service.Take() {
		text, err := d.browser.Read(r.Body)
		if err != nil {
			d.t.Fatalf("%s got something that Mei's browser can't read: %v", r.URL, err)
		}
		var message map[string]string
		if err := json.Unmarshal([]byte(text), &message); err != nil {
			d.t.Fatal(err)
		}
		texts = append(texts, message)
	}
	return texts
}

func (d *deviceSite) sends(what string, want int) {
	d.t.Helper()
	equal(d.t, what, len(d.deliver()), want)
}

func (d *deviceSite) waiting() int { return d.count("SELECT count(*) FROM push_queue") }

func TestDevices(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	browser := pushtest.NewBrowser(t, "https://push.example.net/one")
	session := func() any { return mei.want(200, "GET", "/rest/gidora/1/session", "").at("push") }
	for _, path := range []string{devicesPath, deviceSettingsPath} {
		s.anonymous().want(401, "GET", path, "")
		s.anonymous().want(401, "PUT", path, `{}`)
	}
	token := ada.want(201, "POST", "/rest/gidora/1/tokens", `{"name":"Script"}`).at("token").(string)
	s.withToken("ada@example.com", token).want(403, "PUT", deviceSettingsPath, `{"enabled":true}`)
	s.withToken("ada@example.com", token).want(403, "PUT", devicesPath, browser.Body("Script"))
	mei.want(403, "GET", deviceSettingsPath, "")
	mei.want(403, "PUT", deviceSettingsPath, `{"enabled":true}`)
	ada.want(400, "PUT", deviceSettingsPath, `{}`)

	equal(t, "at first", ada.want(200, "GET", deviceSettingsPath, "").at("enabled"), false)
	equal(t, "session", session(), false)
	equal(t, "no key", mei.want(200, "GET", devicesPath, "").at("key"), nil)
	mei.want(409, "PUT", devicesPath, browser.Body("Firefox"))

	// Two at once agree on one key, and turning it off and on keeps it.
	var both sync.WaitGroup
	for range 2 {
		both.Go(func() {
			if status, err := ada.send("PUT", deviceSettingsPath, `{"enabled":true}`); err != nil || status != 204 {
				t.Errorf("turning on: %d %v", status, err)
			}
		})
	}
	both.Wait()
	equal(t, "session", session(), true)
	key := mei.want(200, "GET", devicesPath, "").at("key").(string)
	equal(t, "length of the key", len(key), 87)
	ada.want(204, "PUT", deviceSettingsPath, `{"enabled":false}`)
	ada.want(204, "PUT", deviceSettingsPath, `{"enabled":true}`)
	equal(t, "the same key", noam.want(200, "GET", devicesPath, "").at("key"), key)

	for _, endpoint := range []string{"", "http://push.example.net/", "https://127.0.0.1/", "https://[::ffff:10.0.0.1]/", "https://localhost/", "https://push.example.net:22/"} {
		bad := browser
		bad.Endpoint = endpoint
		mei.want(400, "PUT", devicesPath, bad.Body("Firefox"))
	}
	mei.want(400, "PUT", devicesPath, browser.Body(" "))
	mei.want(400, "PUT", devicesPath, browser.Body(strings.Repeat("a", 101)))
	mei.want(400, "PUT", devicesPath, `{"endpoint":"https://push.example.net/","p256dh":"AA","auth":"AA","name":"Firefox"}`)

	mei.want(204, "PUT", devicesPath, browser.Body("Firefox"))
	mei.want(204, "PUT", devicesPath, browser.Body("Firefox, Linux"))
	list := mei.want(200, "GET", devicesPath, "")
	equal(t, "devices", len(list.at("devices").([]any)), 1)
	equal(t, "name", list.at("devices", 0, "name"), "Firefox, Linux")
	equal(t, "this one", list.at("devices", 0, "current"), true)
	other := s.signIn("mei@example.com").want(200, "GET", devicesPath, "")
	equal(t, "from another browser", other.at("devices", 0, "current"), false)
	if text := fmt.Sprint(list.body, other.body); strings.Contains(text, "push.example.net") {
		t.Errorf("the address is in %s", text)
	}
	id := list.at("devices", 0, "id").(string)
	equal(t, "Noam's devices", len(noam.want(200, "GET", devicesPath, "").at("devices").([]any)), 0)
	noam.want(404, "DELETE", devicesPath+"/"+id, "")
	mei.want(404, "DELETE", devicesPath+"/x", "")
	mei.want(204, "DELETE", devicesPath+"/"+id, "")
	mei.want(404, "DELETE", devicesPath+"/"+id, "")

	for i := range 10 {
		browser.Endpoint = fmt.Sprintf("https://push.example.net/%d", i)
		s.signIn("mei@example.com").want(204, "PUT", devicesPath, browser.Body("Phone"))
	}
	browser.Endpoint = "https://push.example.net/more"
	mei.want(409, "PUT", devicesPath, browser.Body("One too many"))
	noam.want(204, "PUT", devicesPath, browser.Body("Someone else’s"))
}

func TestAlerts(t *testing.T) {
	t.Parallel()
	d := newDeviceSite(t)
	d.mei.want(204, "PUT", "/rest/gidora/1/language", `"de"`)
	d.assign()
	if err := d.alerts.SendDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	equal(t, "too early", len(d.service.Take()), 0)

	d.exec("UPDATE push_queue SET due_at = now()")
	// Two senders at once share the work.
	var both sync.WaitGroup
	for range 2 {
		both.Go(func() {
			if err := d.alerts.SendDue(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	both.Wait()
	sent := d.service.Take()
	if len(sent) != 1 {
		t.Fatalf("sent %d", len(sent))
	}
	equal(t, "to", sent[0].URL, "https://push.example.net/mei")
	equal(t, "encoding", sent[0].Header.Get("Content-Encoding"), "aes128gcm")
	if ttl := sent[0].Header.Get("TTL"); len(ttl) != 4 || ttl > "3600" {
		t.Errorf("it is kept for %s seconds", ttl)
	}
	text, err := d.browser.Read(sent[0].Body)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "text", text, `{"body":"Ihnen wurde ein Vorgang zugewiesen","lang":"de","tag":"assignment-DEMO-1","title":"DEMO-1","url":"/browse/DEMO-1"}`)
	equal(t, "nothing waits", d.waiting(), 0)

	events := map[string]func(){
		"mention": func() {
			d.ada.want(201, "POST", watchedIssue+"/comment", `{"body":`+mentioning(d.site.mei)+`}`)
		},
		"comment": func() { addComment(d.ada, "DEMO-1", "Private words") },
		"status": func() {
			id := d.ada.want(200, "GET", watchedIssue+"/transitions", "").at("transitions", 0, "id").(string)
			d.ada.want(204, "POST", watchedIssue+"/transitions", `{"transition":{"id":"`+id+`"}}`)
		},
	}
	for kind, happen := range events {
		happen()
		got := d.deliver()
		if len(got) != 1 {
			t.Fatalf("%s: %v", kind, got)
		}
		equal(t, "tag", got[0]["tag"], kind+"-DEMO-1")
		if all := fmt.Sprint(got[0]); strings.Contains(all, "Ada") || strings.Contains(all, "secret") || strings.Contains(all, "words") {
			t.Errorf("%s says too much: %s", kind, all)
		}
	}
}

func TestAlertsNotSent(t *testing.T) {
	t.Parallel()
	d := newDeviceSite(t)
	const general = "/rest/gidora/1/notification-settings"
	member := "/rest/gidora/1/project/DEMO/member/" + d.site.mei

	d.assign()
	id := d.mei.want(200, "GET", inbox, "").at("values", 0, "id").(string)
	d.mei.want(204, "PUT", inbox+"/"+id, `{"read":true}`)
	d.sends("read", 0)

	d.assign()
	d.mei.want(204, "PUT", projectSettingsPath+"/DEMO", `{"assignment":"app"}`)
	d.sends("only in the app, chosen while it waits", 0)
	d.mei.want(204, "PUT", general, `{"assignment":"app"}`)
	d.mei.want(204, "PUT", projectSettingsPath+"/DEMO", `{"assignment":"all"}`)
	d.assign()
	d.sends("the project counts", 1)

	d.assign()
	d.ada.want(204, "DELETE", member, "")
	d.sends("without access", 0)
	d.ada.want(204, "PUT", member+"?role=Member", "")

	comment := d.ada.want(201, "POST", watchedIssue+"/comment", `{"body":`+mentioning(d.site.mei)+`}`).at("id").(string)
	d.exec("UPDATE comments SET visibility = 'role' WHERE id = $1", comment) // of a role that is gone
	d.sends("a comment that became limited", 0)

	d.assign()
	d.exec("UPDATE push_queue SET created_at = now() - interval '61 minutes'")
	d.sends("too old", 0)
	equal(t, "nothing waits", d.waiting(), 0)

	d.assign()
	d.ada.want(204, "PUT", deviceSettingsPath, `{"enabled":false}`)
	d.sends("turned off", 0)
	d.assign()
	equal(t, "while it is off", d.waiting(), 0)
	d.ada.want(204, "PUT", deviceSettingsPath, `{"enabled":true}`)
	d.assign()
	d.sends("on again", 1)

	d.assign()
	d.exec("UPDATE sessions SET expires_at = now() WHERE account_id = $1", d.site.mei)
	d.sends("an expired session", 0)
}

func TestAlertsInQuietHours(t *testing.T) {
	t.Parallel()
	d := newDeviceSite(t)
	d.mei.want(204, "PUT", schedulePath, `{"timeZone":"UTC",`+everyNight+`}`)
	at := func(text string) {
		t.Helper()
		now, err := time.Parse("2006-01-02T15:04", text)
		if err != nil {
			t.Fatal(err)
		}
		d.alerts.Now = func() time.Time { return now }
		d.exec("UPDATE push_queue SET created_at = $1", now)
	}
	d.assign()
	at("2049-01-05T23:30")
	d.sends("at night", 0)
	at("2049-01-06T07:00")
	d.sends("not made up for", 0)
	d.assign()
	at("2049-01-06T12:00")
	d.sends("in the daytime", 1)
	// A daily summary is about emails.
	d.mei.want(204, "PUT", schedulePath, atEight)
	d.assign()
	at("2049-01-06T12:00")
	d.sends("with a daily summary", 1)
}

func TestAlertRetries(t *testing.T) {
	t.Parallel()
	d := newDeviceSite(t)
	wait := func() (seconds int) {
		return d.count("SELECT coalesce(max(round(extract(epoch FROM due_at - now()))), 0)::int FROM push_queue")
	}
	near := func(what string, got, want int) {
		t.Helper()
		if got < want-20 || got > want+20 {
			t.Errorf("%s: %d seconds, want %d", what, got, want)
		}
	}
	d.assign()
	d.service.Answer(500, nil)
	d.sends("first try", 1)
	near("after the first", wait(), 30)
	d.service.Answer(0, nil)
	d.sends("second try", 1)
	near("after the second", wait(), 120)
	d.service.Answer(429, http.Header{"Retry-After": {"900"}})
	d.sends("third try", 1)
	near("as the service asks", wait(), 900)
	d.sends("last try", 1)
	equal(t, "given up", d.waiting(), 0)

	d.assign()
	d.service.Answer(400, nil)
	d.sends("refused", 1)
	equal(t, "not again", d.waiting(), 0)

	for _, status := range []int{404, 410} {
		d.mei.want(204, "PUT", devicesPath, d.browser.Body("Firefox"))
		d.assign()
		d.service.Answer(status, nil)
		d.sends("gone", 1)
		equal(t, "devices", len(d.mei.want(200, "GET", devicesPath, "").at("devices").([]any)), 0)
	}
}

func TestDevicesEndWithTheSession(t *testing.T) {
	t.Parallel()
	d := newDeviceSite(t)
	devices := func() int { return d.count("SELECT count(*) FROM push_devices") }
	again := func(c *client) {
		t.Helper()
		c.want(204, "PUT", devicesPath, d.browser.Body("Firefox"))
		equal(t, "devices", devices(), 1)
	}
	d.assign()
	d.mei.want(204, "DELETE", "/rest/gidora/1/session", "")
	equal(t, "after signing out", devices(), 0)
	equal(t, "nothing waits", d.waiting(), 0)

	// Someone else in the same browser, with and without turning alerts on.
	mei := d.signIn("mei@example.com")
	again(mei)
	d.assign()
	mei.want(200, "POST", "/rest/gidora/1/session", fmt.Sprintf(`{"email":"noam@example.com","password":%q}`, password))
	equal(t, "after Noam signed in", devices(), 0)
	again(d.signIn("mei@example.com"))
	d.assign()
	again(d.noam)
	d.sends("the browser is Noam's now", 0)

	mei = d.signIn("mei@example.com")
	again(mei)
	d.signIn("mei@example.com").want(204, "PUT", passwordPath, `{"current":"`+password+`","password":"`+password+`"}`)
	equal(t, "after a new password elsewhere", devices(), 0)

	again(d.noam)
	d.ada.want(204, "PUT", peoplePath+"/"+d.noamID, `{"active":false}`)
	equal(t, "after deactivation", devices(), 0)
}
