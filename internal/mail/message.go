package mail

import (
	"bytes"
	"crypto/rand"
	"html/template"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"time"
)

// Message is one email to one person.
type Message struct {
	To string
	// Language is what the reader chose, such as fr. English if it's unknown.
	Language string
	// Subject is shown as it is. Without one the subject is Text.
	Subject string
	Text    Phrase
	// Quote is what someone wrote, such as a comment, with its line breaks. It
	// comes under Text.
	Quote string
	// Title is a line that people wrote, such as an issue's summary.
	Title string
	// Groups are what a summary is about. More says what it leaves out.
	Groups []Group
	More   Phrase
	// Link is where the button leads.
	Link   string
	Button Phrase
	Note   Phrase
	// Stop is a page that turns these emails off. It also accepts a POST.
	Stop string
	// ID is the same if this message is sent again. Messages with the same
	// Thread are shown together.
	ID, Thread string
}

// Group is a project in a summary.
type Group struct {
	Title  string
	Issues []Issue
}

// Issue is an issue in a summary, with what happened to it.
type Issue struct {
	Title, Link string
	Lines       []Line
}

// Line is something that happened, with what someone wrote then, if anything.
type Line struct {
	Text  Phrase
	Quote string
}

var page = template.Must(template.New("").Parse(`<!DOCTYPE html>
<html lang="{{.Language}}" dir="{{.Direction}}">
<head><meta charset="utf-8"><meta name="color-scheme" content="light dark"><title>{{.Subject}}</title></head>
<body style="margin:24px;max-width:560px;font-family:sans-serif;font-size:16px;line-height:1.5">
<p>{{.Text}}</p>
{{- with .Quote}}
{{.}}
{{- end}}
{{- with .Title}}
<p style="font-size:18px;font-weight:bold"><bdi>{{.}}</bdi></p>
{{- end}}
{{- range .Groups}}
<h2 style="margin:32px 0 0;font-size:18px"><bdi>{{.Title}}</bdi></h2>
{{- range .Issues}}
<p style="margin:16px 0 0;font-weight:bold"><a href="{{.Link}}"><bdi>{{.Title}}</bdi></a></p>
<ul style="margin:4px 0 0">
{{- range .Lines}}
<li>{{.Text}}{{.Quote}}</li>
{{- end}}
</ul>
{{- end}}
{{- end}}
{{- with .More}}
<p>{{.}}</p>
{{- end}}
{{- with .Link}}
<p><a href="{{.}}" style="display:inline-block;padding:12px 20px;background:#a50e13;color:#ffffff;font-weight:bold;text-decoration:none">{{$.Button}}</a></p>
{{- end}}
{{- with .Note}}
<p style="font-size:14px">{{.}}</p>
{{- end}}
{{- with .Stop}}
<p style="font-size:14px"><a href="{{.}}">{{$.StopLabel}}</a></p>
{{- end}}
</body>
</html>
`))

// build returns the message as it is sent, except for the dots that SMTP adds.
func (s *Sender) build(m Message, now time.Time) ([]byte, error) {
	if !Known(m.Language) {
		m.Language = fallback
	}
	subject := clean(m.Subject)
	if subject == "" {
		subject = clean(m.Text.text(m.Language))
	}
	id := m.ID
	if id == "" {
		id = rand.Text()
	}
	stop := Phrase{Key: "email.stop"}

	var body bytes.Buffer
	parts := multipart.NewWriter(&body)
	part := func(kind string, write func(*quotedprintable.Writer) error) error {
		w, err := parts.CreatePart(textproto.MIMEHeader{
			"Content-Type": {kind + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
		if err != nil {
			return err
		}
		q := quotedprintable.NewWriter(w)
		if err := write(q); err != nil {
			return err
		}
		return q.Close()
	}
	err := part("text/plain", func(w *quotedprintable.Writer) error {
		blocks := []string{m.Text.text(m.Language)}
		if m.Quote != "" {
			blocks = append(blocks, quote(m.Quote, "> "))
		}
		if m.Title != "" {
			blocks = append(blocks, clean(m.Title))
		}
		for _, g := range m.Groups {
			blocks = append(blocks, clean(g.Title))
			for _, i := range g.Issues {
				lines := []string{clean(i.Title)}
				for _, line := range i.Lines {
					lines = append(lines, "- "+line.Text.text(m.Language))
					if line.Quote != "" {
						lines = append(lines, quote(line.Quote, "  > "))
					}
				}
				blocks = append(blocks, strings.Join(append(lines, i.Link), "\n"))
			}
		}
		if m.More.Key != "" {
			blocks = append(blocks, m.More.text(m.Language))
		}
		if m.Link != "" {
			blocks = append(blocks, m.Button.text(m.Language)+"\n"+m.Link)
		}
		if m.Note.Key != "" {
			blocks = append(blocks, m.Note.text(m.Language))
		}
		if m.Stop != "" {
			blocks = append(blocks, stop.text(m.Language)+"\n"+m.Stop)
		}
		_, err := w.Write([]byte(strings.Join(blocks, "\n\n") + "\n"))
		return err
	})
	if err == nil {
		err = part("text/html", func(w *quotedprintable.Writer) error {
			view := map[string]any{
				"Language": m.Language, "Direction": direction(m.Language), "Subject": subject,
				"Text": template.HTML(m.Text.html(m.Language)), "Quote": quoteHTML(m.Quote), "Title": clean(m.Title),
				"Link": m.Link, "Button": m.Button.text(m.Language), "Stop": m.Stop, "StopLabel": stop.text(m.Language),
			}
			var groups []map[string]any
			for _, g := range m.Groups {
				var issues []map[string]any
				for _, i := range g.Issues {
					var lines []map[string]template.HTML
					for _, line := range i.Lines {
						lines = append(lines, map[string]template.HTML{"Text": template.HTML(line.Text.html(m.Language)), "Quote": quoteHTML(line.Quote)})
					}
					issues = append(issues, map[string]any{"Title": clean(i.Title), "Link": i.Link, "Lines": lines})
				}
				groups = append(groups, map[string]any{"Title": clean(g.Title), "Issues": issues})
			}
			view["Groups"] = groups
			if m.More.Key != "" {
				view["More"] = template.HTML(m.More.html(m.Language))
			}
			if m.Note.Key != "" {
				view["Note"] = template.HTML(m.Note.html(m.Language))
			}
			return page.Execute(w, view)
		})
	}
	if err == nil {
		err = parts.Close()
	}
	if err != nil {
		return nil, err
	}

	var out bytes.Buffer
	header := func(name, value string) { out.WriteString(name + ": " + value + "\r\n") }
	header("From", s.from.String())
	header("To", (&mail.Address{Address: m.To}).String())
	// Go puts a space between the pieces of a long subject. Lines must stay short.
	header("Subject", strings.ReplaceAll(mime.BEncoding.Encode("utf-8", subject), "?= =?", "?=\r\n =?"))
	header("Date", now.Format(time.RFC1123Z))
	header("Message-ID", "<"+id+"@"+s.host+">")
	if m.Thread != "" {
		header("In-Reply-To", "<"+m.Thread+"@"+s.host+">")
		header("References", "<"+m.Thread+"@"+s.host+">")
	}
	if m.Stop != "" {
		header("List-Unsubscribe", "<"+m.Stop+">")
		header("List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
	}
	header("Auto-Submitted", "auto-generated")
	header("MIME-Version", "1.0")
	header("Content-Type", `multipart/alternative; boundary="`+parts.Boundary()+`"`)
	out.WriteString("\r\n")
	out.Write(body.Bytes())
	return out.Bytes(), nil
}
