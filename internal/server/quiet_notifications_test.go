package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/occupysaas/gidora/internal/mail/mailtest"
	"github.com/occupysaas/gidora/internal/notifications"
)

const (
	schedulePath        = "/rest/gidora/1/email-schedule"
	projectSettingsPath = "/rest/gidora/1/notification-settings/project"
)

// quietSite is a site where Mei gets emails and the test sets the clock.
// Its dates are far ahead, because the list in the app hides what is 90 days old by
// the real clock.
type quietSite struct {
	*site
	ada, mei *client
	smtp     *mailtest.Server
	emails   notifications.Emails
	now      time.Time
}

func newQuietSite(t *testing.T, schedule string) *quietSite {
	t.Helper()
	s, ada, mei, _, _ := newIssueSite(t)
	q := &quietSite{site: s, ada: ada, mei: mei}
	q.smtp, q.emails = withMail(s)
	q.emails.Now = func() time.Time { return q.now }
	for _, name := range []string{"One", "Two", "Three"} {
		ada.want(201, "POST", issuePath, newIssueBody(name))
	}
	mei.want(204, "PUT", schedulePath, schedule)
	return q
}

func (q *quietSite) at(text string) {
	q.t.Helper()
	var err error
	if q.now, err = time.Parse("2006-01-02T15:04", text); err != nil {
		q.t.Fatal(err)
	}
}

func (q *quietSite) exec(sql string, args ...any) {
	q.t.Helper()
	if _, err := q.db.Exec(q.t.Context(), sql, args...); err != nil {
		q.t.Fatal(err)
	}
}

// assign gives Mei an issue, as if it were now on the test's clock.
func (q *quietSite) assign(key string) {
	q.t.Helper()
	var last int64
	if err := q.db.QueryRow(q.t.Context(), "SELECT coalesce(max(id), 0) FROM notifications").Scan(&last); err != nil {
		q.t.Fatal(err)
	}
	q.ada.want(204, "PUT", issuePath+"/"+key+"/assignee", `{"accountId":null}`)
	q.ada.want(204, "PUT", issuePath+"/"+key+"/assignee", `{"accountId":"`+q.site.mei+`"}`)
	q.stamp(last)
}

func (q *quietSite) stamp(after int64) {
	q.t.Helper()
	q.exec("UPDATE notifications SET created_at = $1, email_at = $1::timestamptz + interval '1 minute' WHERE id > $2", q.now, after)
}

// sends says how many emails go out at a time.
func (q *quietSite) sends(at string, want int) {
	q.t.Helper()
	q.at(at)
	before := len(q.smtp.Messages())
	if err := q.emails.SendDue(q.t.Context()); err != nil {
		q.t.Fatal(err)
	}
	equal(q.t, "emails at "+at, len(q.smtp.Messages())-before, want)
}

// last is the newest email without the line breaks of its encoding.
func (q *quietSite) last() string {
	q.t.Helper()
	all := q.smtp.Messages()
	if len(all) == 0 {
		q.t.Fatal("there is no email")
	}
	return strings.ReplaceAll(all[len(all)-1].Data, "=\r\n", "")
}

func (q *quietSite) waiting() (n int) {
	q.t.Helper()
	if err := q.db.QueryRow(q.t.Context(), "SELECT count(*) FROM notifications WHERE email_at IS NOT NULL").Scan(&n); err != nil {
		q.t.Fatal(err)
	}
	return n
}

const (
	everyNight = `"quiet":{"from":"22:00","to":"07:00","days":["monday","tuesday","wednesday","thursday","friday","saturday","sunday"]}`
	atEight    = `{"timeZone":"UTC","daily":"08:00"}`
)

func TestEmailSchedule(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	s.anonymous().want(401, "GET", schedulePath, "")
	s.anonymous().want(401, "PUT", schedulePath, atEight)
	usual := mei.want(200, "GET", schedulePath, "")
	equal(t, "zone", usual.at("timeZone"), "UTC")
	equal(t, "at once", usual.at("daily"), nil)
	equal(t, "quiet", usual.at("quiet"), nil)

	for _, body := range []string{
		`null`, `{}`, `{"timeZone":""}`, `{"timeZone":"Local"}`, `{"timeZone":"Mars/Base"}`, `{"timeZone":"../UTC"}`, `{"timeZone":"posix/UTC"}`,
		`{"timeZone":"UTC","daily":"8:00"}`, `{"timeZone":"UTC","daily":"08:15"}`, `{"timeZone":"UTC","daily":"24:00"}`, `{"timeZone":"UTC","daily":""}`,
		`{"timeZone":"UTC","quiet":{"from":"08:00","to":"08:00","days":["monday"]}}`,
		`{"timeZone":"UTC","quiet":{"from":"08:00","to":"09:00","days":[]}}`,
		`{"timeZone":"UTC","quiet":{"from":"08:00","to":"09:00","days":["monday","monday"]}}`,
		`{"timeZone":"UTC","quiet":{"from":"08:00","to":"09:00","days":["someday"]}}`,
		`{"timeZone":"UTC","quiet":{"from":"08:00","days":["monday"]}}`,
	} {
		mei.want(400, "PUT", schedulePath, body)
	}
	equal(t, "still at once", mei.want(200, "GET", schedulePath, "").at("daily"), nil)

	mei.want(204, "PUT", schedulePath, `{"timeZone":"Asia/Calcutta","daily":"08:30","quiet":{"from":"22:00","to":"07:00","days":["sunday","monday"]}}`)
	saved := mei.want(200, "GET", schedulePath, "")
	equal(t, "daily", saved.at("daily"), "08:30")
	equal(t, "from", saved.at("quiet", "from"), "22:00")
	equal(t, "to", saved.at("quiet", "to"), "07:00")
	equal(t, "days", len(saved.at("quiet", "days").([]any)), 2)

	// Only Mei and administrators see her time zone.
	noam := s.signIn("noam@example.com")
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+noam.want(200, "GET", "/rest/api/3/myself", "").at("accountId").(string), "")
	user := "/rest/api/3/user?accountId=" + s.mei
	equal(t, "own", mei.want(200, "GET", "/rest/api/3/myself", "").at("timeZone"), "Asia/Calcutta")
	equal(t, "for administrators", ada.want(200, "GET", user, "").at("timeZone"), "Asia/Calcutta")
	equal(t, "for others", noam.want(200, "GET", user, "").at("timeZone"), "UTC")
	members := noam.want(200, "GET", "/rest/gidora/1/project/DEMO/member", "")
	for i := range members.body.([]any) {
		equal(t, "member", members.at(i, "timeZone"), "UTC")
	}

	mei.want(204, "PUT", schedulePath, `{"timeZone":"UTC"}`)
	equal(t, "off", mei.want(200, "GET", schedulePath, "").at("quiet"), nil)
}

func TestDailySummary(t *testing.T) {
	t.Parallel()
	q := newQuietSite(t, `{"timeZone":"Asia/Kolkata","daily":"08:00"}`) // 02:30 UTC
	q.ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	q.ada.want(204, "PUT", "/rest/gidora/1/project/SHOP/member/"+q.site.mei, "")
	q.ada.want(201, "POST", issuePath, strings.Replace(newIssueBody("Four"), "DEMO", "SHOP", 1))
	q.at("2049-01-04T10:00")
	q.assign("DEMO-1")
	q.at("2049-01-04T10:01")
	q.assign("SHOP-1")
	q.at("2049-01-04T10:02")
	q.assign("DEMO-2")
	q.at("2049-01-04T10:03")
	q.assign("DEMO-1")
	unread(q.mei, 4) // at once in the app
	q.sends("2049-01-04T10:05", 0)
	q.sends("2049-01-05T02:29", 0)
	q.sends("2049-01-05T02:30", 1)
	got := q.last()
	for _, want := range []string{"Subject: Unread notifications: 4\r\n", "List-Unsubscribe: <" + mailSite + "/email/stop/", mailSite + "/notifications?unread=3Dtrue"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
	// By project and issue, each with the newest last.
	from := 0
	for _, want := range []string{"Shop", "SHOP-1 Four", "Demo", "DEMO-2 Two", "DEMO-1 One", "- Ada Bello", "- Ada Bello"} {
		i := strings.Index(got[from:], want)
		if i < 0 {
			t.Fatalf("no %q in its place in %s", want, got)
		}
		from += i + len(want)
	}
	q.sends("2049-01-05T02:31", 0)

	// The next one is on the next day, also with an earlier time.
	q.at("2049-01-05T03:00")
	q.assign("DEMO-1")
	q.assign("DEMO-2")
	q.mei.want(204, "PUT", schedulePath, `{"timeZone":"Asia/Kolkata","daily":"10:00"}`)
	q.sends("2049-01-05T04:30", 0)
	q.sends("2049-01-06T04:30", 1)

	// One is like a single email. Nothing to say is no email.
	q.at("2049-01-06T05:00")
	q.assign("DEMO-3")
	q.sends("2049-01-06T05:01", 0)
	q.sends("2049-01-07T04:30", 1)
	if got := q.last(); !strings.Contains(got, "Subject: [DEMO-3] Three\r\n") {
		t.Errorf("the email is %s", got)
	}
	q.at("2049-01-07T05:00")
	q.assign("DEMO-3")
	q.sends("2049-01-07T05:01", 0)
	q.mei.want(204, "POST", inbox+"/read", `{"through":"`+q.mei.want(200, "GET", inbox, "").at("values", 0, "id").(string)+`"}`)
	q.sends("2049-01-08T04:30", 0)
	equal(t, "nothing waits", q.waiting(), 0)
}

func TestLongSummary(t *testing.T) {
	t.Parallel()
	q := newQuietSite(t, atEight)
	q.exec(`INSERT INTO notifications (recipient, issue_id, kind, actor)
		SELECT $1, i.id, 'assignment', $2 FROM issues i, generate_series(1, 53) WHERE i.summary = 'One'`, q.site.mei, q.site.ada)
	q.at("2049-01-04T10:00")
	q.stamp(0)
	q.sends("2049-01-04T10:01", 0)
	q.sends("2049-01-05T08:00", 1)
	got := q.last()
	text, _, _ := strings.Cut(got, "text/html")
	equal(t, "events", strings.Count(text, "\r\n- "), 50)
	if !strings.Contains(got, "Subject: Unread notifications: 53\r\n") || !strings.Contains(text, "not shown here: 3\r\n") {
		t.Errorf("the email is %s", got)
	}
}

func TestSummaryAfterLosingAccess(t *testing.T) {
	t.Parallel()
	q := newQuietSite(t, atEight)
	member := "/rest/gidora/1/project/DEMO/member/" + q.site.mei
	q.ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	q.ada.want(204, "PUT", "/rest/gidora/1/project/SHOP/member/"+q.site.mei, "")
	for _, name := range []string{"Four", "Five"} {
		q.ada.want(201, "POST", issuePath, strings.Replace(newIssueBody(name), "DEMO", "SHOP", 1))
	}
	q.at("2049-01-04T10:00")
	for _, key := range []string{"DEMO-1", "SHOP-1", "SHOP-2"} {
		q.assign(key)
	}
	q.sends("2049-01-04T10:01", 0)
	q.ada.want(204, "DELETE", member, "")
	q.sends("2049-01-05T08:00", 1)
	if got := q.last(); !strings.Contains(got, "Subject: Unread notifications: 2\r\n") || strings.Contains(got, "DEMO") || strings.Contains(got, "not shown") {
		t.Errorf("the email is %s", got)
	}
	q.ada.want(204, "PUT", member+"?role=Member", "")
	q.sends("2049-01-06T08:00", 0) // nothing old

	// A comment that is limited later, beside one that stays.
	q.mei.want(204, "POST", watchersPath, `"`+q.site.mei+`"`)
	q.at("2049-01-06T10:00")
	id := q.ada.want(201, "POST", watchedIssue+"/comment", commentBody("Secret")).at("id").(string)
	var last int64
	if err := q.db.QueryRow(t.Context(), "SELECT max(id) - 1 FROM notifications").Scan(&last); err != nil {
		t.Fatal(err)
	}
	q.stamp(last)
	q.sends("2049-01-06T10:01", 0)
	equal(t, "held", q.waiting(), 1)
	// Without the code that deletes the message, so that only the email's own check counts.
	q.exec("UPDATE comments SET visibility = 'role' WHERE id = $1::text::bigint", id)
	q.sends("2049-01-07T08:00", 0)

	// Someone who can't sign in any more gets nothing.
	q.at("2049-01-07T10:00")
	q.assign("DEMO-1")
	q.assign("DEMO-2")
	q.exec("UPDATE users SET active = false WHERE account_id = $1", q.site.mei)
	q.sends("2049-01-08T08:00", 0)
}

func TestQuietHours(t *testing.T) {
	t.Parallel()
	q := newQuietSite(t, `{"timeZone":"America/New_York",`+everyNight+`}`) // 03:00 to 12:00 UTC
	q.at("2049-01-04T15:00")
	q.assign("DEMO-1")
	q.assign("DEMO-2")
	q.sends("2049-01-04T15:01", 2) // awake: one by one
	q.at("2049-01-05T02:59")
	q.assign("DEMO-1")
	q.sends("2049-01-05T03:00", 0)
	q.at("2049-01-05T06:00")
	q.assign("DEMO-2")
	unread(q.mei, 4)
	q.sends("2049-01-05T06:01", 0)
	q.sends("2049-01-05T11:59", 0)
	q.sends("2049-01-05T12:00", 1)
	if got := q.last(); !strings.Contains(got, "Subject: Unread notifications: 2\r\n") {
		t.Errorf("the email is %s", got)
	}

	// The night when clocks go forward ends an hour earlier in UTC.
	q.at("2049-03-14T04:00")
	q.assign("DEMO-1")
	q.sends("2049-03-14T04:01", 0)
	q.sends("2049-03-14T10:59", 0)
	q.sends("2049-03-14T11:00", 1)
	// And the one when they go back an hour later.
	q.at("2049-11-07T03:00")
	q.assign("DEMO-1")
	q.sends("2049-11-07T03:01", 0)
	q.sends("2049-11-07T11:00", 0)
	q.sends("2049-11-07T12:00", 1)
	equal(t, "nothing waits", q.waiting(), 0)
}

func TestChangeScheduleWhileWaiting(t *testing.T) {
	t.Parallel()
	q := newQuietSite(t, atEight)
	q.at("2049-01-04T10:00")
	q.assign("DEMO-1")
	q.assign("DEMO-2")
	q.sends("2049-01-04T10:01", 0)
	// An hour that comes sooner, one that comes later, and at once.
	q.mei.want(204, "PUT", schedulePath, `{"timeZone":"UTC","daily":"12:00"}`)
	q.sends("2049-01-04T11:00", 0)
	q.mei.want(204, "PUT", schedulePath, `{"timeZone":"UTC","daily":"18:00"}`)
	q.sends("2049-01-04T12:00", 0)
	equal(t, "still there", q.waiting(), 2)
	q.mei.want(204, "PUT", schedulePath, `{"timeZone":"UTC"}`)
	q.sends("2049-01-04T12:05", 1)
	q.mei.want(204, "PUT", schedulePath, `{"timeZone":"UTC","daily":"18:00"}`)
	q.sends("2049-01-04T18:00", 0)

	q.at("2049-01-04T19:00")
	q.assign("DEMO-1")
	q.sends("2049-01-04T19:01", 0)
	// Where the last summary was already on the 5th, the next one is on the 6th.
	q.mei.want(204, "PUT", schedulePath, `{"timeZone":"Pacific/Kiritimati","daily":"18:00"}`)
	q.sends("2049-01-05T04:00", 0)
	q.sends("2049-01-06T04:00", 1)
	equal(t, "nothing waits", q.waiting(), 0)
}

func TestSummaryRetries(t *testing.T) {
	t.Parallel()
	q := newQuietSite(t, atEight)
	q.at("2049-01-04T10:00")
	q.assign("DEMO-1")
	q.assign("DEMO-2")
	q.sends("2049-01-04T10:01", 0)

	q.smtp.Answer("MAIL", "451 later")
	q.at("2049-01-05T08:00")
	if err := q.emails.SendDue(t.Context()); err == nil {
		t.Error("a busy server gave no error")
	}
	equal(t, "both wait", q.waiting(), 2)
	q.sends("2049-01-05T08:00", 0) // a pause
	q.smtp.Answer("MAIL", "ok")
	q.sends("2049-01-05T08:01", 1)
	q.sends("2049-01-05T09:00", 0)

	// Nobody knows whether this one arrived, so it isn't sent again.
	q.at("2049-01-05T10:00")
	q.assign("DEMO-1")
	q.assign("DEMO-2")
	q.sends("2049-01-05T10:01", 0)
	q.smtp.Answer(".", "")
	q.sends("2049-01-06T08:00", 0)
	q.smtp.Answer(".", "ok")
	equal(t, "nothing waits", q.waiting(), 0)

	// After a day of failures it gives up, also if quiet hours came between.
	q.mei.want(204, "PUT", schedulePath, `{"timeZone":"UTC","daily":"08:00",`+everyNight+`}`)
	q.at("2049-01-06T10:00")
	q.assign("DEMO-1")
	q.sends("2049-01-06T10:01", 0)
	q.smtp.Answer("RCPT", "450 mailbox busy")
	q.sends("2049-01-07T08:00", 0)
	q.sends("2049-01-07T23:00", 0)
	equal(t, "still tried", q.waiting(), 1)
	q.smtp.Answer("RCPT", "ok")
	q.sends("2049-01-08T08:00", 0)
	equal(t, "given up", q.waiting(), 0)
}

func TestTwoSendersOneSummary(t *testing.T) {
	t.Parallel()
	q := newQuietSite(t, atEight)
	q.at("2049-01-04T10:00")
	for _, key := range []string{"DEMO-1", "DEMO-2", "DEMO-3"} {
		q.assign(key)
	}
	q.sends("2049-01-04T10:01", 0)
	q.at("2049-01-05T08:00")
	before := len(q.smtp.Messages())
	var senders sync.WaitGroup
	for range 4 {
		senders.Go(func() {
			if err := q.emails.SendDue(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	senders.Wait()
	equal(t, "emails", len(q.smtp.Messages())-before, 1)
	if got := q.last(); !strings.Contains(got, "Subject: Unread notifications: 3\r\n") {
		t.Errorf("the email is %s", got)
	}
}

func TestStopSummary(t *testing.T) {
	t.Parallel()
	q := newQuietSite(t, atEight)
	q.at("2049-01-04T10:00")
	q.assign("DEMO-1")
	q.assign("DEMO-2")
	q.sends("2049-01-04T10:01", 0)
	q.sends("2049-01-05T08:00", 1)
	_, rest, _ := strings.Cut(q.last(), "List-Unsubscribe: <"+mailSite)
	stop, _, _ := strings.Cut(rest, ">")
	q.at("2049-01-05T10:00")
	q.assign("DEMO-1")
	q.assign("DEMO-2")
	q.sends("2049-01-05T10:01", 0)
	q.anonymous().want(204, "POST", stop, "List-Unsubscribe=One-Click")
	q.sends("2049-01-06T08:00", 0)
	equal(t, "the choice stays", q.mei.want(200, "GET", schedulePath, "").at("daily"), "08:00")
}

func TestProjectNotificationSettings(t *testing.T) {
	t.Parallel()
	const general = "/rest/gidora/1/notification-settings"
	s, ada, mei, noam, _ := newIssueSite(t)
	smtp, emails := withMail(s)
	demo := projectSettingsPath + "/DEMO"
	s.anonymous().want(401, "GET", projectSettingsPath, "")
	s.anonymous().want(401, "PUT", demo, `{}`)
	hidden := noam.want(404, "PUT", demo, `{"status":"none"}`)
	missing := noam.want(404, "PUT", projectSettingsPath+"/NOPE", `{"status":"none"}`)
	equal(t, "hidden is like missing", fmt.Sprint(hidden.body), fmt.Sprint(missing.body))
	for _, body := range []string{"null", `[]`, `{"status":"sometimes"}`, `{"status":null}`, `{"other":"all"}`, `{"status":"none","other":"all"}`} {
		mei.want(400, "PUT", demo, body)
	}
	mei.want(400, "PUT", general, `{"status":"general"}`)
	equal(t, "nothing yet", len(mei.want(200, "GET", projectSettingsPath, "").body.([]any)), 0)

	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	ada.want(204, "PUT", "/rest/gidora/1/project/SHOP/member/"+s.mei, "")
	for _, key := range []string{"DEMO", "SHOP"} {
		ada.want(201, "POST", issuePath, strings.Replace(newIssueBody("Broken"), "DEMO", key, 1))
		mei.want(204, "POST", issuePath+"/"+key+"-1/watchers", `"`+s.mei+`"`)
	}
	count := func() int { return int(mei.want(200, "GET", inbox+"/count", "").at("count").(float64)) }
	// Nothing in DEMO, by email only from SHOP.
	mei.want(204, "PUT", general, `{"assignment":"app","mention":"app","status":"app","comment":"app"}`)
	mei.want(204, "PUT", projectSettingsPath+"/SHOP", `{"assignment":"all","mention":"all","status":"all","comment":"all"}`)
	events := map[string]func(issue string){
		"assignment": func(issue string) {
			ada.want(204, "PUT", issue+"/assignee", `{"accountId":null}`)
			ada.want(204, "PUT", issue+"/assignee", `{"accountId":"`+s.mei+`"}`)
		},
		"mention": func(issue string) { ada.want(201, "POST", issue+"/comment", `{"body":`+mentioning(s.mei)+`}`) },
		"status": func(issue string) {
			id := ada.want(200, "GET", issue+"/transitions", "").at("transitions", 0, "id").(string)
			ada.want(204, "POST", issue+"/transitions", `{"transition":{"id":"`+id+`"}}`)
		},
		"comment": func(issue string) { ada.want(201, "POST", issue+"/comment", commentBody("Hello")) },
	}
	for _, kind := range []string{"assignment", "mention", "status", "comment"} {
		before := count()
		events[kind](issuePath + "/DEMO-1")
		equal(t, kind+" as in general", count(), before+1)
		equal(t, kind+" by email", deliver(s, emails, smtp), 0)
		events[kind](issuePath + "/SHOP-1")
		equal(t, kind+" in Shop", count(), before+2)
		equal(t, kind+" by email from Shop", deliver(s, emails, smtp), 1)
		// A mention that isn't wanted is still a comment.
		mei.want(204, "PUT", demo, `{"comment":"none"}`)
		mei.want(204, "PUT", demo, `{"`+kind+`":"none"}`)
		before = count()
		events[kind](issuePath + "/DEMO-1")
		equal(t, kind+" turned off", count(), before)
		mei.want(204, "PUT", demo, `{"assignment":"general","mention":"general","status":"general","comment":"general"}`)
	}

	// Also for an email that waits.
	ada.want(204, "PUT", issuePath+"/SHOP-1/assignee", `{"accountId":null}`)
	ada.want(204, "PUT", issuePath+"/SHOP-1/assignee", `{"accountId":"`+s.mei+`"}`)
	mei.want(204, "PUT", projectSettingsPath+"/SHOP", `{"assignment":"app"}`)
	equal(t, "held back", deliver(s, emails, smtp), 0)

	list := mei.want(200, "GET", projectSettingsPath, "")
	equal(t, "projects", len(list.body.([]any)), 1)
	equal(t, "key", list.at(0, "key"), "SHOP")
	equal(t, "assignment", list.at(0, "choices", "assignment"), "app")
	mei.want(204, "PUT", projectSettingsPath+"/SHOP", `{"status":"general"}`)
	equal(t, "general", mei.want(200, "GET", projectSettingsPath, "").at(0, "choices", "status"), "general")
	equal(t, "only mine", len(ada.want(200, "GET", projectSettingsPath, "").body.([]any)), 0)

	// Without access they aren't mentioned, but they are there again later.
	member := "/rest/gidora/1/project/SHOP/member/" + s.mei
	ada.want(204, "DELETE", member, "")
	equal(t, "without access", len(mei.want(200, "GET", projectSettingsPath, "").body.([]any)), 0)
	mei.want(404, "PUT", projectSettingsPath+"/SHOP", `{"status":"none"}`)
	ada.want(204, "PUT", member+"?role=Member", "")
	equal(t, "back again", mei.want(200, "GET", projectSettingsPath, "").at(0, "choices", "assignment"), "app")
}
