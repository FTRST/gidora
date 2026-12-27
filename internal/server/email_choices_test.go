package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/mail"
	"github.com/occupysaas/gidora/internal/mail/mailtest"
	"github.com/occupysaas/gidora/internal/notifications"
)

const emailPath = "/rest/gidora/1/email"

func TestCommentTextSetting(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	const on = `{"commentText":true}`
	// Off at first, and there without a mail server.
	usual := ada.want(200, "GET", emailPath, "")
	equal(t, "server", usual.at("server"), "")
	equal(t, "at first", usual.at("commentText"), false)

	s.anonymous().want(401, "PUT", emailPath, on)
	mei.want(403, "GET", emailPath, "")
	mei.want(403, "PUT", emailPath, on)
	token := ada.want(201, "POST", "/rest/gidora/1/tokens", `{"name":"Script"}`).at("token").(string)
	s.withToken("ada@example.com", token).want(403, "PUT", emailPath, on)
	for _, body := range []string{``, `null`, `{}`, `[]`, `true`, `{"commentText":null}`, `{"commentText":"yes"}`, `{"commentText":1}`, on + `{}`, `{"commentText":`} {
		ada.want(400, "PUT", emailPath, body)
	}
	equal(t, "still off", ada.want(200, "GET", emailPath, "").at("commentText"), false)

	ada.want(204, "PUT", emailPath, on)
	equal(t, "on", ada.want(200, "GET", emailPath, "").at("commentText"), true)
	smtp, _ := withMail(s)
	shown := ada.want(200, "GET", emailPath, "")
	equal(t, "server", shown.at("server"), smtp.Addr)
	equal(t, "with a mail server", shown.at("commentText"), true)
	ada.want(204, "PUT", emailPath, `{"commentText":false}`)
	equal(t, "off again", ada.want(200, "GET", emailPath, "").at("commentText"), false)
}

// commentSite is a site that sends email, where Mei watches DEMO-1 and so
// hears of what Ada says there.
type commentSite struct {
	*site
	ada, mei *client
	smtp     *mailtest.Server
	emails   notifications.Emails
}

func newCommentSite(t *testing.T) *commentSite {
	t.Helper()
	s, ada, mei, _, _ := newIssueSite(t)
	c := &commentSite{site: s, ada: ada, mei: mei}
	c.smtp, c.emails = withMail(s)
	ada.want(201, "POST", issuePath, newIssueBody("Broken"))
	mei.want(204, "POST", watchersPath, `"`+s.mei+`"`)
	return c
}

// document is a rich text document with these blocks.
func document(blocks ...string) string {
	return `{"type":"doc","version":1,"content":[` + strings.Join(blocks, ",") + `]}`
}

// paragraph is a block with one line of text.
func paragraph(text string) string {
	return fmt.Sprintf(`{"type":"paragraph","content":[{"type":"text","text":%q}]}`, text)
}

// mentionOf is a block with some words and then a mention of an account, with
// the name that the editor saved.
func mentionOf(words, account, name string) string {
	return fmt.Sprintf(`{"type":"paragraph","content":[{"type":"text","text":%q},{"type":"mention","attrs":{"id":%q,"text":%q}}]}`, words, account, name)
}

// commentText lets emails have the text of comments, or not.
func commentText(ada *client, on bool) {
	ada.site.t.Helper()
	ada.want(204, "PUT", emailPath, fmt.Sprintf(`{"commentText":%t}`, on))
}

// say adds a comment by Ada and returns its ID.
func (c *commentSite) say(body string) string {
	c.t.Helper()
	return c.ada.want(201, "POST", itsComments, `{"body":`+body+`}`).at("id").(string)
}

// email sends what waits, which must be one email, and returns its text and
// its HTML.
func (c *commentSite) email() (text, page string) {
	c.t.Helper()
	if sent := deliver(c.site, c.emails, c.smtp); sent != 1 {
		c.t.Fatalf("%d emails, want 1", sent)
	}
	all := c.smtp.Messages()
	_, text, page = mailtest.Read(c.t, all[len(all)-1].Data)
	return text, page
}

// nowhere fails if any email has one of these words.
func nowhere(t *testing.T, smtp *mailtest.Server, words ...string) {
	t.Helper()
	for _, m := range smtp.Messages() {
		_, text, page := mailtest.Read(t, m.Data)
		for _, word := range words {
			if strings.Contains(text+page, word) {
				t.Errorf("%q is in an email to %s", word, m.To)
			}
		}
	}
}

func TestCommentTextInEmails(t *testing.T) {
	t.Parallel()
	c := newCommentSite(t)
	c.mei.want(204, "PUT", "/rest/gidora/1/language", `"de"`)
	file := c.ada.addFile("DEMO-1", "chart.png", pngFile(t, 30, 30))
	said := document(
		`{"type":"paragraph","content":[{"type":"text","text":"It <b>fails</b> & stops."},{"type":"hardBreak"},{"type":"text","text":"Every time."}]}`,
		`{"type":"mediaSingle","attrs":{"layout":"center"},"content":[{"type":"media","attrs":{"type":"file","id":"`+file+`","collection":""}}]}`,
		paragraph("Thanks"))

	// Off at first: who did what, and nothing of what was said.
	c.say(said)
	text, page := c.email()
	nowhere(t, c.smtp, "fails", "Thanks", "<blockquote")
	if !strings.Contains(text, "hinzugefügt\n\nDEMO-1 Broken\n\n") {
		t.Errorf("the email is %q", text)
	}

	// On: under that line, in both parts. A picture is a note in the reader's language.
	commentText(c.ada, true)
	c.say(said)
	withText, withPage := c.email()
	note := mail.Translate("de", "email.notText")
	if want := "hinzugefügt\n\n> It <b>fails</b> & stops.\n> Every time.\n>\n> " + note + "\n>\n> Thanks\n\nDEMO-1 Broken\n\n"; !strings.Contains(withText, want) {
		t.Errorf("no %q in %q", want, withText)
	}
	for _, want := range []string{
		"hinzugefügt</p>\n<blockquote dir=\"auto\" style=\"",
		"\">It &lt;b&gt;fails&lt;/b&gt; &amp; stops.<br>Every time.<br><br>" + note + "<br><br>Thanks</blockquote>\n<p ",
	} {
		if !strings.Contains(withPage, want) {
			t.Errorf("no %q in %q", want, withPage)
		}
	}
	if strings.Contains(withPage, "<b>") {
		t.Errorf("markup of a comment works in %q", withPage)
	}

	// A mention in a comment shows the name that was saved with it.
	c.say(document(mentionOf("Please look, ", c.site.mei, "@Mei Tanaka")))
	if text, _ := c.email(); !strings.Contains(text, "erwähnt\n\n> Please look, @Mei Tanaka\n\nDEMO-1 Broken\n\n") {
		t.Errorf("the email is %q", text)
	}

	// Off again, an email is what it was at first.
	commentText(c.ada, false)
	c.say(said)
	again, samePage := c.email()
	equal(t, "text when off again", again, text)
	equal(t, "page when off again", samePage, page)
}

func TestCommentTextWhenSent(t *testing.T) {
	t.Parallel()
	c := newCommentSite(t)
	commentText(c.ada, true)
	waiting := func() int { return c.count("SELECT count(*) FROM notifications WHERE email_at IS NOT NULL") }

	// What the comment says when the email goes out is what the email has.
	id := c.say(document(paragraph("First thoughts")))
	c.ada.want(200, "PUT", itsComments+"/"+id, `{"body":`+document(paragraph("Second thoughts"))+`}`)
	if text, _ := c.email(); !strings.Contains(text, "\n\n> Second thoughts\n\n") {
		t.Errorf("the email is %q", text)
	}

	id = c.say(document(paragraph("Never mind")))
	c.ada.want(204, "DELETE", itsComments+"/"+id, "")
	equal(t, "deleted", deliver(c.site, c.emails, c.smtp), 0)

	// Someone who can't see the issue any more isn't told what was said there.
	member := demoMembers + "/" + c.site.mei
	c.say(document(paragraph("Behind a door")))
	equal(t, "waiting", waiting(), 1)
	c.ada.want(204, "DELETE", member, "")
	equal(t, "hidden issue", deliver(c.site, c.emails, c.smtp), 0)
	c.ada.want(204, "PUT", member+"?role=Member", "")

	// A comment that is limited later. Without the code that deletes the
	// message, so that only the email's own check counts.
	id = c.say(document(paragraph("Only for some")))
	equal(t, "waiting", waiting(), 1)
	c.exec("UPDATE comments SET visibility = 'role' WHERE id = $1::text::bigint", id)
	equal(t, "limited comment", deliver(c.site, c.emails, c.smtp), 0)

	equal(t, "emails", len(c.smtp.Messages()), 1)
	nowhere(t, c.smtp, "First", "Never mind", "Behind a door", "Only for some")
}

func TestLimitedCommentText(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	smtp, emails := withMail(l.site)
	commentText(l.ada, true)

	// Lea has the role, so she reads what Mei wrote. Noam is mentioned too, and
	// hears nothing.
	l.add(l.mei, quiet, l.leaID, l.noamID)
	if sent := deliver(l.site, emails, smtp); sent != 1 {
		t.Fatalf("%d emails, want 1", sent)
	}
	got := smtp.Messages()[0]
	equal(t, "to", got.To, "lea@example.com")
	if _, text, _ := mailtest.Read(t, got.Data); !strings.Contains(text, "\n\n> > See@Someone@Someone\n\nDEMO-1 One\n\n") {
		t.Errorf("the email is %q", text)
	}

	// Leaving the role before the email goes out ends that.
	l.mei.want(201, "POST", itsComments, limitedBody(document(mentionOf("Between us, ", l.leaID, "@Lea Moreau")), quiet))
	l.ada.want(204, "PUT", demoMembers+"/"+l.leaID+"?role=Member", "")
	equal(t, "after leaving", deliver(l.site, emails, smtp), 0)
	equal(t, "emails", len(smtp.Messages()), 1)
	nowhere(t, smtp, "Between us")
}

func TestLongCommentText(t *testing.T) {
	t.Parallel()
	c := newCommentSite(t)
	commentText(c.ada, true)
	// Hebrew, then 2,500 letters of two bytes each: 2,511 characters with the
	// empty line between them.
	const hebrew = "\u05e9\u05dc\u05d5\u05dd \u05e2\u05d5\u05dc\u05dd"
	c.say(document(paragraph(hebrew), paragraph(strings.Repeat("\u00e4", 2500))))
	text, page := c.email()
	kept := strings.Repeat("\u00e4", 2000-len([]rune(hebrew))-2-1) + "…"
	if want := "\n\n> " + hebrew + "\n>\n> " + kept + "\n\nDEMO-1 Broken\n\n"; !strings.Contains(text, want) || strings.Count(text, "\u00e4") != 1988 {
		t.Errorf("the email is %q", text)
	}
	// The page is in the reader's direction, and the text finds its own.
	for _, want := range []string{`lang="en" dir="ltr"`, `<blockquote dir="auto" `, ">" + hebrew + "<br><br>" + kept + "</blockquote>"} {
		if !strings.Contains(page, want) {
			t.Errorf("no %q in %q", want, page)
		}
	}
	equal(t, "letters in the page", strings.Count(page, "\u00e4"), 1988)

	c.mei.want(204, "PUT", "/rest/gidora/1/language", `"he"`)
	c.say(document(paragraph("Left to right")))
	text, page = c.email()
	if !strings.Contains(text, "\n\n> Left to right\n\n") || !strings.Contains(page, `lang="he" dir="rtl"`) || !strings.Contains(page, `<blockquote dir="auto" `) {
		t.Errorf("the email is %q and %q", text, page)
	}
}

func TestCommentTextInSummary(t *testing.T) {
	t.Parallel()
	q := newQuietSite(t, atEight)
	commentText(q.ada, true)
	for _, key := range []string{"DEMO-1", "DEMO-2"} {
		q.mei.want(204, "POST", issuePath+"/"+key+"/watchers", `"`+q.site.mei+`"`)
	}
	// say adds a comment by Ada, as if it were now on the test's clock.
	say := func(key, body string) string {
		t.Helper()
		var last int64
		if err := q.db.QueryRow(t.Context(), "SELECT coalesce(max(id), 0) FROM notifications").Scan(&last); err != nil {
			t.Fatal(err)
		}
		id := q.ada.want(201, "POST", issuePath+"/"+key+"/comment", `{"body":`+body+`}`).at("id").(string)
		q.stamp(last)
		return id
	}
	q.at("2049-01-04T10:00")
	say("DEMO-1", document(paragraph("First"), paragraph("Second")))
	q.at("2049-01-04T10:01")
	q.assign("DEMO-1")
	q.at("2049-01-04T10:02")
	say("DEMO-2", document(paragraph(strings.Repeat("\u00e4", 300))))
	q.at("2049-01-04T10:03")
	say("DEMO-1", document(paragraph("Third")))
	q.at("2049-01-04T10:04")
	hidden := say("DEMO-1", document(paragraph("Only for some")))
	q.exec("UPDATE comments SET visibility = 'role' WHERE id = $1::text::bigint", hidden)
	q.sends("2049-01-04T10:05", 0)
	q.sends("2049-01-05T08:00", 1)

	all := q.smtp.Messages()
	if len(all) != 1 {
		t.Fatalf("%d emails, want 1", len(all))
	}
	got := all[0]
	_, text, page := mailtest.Read(t, got.Data)
	if !strings.Contains(got.Data, "Subject: Unread notifications: 4\r\n") {
		t.Errorf("the email is %s", got.Data)
	}
	// Each comment has its text under its line, and at most 200 characters of it.
	const comment, link = "- Ada Bello added a comment\n", mailSite + "/browse/"
	for _, want := range []string{
		"DEMO-2 Two\n" + comment + "  > " + strings.Repeat("\u00e4", 199) + "…\n" + link + "DEMO-2\n",
		"DEMO-1 One\n" + comment + "  > First\n  >\n  > Second\n- Ada Bello assigned this issue to you\n" + comment + "  > Third\n" + link + "DEMO-1\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %q", want, text)
		}
	}
	for _, want := range []string{">First<br><br>Second</blockquote></li>", "assigned this issue to you</li>", ">Third</blockquote></li>"} {
		if !strings.Contains(page, want) {
			t.Errorf("no %q in %q", want, page)
		}
	}
	equal(t, "letters", strings.Count(text, "\u00e4"), 199)
	equal(t, "letters in the page", strings.Count(page, "\u00e4"), 199)
	equal(t, "texts in the page", strings.Count(page, "<blockquote"), 3)
	nowhere(t, q.smtp, "Only for some")
}

func TestInvitationEmail(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	noamID := s.addUser("noam@example.com", "Noam Levy", false)
	former := s.addUser("kim@example.com", "Kim Former", false)
	s.deactivate(former)
	invitation := func(id string) string { return peoplePath + "/" + id + "/invitation" }
	passwords := func(on bool) { s.exec("UPDATE sign_in_settings SET passwords = $1", on) }
	ada, mei, noam := s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.signIn("noam@example.com")
	token := ada.want(201, "POST", "/rest/gidora/1/tokens", `{"name":"Script"}`).at("token").(string)

	// Without a mail server there is nothing to send, with passwords or without.
	for _, on := range []bool{false, true} {
		passwords(on)
		equal(t, "without a mail server", ada.want(409, "POST", invitation(noamID), "").at("errorMessages", 0), "Email isn't set up.")
	}

	// While passwords are on, the password link is the invitation.
	smtp, _ := withMail(s)
	refused := ada.want(409, "POST", invitation(noamID), "").at("errorMessages", 0).(string)
	if !strings.Contains(refused, "password link") {
		t.Errorf("the answer is %q", refused)
	}

	passwords(false)
	mei.want(403, "POST", invitation(noamID), "")
	s.withToken("ada@example.com", token).want(403, "POST", invitation(noamID), "")
	s.anonymous().want(401, "POST", invitation(noamID), "")
	missing := ada.want(404, "POST", invitation("nobody"), "")
	equal(t, "inactive is like missing", fmt.Sprint(ada.want(404, "POST", invitation(former), "").body), fmt.Sprint(missing.body))
	equal(t, "nothing sent yet", len(smtp.Messages()), 0)

	// Noam has chosen no language yet, so the email is in Ada's.
	ada.want(204, "PUT", "/rest/gidora/1/language", `"fr"`)
	ada.want(204, "POST", invitation(noamID), "")
	noam.want(204, "PUT", "/rest/gidora/1/language", `"de"`)
	ada.want(204, "POST", invitation(noamID), "") // again, as often as needed
	got := smtp.Messages()
	if len(got) != 2 {
		t.Fatalf("%d emails, want 2", len(got))
	}
	for i, language := range []string{"fr", "de"} {
		equal(t, "to", got[i].To, "noam@example.com")
		_, text, page := mailtest.Read(t, got[i].Data)
		// Who added them, and a button to the page where they sign in.
		button := "\n\n" + mail.Translate(language, "signIn.submit") + "\n" + s.url + "/sign-in\n\n"
		if !strings.HasPrefix(text, "Ada Bello ") || !strings.Contains(text, button) || !strings.Contains(text, "Gidora") {
			t.Errorf("the text in %s is %q", language, text)
		}
		for _, want := range []string{`lang="` + language + `"`, "<bdi>Ada Bello</bdi>", `<a href="` + s.url + `/sign-in"`} {
			if !strings.Contains(page, want) {
				t.Errorf("no %q in %q", want, page)
			}
		}
	}
	// No secret is in it, and nothing was stored for it.
	nowhere(t, smtp, "/password")
	equal(t, "password links", s.count("SELECT count(*) FROM users WHERE reset_hash IS NOT NULL"), 0)

	smtp.Answer("RCPT", "550 no such person")
	answer := ada.want(http.StatusBadGateway, "POST", invitation(noamID), "")
	if text := answer.at("errorMessages", 0).(string); !strings.Contains(text, "no such person") {
		t.Errorf("the answer is %q", text)
	}
}
