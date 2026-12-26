package notifications

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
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
		id, attempts, err := e.claim(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// From here on stopping would leave it unclear what was sent.
		whole := context.WithoutCancel(ctx)
		message, err := e.message(whole, id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // read, or no longer theirs to see
		}
		if err == nil {
			err = e.Mail.Send(whole, message)
		}
		switch {
		case err == nil:
		case errors.Is(err, mail.ErrRefused), errors.Is(err, mail.ErrUnsure):
			slog.Warn("an email won't be tried again", "notification", id, "error", err)
		default:
			_, failed := e.DB.Exec(whole, `UPDATE notifications
				SET email_at = now() + least(interval '1 minute' * power(5, $2::int - 1), interval '4 hours')
				WHERE id = $1 AND email_at IS NULL`, id, attempts)
			if failed != nil || !errors.Is(err, mail.ErrLater) {
				return errors.Join(err, failed)
			}
			slog.Warn("an email will be tried again", "notification", id, "error", err)
		}
	}
	return ctx.Err()
}

// claim takes one email. Clearing the time first means that nothing is sent
// twice, even if this process ends or another one runs.
func (e Emails) claim(ctx context.Context) (id int64, attempts int, err error) {
	// Stopping between the update and its answer would lose the email.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	err = e.DB.QueryRow(ctx, `UPDATE notifications SET email_at = NULL, email_attempts = email_attempts + 1
		WHERE id = (SELECT id FROM notifications WHERE email_at <= now() ORDER BY email_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id, email_attempts`).Scan(&id, &attempts)
	return id, attempts, err
}

var statusNames = map[string]string{"To Do": "name.toDo", "In Progress": "name.inProgress", "Done": "name.done"}

func (e Emails) message(ctx context.Context, id int64) (mail.Message, error) {
	var m mail.Message
	var kind, actor, key, summary, from, to, stop string
	var issue int64
	var created time.Time
	err := e.DB.QueryRow(ctx, `SELECT u.email, coalesce(u.language, ''), u.email_stop, n.kind, a.display_name, n.created_at,
			i.id, p.key || '-' || i.number, i.summary,
			coalesce(status.item->>'fromString', ''), coalesce(status.item->>'toString', '')
		FROM notifications n JOIN users u ON u.account_id = n.recipient
		JOIN issues i ON i.id = n.issue_id JOIN projects p ON p.id = i.project_id
		JOIN users a ON a.account_id = n.actor
		LEFT JOIN issue_changes c ON c.id = n.change_id AND c.issue_id = i.id AND n.kind = 'status'
		LEFT JOIN LATERAL jsonb_array_elements(c.items) status(item) ON status.item->>'field' = 'status'
		WHERE n.id = $1 AND n.read_at IS NULL AND n.created_at > now() - `+emailLife+`
			AND NOT EXISTS (SELECT 1 FROM notification_settings s WHERE s.account_id = n.recipient AND s.kind = n.kind)
			AND u.active AND u.email_notifications AND `+access.VisibleIssue("i", "n.recipient")+`
			AND (n.comment_id IS NULL OR EXISTS (SELECT 1 FROM comments c WHERE c.id = n.comment_id AND `+access.VisibleComment("c", "i", "n.recipient")+`))`, id).
		Scan(&m.To, &m.Language, &stop, &kind, &actor, &created, &issue, &key, &summary, &from, &to)
	if err != nil {
		return m, err
	}
	name := func(status string) string {
		if known := statusNames[status]; known != "" {
			return mail.Translate(m.Language, known)
		}
		return status
	}
	m.Subject = "[" + key + "] " + summary
	m.Title = key + " " + summary
	m.Text = mail.Phrase{Key: "notification." + kind, Values: map[string]string{"actor": actor, "from": name(from), "to": name(to)}}
	m.Link = e.Site + "/browse/" + url.PathEscape(key)
	m.Button = mail.Phrase{Key: "email.open"}
	m.Note = mail.Phrase{Key: "email.why", Values: map[string]string{"site": e.Site}}
	m.Stop = e.Site + "/email/stop/" + url.PathEscape(stop)
	// A mention that is added later is a new message about the same comment.
	m.ID = fmt.Sprintf("notification-%d-%d", id, created.UnixMicro())
	m.Thread = fmt.Sprintf("issue-%d", issue)
	return m, nil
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
