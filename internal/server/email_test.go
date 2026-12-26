package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/occupysaas/gidora/internal/mail"
	"github.com/occupysaas/gidora/internal/mail/mailtest"
	"github.com/occupysaas/gidora/internal/notifications"
)

const mailSite = "https://gidora.example.com"

// withMail answers on the same database, but can send emails.
func withMail(s *site) (*mailtest.Server, notifications.Emails) {
	s.t.Helper()
	smtp := mailtest.New(s.t)
	sender, err := mail.New(mail.Config{Addr: smtp.Addr, From: "gidora@example.com", TLS: "off"}, mailSite)
	if err != nil {
		s.t.Fatal(err)
	}
	handler, err := New(Config{App: fstest.MapFS{}, DB: s.db, Mail: sender, FileLimit: fileLimit})
	if err != nil {
		s.t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	s.t.Cleanup(srv.Close)
	s.url = srv.URL
	return smtp, notifications.Emails{DB: s.db, Mail: sender, Site: mailSite}
}

// deliver sends what would be due in a minute, and says how much that was.
func deliver(s *site, e notifications.Emails, smtp *mailtest.Server) int {
	s.t.Helper()
	before := len(smtp.Messages())
	if _, err := s.db.Exec(s.t.Context(), "UPDATE notifications SET email_at = now() WHERE email_at IS NOT NULL"); err != nil {
		s.t.Fatal(err)
	}
	if err := e.SendDue(s.t.Context()); err != nil {
		s.t.Fatal(err)
	}
	return len(smtp.Messages()) - before
}

func TestNotificationEmails(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	smtp, emails := withMail(s)
	ada.want(201, "POST", issuePath, newIssueBody("Broken"))
	mei.want(204, "PUT", "/rest/gidora/1/language", `"de"`)
	mei.want(400, "PUT", "/rest/gidora/1/language", `"xx"`)
	assign := func(id string) { ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":`+id+`}`) }
	again := func() { assign("null"); assign(`"` + s.mei + `"`) }

	assign(`"` + s.mei + `"`)
	if err := emails.SendDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	equal(t, "too early", len(smtp.Messages()), 0)
	equal(t, "one", deliver(s, emails, smtp), 1)
	equal(t, "once", deliver(s, emails, smtp), 0)
	got := smtp.Messages()[0]
	equal(t, "to", got.To, "mei@example.com")
	for _, want := range []string{"Subject: [DEMO-1] Broken\r\n", "lang=3D\"de\"", mailSite + "/browse/DEMO-1", "zugewiesen"} {
		if !strings.Contains(strings.ReplaceAll(got.Data, "=\r\n", ""), want) {
			t.Errorf("no %q in %s", want, got.Data)
		}
	}

	again()
	id := mei.want(200, "GET", inbox, "").at("values", 0, "id").(string)
	mei.want(204, "PUT", inbox+"/"+id, `{"read":true}`)
	equal(t, "read", deliver(s, emails, smtp), 0)

	member := "/rest/gidora/1/project/DEMO/member/" + s.mei
	again()
	ada.want(204, "DELETE", member, "")
	equal(t, "without access", deliver(s, emails, smtp), 0)
	ada.want(204, "PUT", member+"?role=Member", "")

	// Both addresses in an email stop them, without signing in.
	_, rest, _ := strings.Cut(got.Data, "List-Unsubscribe: <"+mailSite+"/email/stop/")
	token, _, _ := strings.Cut(rest, ">")
	anyone := s.anonymous()
	anyone.want(404, "POST", "/rest/gidora/1/email-stop/wrong", "")
	for _, path := range []string{"/email/stop/", "/rest/gidora/1/email-stop/"} {
		mei.want(204, "PUT", "/rest/gidora/1/email-notifications", "true")
		anyone.want(204, "POST", path+token, "List-Unsubscribe=One-Click")
		equal(t, "off", mei.want(200, "GET", "/rest/gidora/1/email-notifications", "").body, false)
	}
	again()
	equal(t, "stopped", deliver(s, emails, smtp), 0)
}

func TestEmailRetries(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	smtp, emails := withMail(s)
	ada.want(201, "POST", issuePath, newIssueBody("Broken"))
	assign := func() {
		ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":null}`)
		ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":"`+s.mei+`"}`)
	}
	due := func() (n int) {
		if err := s.db.QueryRow(t.Context(), "SELECT count(*) FROM notifications WHERE email_at IS NOT NULL").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	now := func() {
		if _, err := s.db.Exec(t.Context(), "UPDATE notifications SET email_at = now() WHERE email_at IS NOT NULL"); err != nil {
			t.Fatal(err)
		}
	}

	assign()
	smtp.Answer("MAIL", "451 later")
	now()
	if err := emails.SendDue(t.Context()); err == nil {
		t.Error("a busy server gave no error")
	}
	equal(t, "waiting", due(), 1)
	smtp.Answer("MAIL", "ok")
	equal(t, "second try", deliver(s, emails, smtp), 1)
	equal(t, "done", due(), 0)

	// One person's mailbox doesn't hold up the others.
	assign()
	ada.want(201, "POST", issuePath, newIssueBody("Also broken"))
	ada.want(204, "PUT", issuePath+"/DEMO-2/assignee", `{"accountId":"`+s.mei+`"}`)
	smtp.Answer("RCPT", "450 mailbox busy")
	now()
	waiting := due()
	equal(t, "due", waiting, 2)
	if err := emails.SendDue(t.Context()); err != nil {
		t.Errorf("one mailbox stopped the rest: %v", err)
	}
	equal(t, "all wait", due(), waiting)
	var tried int
	if err := s.db.QueryRow(t.Context(), "SELECT count(*) FROM notifications WHERE email_at > now()").Scan(&tried); err != nil {
		t.Fatal(err)
	}
	equal(t, "all tried", tried, waiting)
	smtp.Answer("RCPT", "ok")
	equal(t, "later", deliver(s, emails, smtp), waiting)

	for _, answer := range []string{"554 spam", ""} {
		assign()
		smtp.Answer(".", answer)
		equal(t, "refused or unclear", deliver(s, emails, smtp), 0)
		equal(t, "not again", due(), 0)
	}
}

func TestPasswordLinkEmail(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	const send, test = "/rest/gidora/1/email/password-link", "/rest/gidora/1/email/test"
	ada := s.signIn("ada@example.com")
	equal(t, "off", ada.want(200, "GET", "/rest/gidora/1/email", "").at("server"), "")
	equal(t, "no email", ada.want(200, "GET", "/rest/gidora/1/session", "").at("email"), false)
	ada.want(409, "POST", test, "")
	ada.want(409, "POST", send, `{"token":"x"}`)

	smtp, _ := withMail(s)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	equal(t, "server", ada.want(200, "GET", "/rest/gidora/1/email", "").at("server"), smtp.Addr)
	equal(t, "email", ada.want(200, "GET", "/rest/gidora/1/session", "").at("email"), true)
	ada.want(204, "PUT", "/rest/gidora/1/language", `"fr"`)
	equal(t, "language", ada.want(200, "GET", "/rest/gidora/1/session", "").at("language"), "fr")
	token := ada.want(200, "POST", peoplePath, `{"name":"Noam","email":"noam@example.com","administrator":false}`).at("token").(string)
	for _, path := range []string{send, test} {
		mei.want(403, "POST", path, `{"token":"`+token+`"}`)
		s.anonymous().want(401, "POST", path, `{"token":"`+token+`"}`)
	}
	mei.want(403, "GET", "/rest/gidora/1/email", "")
	ada.want(404, "POST", send, `{"token":"wrong"}`)
	ada.want(204, "POST", send, `{"token":"`+token+`"}`)
	ada.want(204, "POST", test, "")
	got := smtp.Messages()
	equal(t, "messages", len(got), 2)
	equal(t, "to Noam", got[0].To, "noam@example.com")
	equal(t, "to Ada", got[1].To, "ada@example.com")
	if data := strings.ReplaceAll(got[0].Data, "=\r\n", ""); !strings.Contains(data, "/password#"+token) || !strings.Contains(data, `lang=3D"fr"`) {
		t.Errorf("the email is %s", data)
	}

	smtp.Answer("RCPT", "550 no such person")
	answer := ada.want(http.StatusBadGateway, "POST", send, `{"token":"`+token+`"}`)
	if text := answer.at("errorMessages", 0).(string); !strings.Contains(text, "no such person") {
		t.Errorf("the answer is %q", text)
	}
}
