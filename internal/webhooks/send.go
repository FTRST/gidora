package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/outbound"
)

const (
	pollPause   = 5 * time.Second
	senders     = 8 // side by side, so that a slow receiver doesn't hold up the others
	appSenders  = 2 // only for the webhooks of programs
	sendTimeout = 10 * time.Second
	testTimeout = 5 * time.Second
	// How long a claim keeps others away. Longer than writing and sending can take.
	claimLife = 2 * time.Minute
	writeTime = 30 * time.Second

	longestWait = 48 * time.Hour
	mostWaiting = 10000
	// After this long and this many tries without a success, a webhook is turned off.
	giveUpAfter = 72 * time.Hour
	giveUpTries = 8
	longestStop = 15 * time.Minute
	mostRetry   = 6 * time.Hour

	forgetPause = time.Hour // between removals of old deliveries
)

// pauses are those between the tries of one event.
var pauses = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour}

// Run sends events until ctx ends. It finishes those that it is sending.
func (s *Service) Run(ctx context.Context) {
	var all sync.WaitGroup
	for n := range senders + appSenders {
		all.Go(func() {
			// They take turns to look, so an event waits less than a second. The few for
			// programs look as often together as the others.
			app, pause, turn := n >= senders, pollPause, n
			if app {
				pause, turn = pollPause/senders*appSenders, n-senders
			}
			next := time.NewTimer(pollPause / senders * time.Duration(turn))
			defer next.Stop()
			var forgot time.Time
			for {
				select {
				case <-ctx.Done():
					return
				case <-next.C:
				}
				if err := s.sendDue(ctx, app); err != nil && ctx.Err() == nil {
					slog.Error("webhook events were not sent", "error", err)
				}
				if n == 0 && time.Since(forgot) > forgetPause {
					forgot = time.Now()
					if err := s.Forget(ctx); err != nil && ctx.Err() == nil {
						slog.Error("old webhook deliveries were not removed", "error", err)
					}
				}
				next.Reset(pause)
			}
		})
	}
	all.Wait()
}

// SendDue sends until nothing is due.
func (s *Service) SendDue(ctx context.Context) error {
	if err := s.sendDue(ctx, false); err != nil {
		return err
	}
	return s.sendDue(ctx, true)
}

func (s *Service) sendDue(ctx context.Context, app bool) error {
	for ctx.Err() == nil {
		j, err := s.claim(ctx, app)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// From here on stopping would leave it unclear what was sent.
		if err := s.send(context.WithoutCancel(ctx), j); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// job is one event for one webhook that this sender has claimed.
type job struct {
	app                                  bool
	fields                               []string
	property                             string
	ruleID                               int64
	ruleName                             string
	webhook, turn, id                    int64 // id is 0 if nothing is left to send
	owner, url, secret, jql              string
	identifier, kind, actor              string
	about                                string
	issue, sprint, project               int64
	change, comment, attachment, worklog int64
	body                                 json.RawMessage
	happened                             time.Time
	attempts                             int
	earlier                              int // tries before someone sent it again
}

func (s *Service) now(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) (now time.Time, err error) {
	if s.Now != nil {
		return s.Now().Truncate(time.Microsecond), nil
	}
	err = db.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now)
	return now, err
}

// ready is the condition for an event e whose turn it is at $1. Later events
// about the same thing wait for it.
const ready = `e.webhook_id = w.id AND e.due_at <= $1 AND NOT EXISTS (
	SELECT 1 FROM webhook_events f WHERE f.webhook_id = e.webhook_id AND f.about = e.about AND f.id < e.id)`

// claim takes the webhook that waits longest, and its oldest event. Nobody else
// sends for this webhook until finish or until the claim runs out.
func (s *Service) claim(ctx context.Context, app bool) (j job, err error) {
	owned, limit := events.Owned, mostWaiting
	if app {
		owned, limit = events.AppOwned, events.AppWaiting
	}
	j.app = app
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		now, err := s.now(ctx, tx)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT w.id, w.owner, w.url, w.secret, w.jql, w.field_ids FROM `+owned+`
			WHERE w.due_at <= $1 AND EXISTS (SELECT 1 FROM webhook_events e WHERE `+ready+`)
			ORDER BY w.due_at, w.id LIMIT 1 FOR NO KEY UPDATE OF w SKIP LOCKED`, now).
			Scan(&j.webhook, &j.owner, &j.url, &j.secret, &j.jql, &j.fields); err != nil {
			return err
		}
		old, err := tx.Exec(ctx, `DELETE FROM webhook_events WHERE webhook_id = $1 AND (created_at < $2
			OR id <= (SELECT id FROM webhook_events WHERE webhook_id = $1 ORDER BY id DESC OFFSET $3 LIMIT 1))`,
			j.webhook, now.Add(-longestWait), limit)
		if err != nil {
			return err
		}
		if n := old.RowsAffected(); n > 0 {
			slog.Warn("webhook events waited too long and were dropped", "webhook", j.webhook, "events", n)
		}
		if err := tx.QueryRow(ctx, "UPDATE webhooks SET due_at = $2, turn = turn + 1, lost = lost + $3 WHERE id = $1 RETURNING turn",
			j.webhook, now.Add(claimLife), old.RowsAffected()).Scan(&j.turn); err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `UPDATE webhook_events SET attempts = attempts + 1
			WHERE id = (SELECT e.id FROM webhook_events e JOIN webhooks w ON w.id = $2 WHERE `+ready+` ORDER BY e.id LIMIT 1)
			RETURNING id, identifier::text, kind, actor, about, coalesce(issue_id, 0), coalesce(sprint_id, 0), coalesce(project_id, 0),
				coalesce(change_id, 0), coalesce(comment_id, 0), coalesce(attachment_id, 0), coalesce(worklog_id, 0), body, coalesce(happened_at, created_at), attempts, earlier, coalesce(property_key, '')`, now, j.webhook).
			Scan(&j.id, &j.identifier, &j.kind, &j.actor, &j.about, &j.issue, &j.sprint, &j.project, &j.change, &j.comment, &j.attachment, &j.worklog, &j.body, &j.happened, &j.attempts, &j.earlier, &j.property)
		if errors.Is(err, pgx.ErrNoRows) { // it was too old
			_, err = tx.Exec(ctx, "UPDATE webhooks SET due_at = $2 WHERE id = $1", j.webhook, now)
		}
		return err
	})
	return j, err
}

func (s *Service) send(ctx context.Context, j job) error {
	if j.id == 0 {
		return nil
	}
	writing, cancel := context.WithTimeout(ctx, writeTime)
	body, err := s.body(writing, j)
	cancel()
	var broken queryError
	switch {
	case errors.Is(err, errNothing):
		return s.finish(ctx, j, nil)
	case errors.Is(err, errOwner):
		// It waits for whoever takes over.
		_, err := s.DB.Exec(ctx, "UPDATE webhooks SET due_at = now() WHERE id = $1 AND turn = $2", j.webhook, j.turn)
		return err
	case errors.As(err, &broken):
		slog.Warn("a webhook was turned off because its JQL no longer works", "webhook", j.webhook)
		return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
			// Someone may have changed it since.
			tag, err := tx.Exec(ctx, "SELECT FROM webhooks WHERE id = $1 AND turn = $2 FOR NO KEY UPDATE", j.webhook, j.turn)
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
			return stop(ctx, tx, j.webhook, "invalidQuery", string(broken))
		})
	case err != nil:
		// It isn't the receiver's fault, so this doesn't count against it.
		slog.Error("a webhook event could not be written", "webhook", j.webhook, "event", j.kind, "error", err)
		return s.finish(ctx, j, &answer{own: true, again: true})
	}
	a := s.post(ctx, sendTimeout, j.url, j.secret, j.identifier, j.earlier+j.attempts-1, body)
	return s.finish(ctx, j, &a)
}

// finish gives the webhook back. a is nil if there was nothing to send.
func (s *Service) finish(ctx context.Context, j job, a *answer) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		now, err := s.now(ctx, tx)
		if err != nil {
			return err
		}
		sent := a == nil || a.sent()
		var failures int
		var since *time.Time
		mine := true
		err = tx.QueryRow(ctx, "SELECT failures, failing_since FROM webhooks WHERE id = $1 AND turn = $2 FOR NO KEY UPDATE", j.webhook, j.turn).Scan(&failures, &since)
		if errors.Is(err, pgx.ErrNoRows) {
			// Someone changed or turned off the webhook, or the claim ran out.
			mine, err = false, nil
		}
		if err != nil {
			return err
		}
		if a != nil && !a.own {
			if err := record(ctx, tx, j, *a, now); err != nil {
				return err
			}
		}
		if sent {
			if _, err := tx.Exec(ctx, "DELETE FROM webhook_events WHERE id = $1", j.id); err != nil || !mine {
				return err
			}
			if a == nil {
				_, err = tx.Exec(ctx, "UPDATE webhooks SET due_at = $2 WHERE id = $1", j.webhook, now)
			} else {
				_, err = tx.Exec(ctx, `UPDATE webhooks SET due_at = $2, tried_at = $2, status = $3, problem = NULL, failures = 0, failing_since = NULL
					WHERE id = $1`, j.webhook, now, a.status)
			}
			return err
		}
		if !mine {
			return nil
		}

		lost, due := 0, now
		if a.again && j.attempts <= len(pauses) {
			if _, err := tx.Exec(ctx, "UPDATE webhook_events SET due_at = $2 WHERE id = $1", j.id, now.Add(max(pauses[j.attempts-1], a.after))); err != nil {
				return err
			}
		} else {
			lost = 1
			slog.Warn("a webhook event was given up", "webhook", j.webhook, "event", j.kind, "status", a.status, "problem", a.problem)
			if _, err := tx.Exec(ctx, "DELETE FROM webhook_events WHERE id = $1", j.id); err != nil {
				return err
			}
		}
		if a.own {
			_, err := tx.Exec(ctx, "UPDATE webhooks SET due_at = $2, lost = lost + $3 WHERE id = $1", j.webhook, now, lost)
			return err
		}
		if a.again {
			// The receiver may be down, so other events wait a little too.
			due = now.Add(max(min(10*time.Second<<min(failures, 10), longestStop), a.after))
		}
		if since == nil {
			since = &now
		}
		if _, err := tx.Exec(ctx, `UPDATE webhooks SET due_at = $2, tried_at = $3, status = nullif($4, 0), problem = nullif($5, ''),
			failures = failures + 1, failing_since = $6, lost = lost + $7 WHERE id = $1`,
			j.webhook, due, now, a.status, a.problem, since, lost); err != nil {
			return err
		}
		if failures+1 < giveUpTries || now.Sub(*since) < giveUpAfter {
			return nil
		}
		slog.Warn("a webhook was turned off because nothing arrived for days", "webhook", j.webhook, "status", a.status, "problem", a.problem)
		return stop(ctx, tx, j.webhook, "unreachable", "")
	})
}

// answer is what came of a request: a status, or a problem.
type answer struct {
	status  int
	problem string
	again   bool // whether another try can help
	after   time.Duration
	took    time.Duration
	own     bool // Gidora couldn't write the event
}

func (a answer) sent() bool { return a.status >= 200 && a.status < 300 }

// errAddress is the answer of the check, for every kind of address.
var errAddress = errors.New("this address isn't allowed")

// transport returns the one for https, or for http, which only listed networks
// may use.
func (s *Service) transport(scheme string) http.RoundTripper {
	s.connect.Do(func() {
		only := func(allows func(netip.Addr) bool) http.RoundTripper {
			return outbound.Transport(func(to netip.AddrPort) error {
				if !allows(to.Addr()) {
					return errAddress
				}
				return nil
			})
		}
		s.secure, s.plain = only(s.Networks.Allows), only(s.Networks.Listed)
	})
	if scheme == "https" {
		return s.secure
	}
	return s.plain
}

func signature(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// post sends body once. Nothing in the answer or the log contains the address.
func (s *Service) post(ctx context.Context, timeout time.Duration, address, secret, identifier string, retry int, body []byte) (out answer) {
	start := time.Now()
	defer func() { out.took = time.Since(start) }()
	u, err := url.Parse(address)
	if err != nil {
		return answer{problem: "address"}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return answer{problem: "address"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Gidora")
	req.Header.Set("X-Atlassian-Webhook-Identifier", identifier)
	if retry > 0 {
		req.Header.Set("X-Atlassian-Webhook-Retry", strconv.Itoa(retry))
	}
	if secret != "" {
		req.Header.Set("X-Hub-Signature", signature(secret, body))
	}
	// A round trip never follows a redirect.
	res, err := s.transport(u.Scheme).RoundTrip(req)
	if err != nil {
		return failed(err)
	}
	// Reading a short answer keeps the connection for the next event.
	_, _ = io.CopyN(io.Discard, res.Body, 4<<10)
	_ = res.Body.Close()
	out = answer{status: res.StatusCode}
	switch {
	case out.status == http.StatusRequestTimeout, out.status == http.StatusConflict, out.status == http.StatusTooEarly,
		out.status == http.StatusTooManyRequests, out.status >= 500:
		out.again, out.after = true, retryAfter(res.Header.Get("Retry-After"), time.Now())
	}
	return out
}

func failed(err error) answer {
	var name *net.DNSError
	var certificate *tls.CertificateVerificationError
	var slow net.Error
	switch {
	case errors.Is(err, errAddress):
		return answer{problem: "address"}
	case errors.As(err, &name):
		// Like a refused address, because this could show which names the server's
		// own network has. But a name can come back.
		return answer{problem: "address", again: true}
	case errors.As(err, &certificate):
		return answer{problem: "certificate", again: true}
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &slow) && slow.Timeout():
		return answer{problem: "timeout", again: true}
	}
	return answer{problem: "connection", again: true}
}

// retryAfter reads seconds or a date.
func retryAfter(text string, now time.Time) time.Duration {
	var wait time.Duration
	if seconds, err := strconv.Atoi(text); err == nil {
		wait = time.Duration(min(max(seconds, 0), int(mostRetry/time.Second))) * time.Second
	} else if at, err := http.ParseTime(text); err == nil {
		wait = max(at.Sub(now), 0)
	}
	return min(wait, mostRetry)
}

// test sends a made-up event right away and says what came of it.
func (s *Service) test(w http.ResponseWriter, r *http.Request, u auth.User) error {
	h, err := find(r, s.DB, u, "")
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	body, err := json.Marshal(map[string]any{
		"timestamp": now.UnixMilli(), "webhookEvent": "gidora:test",
		"webhook": map[string]string{"id": strconv.FormatInt(h.id, 10), "name": h.name},
	})
	if err != nil {
		return err
	}
	a := s.post(r.Context(), testTimeout, h.url, h.secret, rand.Text(), 0, body)
	out := api.WebhookTry{Time: now}
	if a.problem != "" {
		out.Problem = new(api.WebhookProblem(a.problem))
	} else {
		out.Status = new(int32(a.status))
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// RuleRequest uses the same issue representation and delivery policy as a webhook.
type RuleRequest struct {
	Rule, Issue                                 int64
	Name, Event, Owner, URL, Secret, Identifier string
	Created                                     time.Time
	Attempt                                     int
}

type RuleResult struct {
	Retry                   time.Duration
	Failed, OwnerLost, Gone bool
}

func (s *Service) SendRule(ctx context.Context, q RuleRequest) RuleResult {
	writing, cancel := context.WithTimeout(ctx, writeTime)
	body, err := s.body(writing, job{ruleID: q.Rule, ruleName: q.Name, issue: q.Issue, owner: q.Owner, actor: q.Owner, kind: q.Event, happened: q.Created})
	cancel()
	switch {
	case errors.Is(err, errOwner):
		return RuleResult{OwnerLost: true}
	case errors.Is(err, errNothing):
		return RuleResult{Gone: true}
	}
	a := answer{again: true}
	if err == nil {
		a = s.post(ctx, sendTimeout, q.URL, q.Secret, q.Identifier, q.Attempt-1, body)
	}
	if a.again && q.Attempt <= len(pauses) {
		return RuleResult{Retry: max(pauses[q.Attempt-1], a.after)}
	}
	return RuleResult{Failed: !a.sent()}
}
