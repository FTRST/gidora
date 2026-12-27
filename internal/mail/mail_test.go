package mail

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/mail/mailtest"
)

func sender(t *testing.T, addr string) *Sender {
	t.Helper()
	s, err := New(Config{Addr: addr, From: "Gidora <gidora@example.com>", TLS: "off"}, "https://gidora.example.com")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// read returns a message's header and its text and HTML.
func read(t *testing.T, raw string) (header mail.Header, text, page string) {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	_, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	parts, bodies := multipart.NewReader(m.Body, params["boundary"]), []string{}
	for {
		p, err := parts.NextRawPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(quotedprintable.NewReader(p))
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, strings.ReplaceAll(string(body), "\r\n", "\n"))
	}
	if len(bodies) != 2 {
		t.Fatalf("%d parts, want text and HTML", len(bodies))
	}
	return m.Header, bodies[0], bodies[1]
}

func TestSend(t *testing.T) {
	t.Parallel()
	server := mailtest.New(t)
	summary := strings.Repeat("Größe ", 40) + "<b>\r\nBcc: eve@example.com"
	err := sender(t, server.Addr).Send(t.Context(), Message{
		To: "mei@example.com", Language: "fr", Subject: "[DEMO-1] " + summary, Title: "DEMO-1 " + summary,
		Text: Phrase{Key: "notification.assignment", Values: map[string]string{"actor": "Ada <i>\nBello"}},
		Link: "https://gidora.example.com/browse/DEMO-1", Button: Phrase{Key: "email.open"},
		Stop: "https://gidora.example.com/email/stop/abc", ID: "one", Thread: "issue-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	got := server.Messages()
	if len(got) != 1 || got[0].From != "gidora@example.com" || got[0].To != "mei@example.com" {
		t.Fatalf("the server got %+v", got)
	}
	for line := range strings.SplitSeq(got[0].Data, "\r\n") {
		if len(line) > 100 && !strings.HasPrefix(line, "List-Unsubscribe") && !strings.HasPrefix(line, "Content-Type") {
			t.Errorf("a line has %d characters", len(line))
		}
	}
	header, text, page := read(t, got[0].Data)
	subject, err := new(mime.WordDecoder).DecodeHeader(header.Get("Subject"))
	if err != nil || !strings.HasPrefix(subject, "[DEMO-1] Größe") || !strings.HasSuffix(subject, "<b>  Bcc: eve@example.com") {
		t.Errorf("subject = %q, %v", subject, err)
	}
	for name, want := range map[string]string{
		"Bcc": "", "Message-Id": "<one@gidora.example.com>", "References": "<issue-1@gidora.example.com>",
		"List-Unsubscribe": "<https://gidora.example.com/email/stop/abc>", "List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
	} {
		if header.Get(name) != want {
			t.Errorf("%s = %q, want %q", name, header.Get(name), want)
		}
	}
	if !strings.Contains(text, "Ada <i> Bello") || !strings.Contains(text, "/browse/DEMO-1") || !strings.Contains(text, "/email/stop/abc") {
		t.Errorf("text = %q", text)
	}
	if !strings.Contains(page, `lang="fr" dir="ltr"`) || !strings.Contains(page, "<bdi>Ada &lt;i&gt; Bello</bdi>") || strings.Contains(page, "<b>") {
		t.Errorf("page = %q", page)
	}
}

func TestHebrewAndUnknownLanguages(t *testing.T) {
	t.Parallel()
	server := mailtest.New(t)
	s := sender(t, server.Addr)
	for _, language := range []string{"he", "xx"} {
		if err := s.Send(t.Context(), Message{To: "a@example.com", Language: language,
			Text: Phrase{Key: "email.link", Values: map[string]string{"actor": "Ada"}}}); err != nil {
			t.Fatal(err)
		}
	}
	_, text, page := read(t, server.Messages()[0].Data)
	if !strings.Contains(text, "\u2068Ada\u2069") || !strings.Contains(page, `lang="he" dir="rtl"`) {
		t.Errorf("Hebrew gave %q and %q", text, page)
	}
	_, text, page = read(t, server.Messages()[1].Data)
	if !strings.HasPrefix(text, "Ada sent you a link") || !strings.Contains(page, `lang="en" dir="ltr"`) {
		t.Errorf("an unknown language gave %q and %q", text, page)
	}
}

func TestFailures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(*mailtest.Server)
		want  error // nil for one that may be tried again
	}{
		{"unknown address", func(s *mailtest.Server) { s.Answer("RCPT", "550 no such person") }, ErrRefused},
		{"busy", func(s *mailtest.Server) { s.Answer("RCPT", "451 later") }, nil},
		{"message refused", func(s *mailtest.Server) { s.Answer(".", "554 spam") }, ErrRefused},
		{"message later", func(s *mailtest.Server) { s.Answer(".", "452 full") }, nil},
		{"hangs up after the message", func(s *mailtest.Server) { s.Answer(".", "") }, ErrUnsure},
		{"hangs up before the message", func(s *mailtest.Server) { s.Answer("DATA", "") }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := mailtest.New(t)
			tt.setup(server)
			err := sender(t, server.Addr).Send(t.Context(), Message{To: "a@example.com", Text: Phrase{Key: "email.testText"}})
			if err == nil || errors.Is(err, ErrRefused) != (tt.want == ErrRefused) || errors.Is(err, ErrUnsure) != (tt.want == ErrUnsure) {
				t.Errorf("Send = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestNeedsTLS(t *testing.T) {
	t.Parallel()
	server := mailtest.New(t)
	s, err := New(Config{Addr: server.Addr, From: "a@example.com", Username: "a", Password: "secret"}, "https://gidora.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(t.Context(), Message{To: "a@example.com", Text: Phrase{Key: "email.testText"}}); err == nil || !strings.Contains(err.Error(), "TLS") {
		t.Errorf("Send = %v, want an error about TLS", err)
	}
	if len(server.Messages()) != 0 {
		t.Error("it was sent without TLS")
	}
}

func TestSettings(t *testing.T) {
	t.Parallel()
	const site = "https://gidora.example.com"
	good := Config{Addr: "smtp.example.com:587", From: "a@example.com"}
	if s, err := New(Config{}, ""); s != nil || err != nil {
		t.Errorf("no settings gave %v, %v", s, err)
	}
	if _, err := New(good, site); err != nil {
		t.Error(err)
	}
	tests := []struct {
		name, site, want string
		change           func(*Config)
	}{
		{"no address", site, "GIDORA_SMTP_ADDR", func(c *Config) { c.Addr = "" }},
		{"no port", site, "GIDORA_SMTP_ADDR", func(c *Config) { c.Addr = "smtp.example.com" }},
		{"no sender", site, "GIDORA_SMTP_FROM", func(c *Config) { c.From = "" }},
		{"no password", site, "GIDORA_SMTP_PASSWORD", func(c *Config) { c.Username = "a" }},
		{"other TLS", site, "GIDORA_SMTP_TLS", func(c *Config) { c.TLS = "no" }},
		{"no site", "", "GIDORA_URL", func(*Config) {}},
	}
	for _, tt := range tests {
		c := good
		tt.change(&c)
		if _, err := New(c, tt.site); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: New = %v, want an error about %s", tt.name, err, tt.want)
		}
	}
}

// The web app doesn't use all of these, so nothing else would miss them.
func TestTexts(t *testing.T) {
	t.Parallel()
	for language := range catalogs() {
		for _, key := range []string{"email.stop", "email.open", "email.why", "email.link", "email.linkNote", "email.testText", "email.notText", "password.set",
			"notification.assignment", "notification.comment", "notification.mention", "notification.status", "name.toDo", "name.inProgress", "name.done"} {
			if Translate(language, key) == "" {
				t.Errorf("%s has no %s", language, key)
			}
		}
	}
}

func TestSummary(t *testing.T) {
	t.Parallel()
	server := mailtest.New(t)
	line := Phrase{Key: "notification.comment", Values: map[string]string{"actor": "<i>Ada</i>"}}
	if err := sender(t, server.Addr).Send(t.Context(), Message{
		To: "mei@example.com", Language: "he", Text: Phrase{Key: "email.summary", Values: map[string]string{"count": "9"}},
		Groups: []Group{
			{Title: "Shop <b>\r\nBcc: x", Issues: []Issue{{Title: "SHOP-1 <script>", Link: "https://gidora.example.com/browse/SHOP-1", Lines: []Phrase{line, line}}}},
			{Title: "Demo", Issues: []Issue{{Title: "DEMO-1", Link: "https://gidora.example.com/browse/DEMO-1", Lines: []Phrase{line}}}},
		},
		More: Phrase{Key: "email.older", Values: map[string]string{"count": "6"}},
	}); err != nil {
		t.Fatal(err)
	}
	header, text, page := read(t, server.Messages()[0].Data)
	if header.Get("Bcc") != "" || strings.Count(text, "\n- ") != 3 || strings.Count(page, "<li>") != 3 || !strings.Contains(text, "\u20686\u2069") {
		t.Errorf("text = %q, page = %q", text, page)
	}
	for _, want := range []string{"Shop &lt;b&gt;", "SHOP-1 &lt;script&gt;", `href="https://gidora.example.com/browse/SHOP-1"`, "<bdi>&lt;i&gt;Ada&lt;/i&gt;</bdi>", `dir="rtl"`} {
		if !strings.Contains(page, want) {
			t.Errorf("no %q in %q", want, page)
		}
	}
	if strings.Index(text, "SHOP-1") > strings.Index(text, "DEMO-1") {
		t.Error("the order changed")
	}
}
