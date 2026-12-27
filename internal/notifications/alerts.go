package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/mail"
	"github.com/occupysaas/gidora/internal/push"
)

const (
	alertPause   = 5 * time.Second
	alertSenders = 8 // side by side, so that a slow service doesn't hold up everyone
	alertTimeout = 5 * time.Second
	// Nobody wants to hear on a device what happened hours ago.
	alertLife  = time.Hour
	alertTries = 4
	// How long a claim keeps others away. Longer than a whole batch can take.
	alertClaim = 2 * time.Minute
	alertBatch = 10
)

// queueAlerts runs in the transaction of the event. Alerts wait a moment, so that
// reading the notification right away cancels them.
func queueAlerts(ctx context.Context, tx pgx.Tx, ids []int64, recipients []string) error {
	// A device that is locked is just being removed.
	_, err := tx.Exec(ctx, `INSERT INTO push_queue (notification_id, device_id)
		SELECT n.id, d.id FROM unnest($1::bigint[], $2::text[]) n(id, recipient)
		JOIN sessions s ON s.account_id = n.recipient AND s.expires_at > now()
		JOIN push_devices d ON d.session_hash = s.token_hash
		WHERE (SELECT enabled FROM push_settings)
		FOR KEY SHARE OF d SKIP LOCKED
		ON CONFLICT (notification_id, device_id) DO UPDATE
			SET created_at = excluded.created_at, due_at = excluded.due_at, attempts = 0`, ids, recipients)
	return err
}

// Alerts sends alerts to devices.
type Alerts struct {
	DB *pgxpool.Pool
	// Site is the public address without a final slash, or empty.
	Site string
	// HTTP is nil for connections to public addresses only.
	HTTP http.RoundTripper
	// Now is the clock, or nil for that of the database.
	Now func() time.Time
}

// Run sends alerts until ctx ends. It finishes those that it is sending.
func (a Alerts) Run(ctx context.Context) {
	if a.HTTP == nil {
		a.HTTP = push.Transport()
	}
	var senders sync.WaitGroup
	for range alertSenders {
		senders.Go(func() {
			ticker := time.NewTicker(alertPause)
			defer ticker.Stop()
			for {
				if err := a.SendDue(ctx); err != nil && ctx.Err() == nil {
					slog.Error("alerts were not sent", "error", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		})
	}
	senders.Wait()
}

// SendDue sends until nothing is due.
func (a Alerts) SendDue(ctx context.Context) error {
	for ctx.Err() == nil {
		due, err := a.claim(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, one := range due {
			if ctx.Err() != nil {
				break // the others are tried again when the claim is over
			}
			// From here on stopping would leave it unclear what was sent.
			if err := a.send(context.WithoutCancel(ctx), one); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

// alert is one notification for one device.
type alert struct {
	notification, device int64
	attempts             int
	created, now         time.Time
}

// claim takes what is due for one person. It returns none if quiet hours have
// just dropped it.
func (a Alerts) claim(ctx context.Context) (due []alert, err error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	err = pgx.BeginFunc(ctx, a.DB, func(tx pgx.Tx) error {
		var now time.Time
		if a.Now != nil {
			now = a.Now().Truncate(time.Microsecond)
		} else if err := tx.QueryRow(ctx, "SELECT now()").Scan(&now); err != nil {
			return err
		}
		const mine = `(SELECT d.id FROM push_devices d JOIN sessions s ON s.token_hash = d.session_hash WHERE s.account_id = $1)`
		var recipient string
		var s settings
		if err := tx.QueryRow(ctx, `SELECT u.account_id, `+scheduleColumns+`
			FROM push_queue q JOIN push_devices d ON d.id = q.device_id
			JOIN sessions s ON s.token_hash = d.session_hash JOIN users u ON u.account_id = s.account_id
			WHERE q.due_at <= $1 ORDER BY q.due_at LIMIT 1 FOR NO KEY UPDATE OF u SKIP LOCKED`, now).
			Scan(append([]any{&recipient}, s.fields()...)...); err != nil {
			return err
		}
		oldest := now.Add(-alertLife)
		if s.schedule().afterQuiet(now).After(now) {
			oldest = now // it isn't made up for later
		}
		if _, err := tx.Exec(ctx, `DELETE FROM push_queue WHERE device_id IN `+mine+` AND due_at <= $2 AND created_at <= $3`, recipient, now, oldest); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `UPDATE push_queue q SET due_at = $3, attempts = q.attempts + 1
			FROM (SELECT notification_id, device_id FROM push_queue WHERE device_id IN `+mine+` AND due_at <= $2
				ORDER BY due_at, notification_id, device_id LIMIT $4) next
			WHERE q.notification_id = next.notification_id AND q.device_id = next.device_id
			RETURNING q.notification_id, q.device_id, q.attempts, q.created_at`, recipient, now, now.Add(alertClaim), alertBatch)
		if err != nil {
			return err
		}
		due, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (alert, error) {
			one := alert{now: now}
			err := row.Scan(&one.notification, &one.device, &one.attempts, &one.created)
			return one, err
		})
		return err
	})
	return due, err
}

func (a Alerts) send(ctx context.Context, one alert) error {
	device, message, key, err := a.message(ctx, one)
	if errors.Is(err, pgx.ErrNoRows) { // read, or no longer theirs to see
		return a.drop(ctx, one)
	}
	if err != nil {
		return err
	}
	life := alertLife - one.now.Sub(one.created)
	trying, cancel := context.WithTimeout(ctx, alertTimeout)
	answer, err := push.Send(trying, a.HTTP, key, a.Site, device, message, life)
	cancel()
	switch {
	case err == nil && answer.Sent():
	case err == nil && answer.Gone():
		_, err := a.DB.Exec(ctx, "DELETE FROM push_devices WHERE id = $1", one.device)
		return err
	case errors.Is(err, push.ErrDevice), errors.Is(err, push.ErrAddress), err == nil && !answer.Later(), one.attempts >= alertTries:
		slog.Warn("an alert won't be tried again", "notification", one.notification, "device", one.device, "status", answer.Status, "error", err)
	default:
		pause := max(answer.After, 30*time.Second<<(2*(one.attempts-1)))
		_, err := a.DB.Exec(ctx, `UPDATE push_queue SET due_at = $4 WHERE notification_id = $1 AND device_id = $2 AND attempts = $3`,
			one.notification, one.device, one.attempts, one.now.Add(pause))
		return err
	}
	return a.drop(ctx, one)
}

// drop leaves a row alone that waits for something new.
func (a Alerts) drop(ctx context.Context, one alert) error {
	_, err := a.DB.Exec(ctx, "DELETE FROM push_queue WHERE notification_id = $1 AND device_id = $2 AND attempts = $3",
		one.notification, one.device, one.attempts)
	return err
}

// message says what kind of event it was and on which issue. It can appear on a
// locked screen, so there is no title, text or name in it.
func (a Alerts) message(ctx context.Context, one alert) (d push.Device, message []byte, key push.Key, err error) {
	var private []byte
	var issue, kind, language string
	err = a.DB.QueryRow(ctx, `SELECT d.endpoint, d.public_key, d.secret, o.private_key,
			p.key || '-' || i.number, n.kind, coalesce(u.language, 'en')
		FROM notifications n JOIN users u ON u.account_id = n.recipient
		JOIN sessions s ON s.account_id = u.account_id AND s.expires_at > now()
		JOIN push_devices d ON d.session_hash = s.token_hash
		JOIN push_settings o ON o.enabled
		JOIN issues i ON i.id = n.issue_id JOIN projects p ON p.id = i.project_id
		WHERE n.id = $1 AND d.id = $2 AND n.read_at IS NULL AND u.active
			AND `+choice("n.recipient", "i.project_id", "n.kind")+` = 'all'
			AND `+access.VisibleIssue("i", "n.recipient")+`
			AND (n.comment_id IS NULL OR EXISTS (SELECT 1 FROM comments c WHERE c.id = n.comment_id AND `+access.VisibleComment("c", "i", "n.recipient")+`))
			AND `+seesWork("n.recipient"),
		one.notification, one.device).Scan(&d.Endpoint, &d.PublicKey, &d.Secret, &private, &issue, &kind, &language)
	if err != nil {
		return d, nil, key, err
	}
	if key, err = push.ReadKey(private); err != nil {
		return d, nil, key, err
	}
	message, err = json.Marshal(map[string]string{
		"title": issue,
		"body":  mail.Translate(language, "device."+kind),
		"lang":  language,
		"url":   "/browse/" + url.PathEscape(issue),
		// A second alert about the same takes the place of the first.
		"tag": kind + "-" + issue,
	})
	return d, message, key, err
}
