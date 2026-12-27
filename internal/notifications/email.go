package notifications

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/mail"
)

const (
	emailPause = 15 * time.Second
	// Older notifications are only in the app.
	emailLife = "interval '1 day'"
)

// Emails sends the emails that are due.
type Emails struct {
	DB   *pgxpool.Pool
	Mail *mail.Sender
	// Site is the public address without a final slash.
	Site string
	// Now is the clock, or nil for that of the database.
	Now func() time.Time
}

// Run sends emails until ctx ends. It finishes the one that it is sending.
func (e Emails) Run(ctx context.Context) {
	// When email is turned on, nobody wants a day-old backlog and more.
	if _, err := e.DB.Exec(ctx, "UPDATE notifications SET email_at = NULL WHERE email_at < now() - "+emailLife); err != nil && ctx.Err() == nil {
		slog.Error("old emails were not dropped", "error", err)
	}
	ticker := time.NewTicker(emailPause)
	defer ticker.Stop()
	for {
		if err := e.SendDue(ctx); err != nil && ctx.Err() == nil {
			slog.Error("emails were not sent", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// SendDue sends until nothing is due. It stops early if the server doesn't
// work, so that one failure doesn't become one for each email.
func (e Emails) SendDue(ctx context.Context) error {
	for ctx.Err() == nil {
		b, err := e.claim(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(b.ids) == 0 {
			continue // it isn't time yet
		}
		// From here on stopping would leave it unclear what was sent.
		whole := context.WithoutCancel(ctx)
		message, err := e.message(whole, b)
		if errors.Is(err, pgx.ErrNoRows) { // read, or no longer theirs to see
			if err := e.release(whole, b, false); err != nil {
				return err
			}
			continue
		}
		if err == nil {
			err = e.Mail.Send(whole, message)
		}
		switch {
		case err == nil:
		case errors.Is(err, mail.ErrRefused), errors.Is(err, mail.ErrUnsure):
			slog.Warn("an email won't be tried again", "notification", b.ids[0], "notifications", len(b.ids), "error", err)
		default:
			failed := e.release(whole, b, true)
			if failed != nil || !errors.Is(err, mail.ErrLater) {
				return errors.Join(err, failed)
			}
			slog.Warn("an email will be tried again", "notification", b.ids[0], "notifications", len(b.ids), "error", err)
		}
	}
	return ctx.Err()
}

// batch is what one email is about.
type batch struct {
	recipient string
	ids       []int64
	attempts  int
	now       time.Time
	// summary says that these waited for each other. last is when the summary
	// before this one went out.
	summary bool
	last    *time.Time
}

// claim takes what one email is about. Clearing the times first means that
// nothing is sent twice, even if this process ends or another one runs. If the
// person wants the email later, it changes the times and returns no IDs.
func (e Emails) claim(ctx context.Context) (b batch, err error) {
	// Stopping between the update and its answer would lose the email.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	err = pgx.BeginFunc(ctx, e.DB, func(tx pgx.Tx) error {
		b = batch{}
		if e.Now != nil {
			b.now = e.Now().Truncate(time.Microsecond)
		} else if err := tx.QueryRow(ctx, "SELECT now()").Scan(&b.now); err != nil {
			return err
		}
		// With the person locked, no other sender decides about them, and their
		// settings stay as they are.
		var s settings
		if err := tx.QueryRow(ctx, `SELECT u.account_id, u.email_summary_at, `+scheduleColumns+`
			FROM notifications n JOIN users u ON u.account_id = n.recipient
			WHERE n.email_at <= $1 ORDER BY n.email_at LIMIT 1 FOR NO KEY UPDATE OF u SKIP LOCKED`, b.now).
			Scan(append([]any{&b.recipient, &b.last}, s.fields()...)...); err != nil {
			return err
		}
		var oldest *time.Time
		var held bool
		if err := tx.QueryRow(ctx, `SELECT min(created_at), coalesce(bool_or(email_held_until IS NOT NULL), false)
			FROM notifications WHERE recipient = $1 AND email_at <= $2`, b.recipient, b.now).Scan(&oldest, &held); err != nil {
			return err
		}
		if oldest == nil {
			return nil // another sender was faster
		}
		var last time.Time
		if b.last != nil {
			last = *b.last
		}
		if at := s.schedule().when(*oldest, last, b.now); at.After(b.now) {
			// What was tried already has only a day from its first promised time.
			_, err := tx.Exec(ctx, `UPDATE notifications SET email_at = $3,
					email_held_until = CASE WHEN email_attempts > 0 THEN coalesce(email_held_until, $3) ELSE $3 END
				WHERE recipient = $1 AND email_at <= $2`, b.recipient, b.now, at)
			return err
		}
		b.summary = held || s.Daily != nil
		rows, err := tx.Query(ctx, `UPDATE notifications SET email_at = NULL, email_attempts = email_attempts + 1
			WHERE recipient = $1 AND email_at IS NOT NULL AND CASE WHEN $2 THEN $3 OR email_held_until IS NOT NULL
				ELSE id = (SELECT id FROM notifications WHERE recipient = $1 AND email_at <= $4 ORDER BY email_at, id LIMIT 1) END
			RETURNING id, email_attempts`, b.recipient, b.summary, s.Daily != nil, b.now)
		if err != nil {
			return err
		}
		var id int64
		var attempts int
		_, err = pgx.ForEachRow(rows, []any{&id, &attempts}, func() error {
			b.ids = append(b.ids, id)
			b.attempts = max(b.attempts, attempts)
			return nil
		})
		if err != nil || !b.summary {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE users SET email_summary_at = $2 WHERE account_id = $1", b.recipient, b.now)
		return err
	})
	return b, err
}

// release undoes a claim that sent nothing. With again, it will be tried again
// after a pause.
func (e Emails) release(ctx context.Context, b batch, again bool) error {
	return pgx.BeginFunc(ctx, e.DB, func(tx pgx.Tx) error {
		if b.summary {
			if _, err := tx.Exec(ctx, `UPDATE users SET email_summary_at = $3
				WHERE account_id = $1 AND email_summary_at = $2`, b.recipient, b.now, b.last); err != nil {
				return err
			}
		}
		if !again {
			return nil
		}
		_, err := tx.Exec(ctx, `UPDATE notifications
			SET email_at = $3::timestamptz + least(interval '1 minute' * power(5, $2::int - 1), interval '4 hours')
			WHERE id = ANY($1) AND email_at IS NULL`, b.ids, b.attempts, b.now)
		return err
	})
}

var statusNames = map[string]string{"To Do": "name.toDo", "In Progress": "name.inProgress", "Done": "name.done"}

// mostShown is how many events a summary has. It counts the older ones.
const mostShown = 50

// An email about one comment has this many characters of its text at most, and
// a summary this many for each comment.
const (
	mostText        = 2000
	mostTextSummary = 200
)

type event struct {
	ruleName, projectKey, message string
	bulk                          []string
	id, project, issue            int64
	kind, what, actor, from, to   string
	key, summary, name            string
	created                       time.Time
	// said is the comment as a document, if emails have the text of comments.
	said []byte
}

func (e Emails) message(ctx context.Context, b batch) (mail.Message, error) {
	var m mail.Message
	var stop string
	var total int
	// The text of a comment is read with the checks, in one statement. So it is
	// what the comment says now, and only for someone who can see it now.
	rows, err := e.DB.Query(ctx, `SELECT u.email::text, coalesce(u.language, ''), u.email_stop, count(*) OVER (),
			n.id, n.kind, coalesce(`+updated+`, ''), a.display_name, n.created_at,
			coalesce(n.rule_name, ''), coalesce(n.project_key, ''), coalesce(n.message, ''),
			i.id, p.key || '-' || i.number, i.summary, p.id, p.name,
			coalesce(status.item->>'fromString', ''), coalesce(status.item->>'toString', ''),
			(SELECT said.body FROM comments said WHERE said.id = n.comment_id AND (SELECT comment_text FROM email_settings)
				AND `+access.VisibleComment("said", "i", "$2")+`),
		ARRAY(SELECT x.id::text FROM unnest(n.bulk_ids,n.bulk_kinds) AS b(id,kind)
			JOIN issues x ON x.id=b.id WHERE `+access.VisibleIssue("x", "$2")+`
			AND `+choice("$2", "x.project_id", "b.kind")+`='all')
		FROM notifications n JOIN users u ON u.account_id = n.recipient
		JOIN issues i ON i.id = n.issue_id JOIN projects p ON p.id = i.project_id
		JOIN users a ON a.account_id = n.actor
		LEFT JOIN issue_changes c ON c.id = n.change_id AND c.issue_id = i.id AND n.kind = 'status'
		LEFT JOIN LATERAL jsonb_array_elements(c.items) status(item) ON status.item->>'field' = 'status'
		WHERE n.id = ANY($1) AND n.recipient = $2 AND n.read_at IS NULL
			AND coalesce(n.email_held_until, n.created_at) > $3::timestamptz - `+emailLife+`
			AND `+choice("$2", "i.project_id", "n.kind")+` = 'all'
			AND u.active AND u.email_notifications AND `+access.VisibleIssue("i", "$2")+`
			AND (n.comment_id IS NULL OR EXISTS (SELECT 1 FROM comments c WHERE c.id = n.comment_id AND `+access.VisibleComment("c", "i", "$2")+`))
			AND `+seesWork("$2")+`
		ORDER BY n.created_at DESC, n.id DESC LIMIT $4`, b.ids, b.recipient, b.now, mostShown)
	if err != nil {
		return m, err
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v event, err error) {
		err = row.Scan(&m.To, &m.Language, &stop, &total, &v.id, &v.kind, &v.what, &v.actor, &v.created, &v.ruleName, &v.projectKey, &v.message,
			&v.issue, &v.key, &v.summary, &v.project, &v.name, &v.from, &v.to, &v.said, &v.bulk)
		return v, err
	})
	if err != nil {
		return m, err
	}
	if len(events) == 0 {
		return m, pgx.ErrNoRows
	}
	m.Note = mail.Phrase{Key: "email.why", Values: map[string]string{"site": e.Site}}
	m.Stop = e.Site + "/email/stop/" + url.PathEscape(stop)
	first := events[0]
	if total == 1 {
		m.Subject = "[" + first.key + "] " + first.summary
		m.Title = first.key + " " + first.summary
		m.Text = first.text(m.Language)
		m.Quote = first.quote(m.Language, mostText)
		m.Link = e.link(first)
		m.Button = mail.Phrase{Key: "email.open"}
		if len(first.bulk) > 0 {
			m.Subject = mail.Translate(m.Language, "bulk.title")
			m.Title = m.Subject
			m.Button = mail.Phrase{Key: "nav.search"}
		}
		// A mention that is added later is a new message about the same comment.
		m.ID = fmt.Sprintf("notification-%d-%d", first.id, first.created.UnixMicro())
		m.Thread = fmt.Sprintf("issue-%d", first.issue)
		return m, nil
	}
	m.Text = mail.Phrase{Key: "email.summary", Values: map[string]string{"count": strconv.Itoa(total)}}
	m.Groups = e.groups(events, m.Language)
	if rest := total - len(events); rest > 0 {
		m.More = mail.Phrase{Key: "email.older", Values: map[string]string{"count": strconv.Itoa(rest)}}
	}
	m.Link = e.Site + "/notifications?unread=true"
	m.Button = mail.Phrase{Key: "email.openAll"}
	m.ID = fmt.Sprintf("summary-%d-%d", first.id, first.created.UnixMicro())
	return m, nil
}

func (e Emails) link(v event) string {
	if len(v.bulk) > 0 {
		return e.Site + "/search?jql=" + url.QueryEscape("id in ("+strings.Join(v.bulk, ",")+")")
	}
	return e.Site + "/browse/" + url.PathEscape(v.key)
}

func (v event) text(language string) mail.Phrase {
	if v.kind == "rule" {
		return mail.Phrase{Key: "notification.rule", Values: map[string]string{"rule": v.ruleName, "project": v.projectKey}}
	}
	if len(v.bulk) > 0 {
		return mail.Phrase{Key: "bulk.changed", Values: map[string]string{"count": strconv.Itoa(len(v.bulk))}}
	}
	name := func(status string) string {
		if known := statusNames[status]; known != "" {
			return mail.Translate(language, known)
		}
		return status
	}
	key := "notification." + v.kind
	if v.what != "" {
		key += "." + v.what
	}
	return mail.Phrase{Key: key, Values: map[string]string{"actor": v.actor, "from": name(v.from), "to": name(v.to)}}
}

// quote returns the message of a rule or a person, or the comment text allowed in emails.
func (v event) quote(language string, most int) string {
	if v.message != "" {
		return shorten(v.message, most)
	}
	return shorten(plainText(v.said, mail.Translate(language, "email.notText")), most)
}

// groups puts events, which start with the newest, in their issues and
// projects. In each of these the newest comes last.
func (e Emails) groups(events []event, language string) []mail.Group {
	var out []mail.Group
	projects, issues := map[int64]int{}, map[int64]int{}
	for _, v := range events {
		p, ok := projects[v.project]
		if !ok {
			p = len(out)
			projects[v.project] = p
			out = append(out, mail.Group{Title: v.name})
		}
		i, ok := issues[v.issue]
		if !ok {
			i = len(out[p].Issues)
			issues[v.issue] = i
			out[p].Issues = append(out[p].Issues, mail.Issue{Title: v.key + " " + v.summary, Link: e.link(v)})
		}
		issue := &out[p].Issues[i]
		issue.Lines = append(issue.Lines, mail.Line{Text: v.text(language), Quote: v.quote(language, mostTextSummary)})
	}
	slices.Reverse(out)
	for _, g := range out {
		slices.Reverse(g.Issues)
		for _, i := range g.Issues {
			slices.Reverse(i.Lines)
		}
	}
	return out
}

func (s service) emailRoutes(mux *http.ServeMux) {
	const path = "/rest/gidora/1/email-notifications"
	mux.HandleFunc("GET "+path, s.Require(s.getEmails))
	mux.HandleFunc("PUT "+path, s.Require(s.setEmails))
	mux.HandleFunc("POST /rest/gidora/1/email-stop/{token}", httpapi.Handle(s.stopEmails))
	// Mail programs send their request to the address of the page.
	mux.HandleFunc("POST /email/stop/{token}", httpapi.Handle(s.stopEmails))
}

func (s service) getEmails(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var on bool
	if err := s.DB.QueryRow(r.Context(), "SELECT email_notifications FROM users WHERE account_id = $1", u.AccountID).Scan(&on); err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, on)
	return nil
}

func (s service) setEmails(w http.ResponseWriter, r *http.Request, u auth.User) error {
	on, err := httpapi.Read[*bool](w, r)
	if err != nil {
		return err
	}
	if on == nil {
		return httpapi.Fail(http.StatusBadRequest, "Send true or false.")
	}
	if _, err := s.DB.Exec(r.Context(), "UPDATE users SET email_notifications = $2 WHERE account_id = $1", u.AccountID, *on); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s service) stopEmails(w http.ResponseWriter, r *http.Request) error {
	tag, err := s.DB.Exec(r.Context(), "UPDATE users SET email_notifications = false WHERE email_stop = $1", r.PathValue("token"))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpapi.Fail(http.StatusNotFound, "This link doesn't work.")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
