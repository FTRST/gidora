// Package webhooks tells other systems what happened. Package events fills the
// queue. This one has the operations to manage webhooks, and the sender.
package webhooks

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/outbound"
	"github.com/occupysaas/gidora/internal/search"
)

const most = 50

// Service manages webhooks and sends their events.
type Service struct {
	DB *pgxpool.Pool
	// Networks can be reached besides public addresses.
	Networks outbound.Networks
	// Host is for links if the site has no public address, such as 127.0.0.1:8080.
	Host string
	// Now is the clock for sending, or nil for that of the database.
	Now func() time.Time

	auth          *auth.Service
	issues        *issues.Service
	connect       sync.Once
	secure, plain http.RoundTripper
}

// Routes adds the operations. Run it before Run.
func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service, list *issues.Service) {
	s.auth, s.issues = accounts, list
	list.Deleting = s.deleting
	const path = "/rest/gidora/1/webhook"
	mux.HandleFunc("GET "+path, accounts.Require(s.list))
	mux.HandleFunc("POST "+path, accounts.Require(s.create))
	mux.HandleFunc("GET "+path+"/{id}", accounts.Require(s.get))
	mux.HandleFunc("PUT "+path+"/{id}", accounts.Require(s.change))
	mux.HandleFunc("DELETE "+path+"/{id}", accounts.Require(s.remove))
	mux.HandleFunc("POST "+path+"/{id}/test", accounts.Require(s.test))
	mux.HandleFunc("GET "+path+"/{id}/deliveries", accounts.Require(s.deliveries))
	mux.HandleFunc("POST "+path+"/{id}/deliveries/{deliveryId}/send", accounts.Require(s.again))
}

var (
	adminsOnly = httpapi.Fail(http.StatusForbidden, "Only server administrators can manage webhooks.")
	notFound   = httpapi.Fail(http.StatusNotFound, "The webhook was not found.")
)

// hook is a webhook as stored.
type hook struct {
	id                     int64
	name, url, secret, jql string
	events                 []string
	active                 bool
	stopped                string
	owner                  auth.User
	created                time.Time
	failures               int
	failing, tried         *time.Time
	status                 *int32
	problem, queryProblem  *string
	waiting, lost          int64
}

func read(ctx context.Context, db interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, where string, args ...any) ([]hook, error) {
	rows, err := db.Query(ctx, `SELECT w.id, w.name, w.url, w.secret, w.jql, w.events, w.active, coalesce(w.stopped, ''), w.created_at,
			w.failures, w.failing_since, w.tried_at, w.status, w.problem, w.query_problem, w.lost,
			(SELECT count(*) FROM webhook_events e WHERE e.webhook_id = w.id), `+auth.Columns+`
		FROM webhooks w JOIN users u ON u.account_id = w.owner AND w.grant_id IS NULL `+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (h hook, err error) {
		o := &h.owner
		err = row.Scan(&h.id, &h.name, &h.url, &h.secret, &h.jql, &h.events, &h.active, &h.stopped, &h.created,
			&h.failures, &h.failing, &h.tried, &h.status, &h.problem, &h.queryProblem, &h.lost,
			&h.waiting, &o.AccountID, &o.Email, &o.DisplayName, &o.Administrator, &o.Active, &o.TimeZone)
		return h, err
	})
}

func (h hook) state() api.SiteWebhookState {
	switch {
	case !h.active && h.stopped != "":
		return api.SiteWebhookState(h.stopped)
	case !h.active:
		return "off"
	case !h.owner.Active || !h.owner.Administrator:
		return "ownerLost"
	case h.failures > 0:
		return "failing"
	}
	return "on"
}

func (h hook) api(origin string, viewer auth.User) api.SiteWebhook {
	out := api.SiteWebhook{
		Id: strconv.FormatInt(h.id, 10), Name: h.name, Url: h.url, Jql: h.jql, Signed: h.secret != "", Active: h.active, State: h.state(),
		QueryProblem: h.queryProblem, Owner: h.owner.API(origin, viewer), Created: h.created.UTC(), Waiting: h.waiting, Lost: h.lost,
	}
	for _, kind := range h.events {
		out.Events = append(out.Events, api.WebhookEvent(kind))
	}
	if h.failing != nil {
		out.FailingSince = new(h.failing.UTC())
	}
	if h.tried != nil {
		out.LastTry = &api.WebhookTry{Time: h.tried.UTC(), Status: h.status, Problem: (*api.WebhookProblem)(h.problem)}
	}
	return out
}

func (s *Service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminsOnly
	}
	found, err := read(r.Context(), s.DB, "ORDER BY lower(w.name), w.id")
	if err != nil {
		return err
	}
	out := make([]api.SiteWebhook, len(found))
	for n, h := range found {
		out[n] = h.api(s.auth.Origin(r), u)
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// find returns the webhook that r names. more continues the statement.
func find(r *http.Request, db interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, u auth.User, more string) (hook, error) {
	if !access.Administer.Allows(u.Administrator, nil) {
		return hook{}, adminsOnly
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return hook{}, notFound
	}
	found, err := read(r.Context(), db, "WHERE w.id = $1"+more, id)
	if err != nil {
		return hook{}, err
	}
	if len(found) == 0 {
		return hook{}, notFound
	}
	return found[0], nil
}

func (s *Service) reply(w http.ResponseWriter, r *http.Request, u auth.User, status int) error {
	h, err := find(r, s.DB, u, "")
	if err != nil {
		return err
	}
	httpapi.JSON(w, status, h.api(s.auth.Origin(r), u))
	return nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	return s.reply(w, r, u, http.StatusOK)
}

// administer runs change for someone who is still a server administrator, one
// at a time so that the number of webhooks is right.
func (s *Service) administer(ctx context.Context, u auth.User, change func(pgx.Tx) error) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminsOnly
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('webhooks'))"); err != nil {
			return err
		}
		var admin bool
		err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1 FOR SHARE", u.AccountID).Scan(&admin)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if !access.Administer.Allows(admin, nil) {
			return adminsOnly
		}
		return change(tx)
	})
}

// apply sets what in names and returns what is wrong with it.
func (s *Service) apply(h *hook, in api.WebhookChange) map[string]string {
	errs := map[string]string{}
	if in.Name != nil {
		h.name = strings.TrimSpace(*in.Name)
		if h.name == "" || utf8.RuneCountInString(h.name) > 100 || strings.ContainsFunc(h.name, unicode.IsControl) {
			errs["name"] = "Enter a name of up to 100 characters."
		}
	}
	if in.Url != nil {
		h.url = strings.TrimSpace(*in.Url)
		if message := s.CheckURL(h.url); message != "" {
			errs["url"] = message
		}
	}
	if in.Events != nil {
		h.events = nil
		for _, e := range *in.Events {
			if kind := string(e); !slices.Contains(events.All, kind) || slices.Contains(h.events, kind) {
				errs["events"] = "Choose known events, each once."
			} else {
				h.events = append(h.events, kind)
			}
		}
		if len(*in.Events) == 0 {
			errs["events"] = "Choose at least one event."
		}
	}
	if in.Jql != nil {
		h.jql = strings.TrimSpace(*in.Jql) // checked in the transaction
	}
	if in.Secret != nil {
		h.secret = *in.Secret
		if n := utf8.RuneCountInString(h.secret); n != 0 && n < 16 || n > 255 || strings.ContainsRune(h.secret, 0) {
			errs["secret"] = "Use 16 to 255 characters."
		}
	}
	if in.Active != nil {
		h.active = *in.Active
	}
	return errs
}

// CheckURL looks at the text only. Where a name leads is checked while connecting.
func (s *Service) CheckURL(text string) string {
	u, err := url.Parse(text)
	if err != nil || len(text) > 2048 || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" ||
		strings.HasSuffix(u.Host, ":") || strings.ContainsFunc(text, unicode.IsControl) {
		return "Enter an address that starts with https://, with at most 2,048 characters."
	}
	if u.User != nil || strings.Contains(text, "#") {
		return "Leave out user name, password and #. A secret can be in the path."
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if u.Scheme == "http" && (len(s.Networks) == 0 || err == nil && !s.Networks.Listed(ip)) {
		return "Use https. Without it, only networks in GIDORA_WEBHOOK_NETWORKS can be reached."
	}
	if err == nil && !s.Networks.Allows(ip) {
		return "This address isn't public, and it isn't in GIDORA_WEBHOOK_NETWORKS."
	}
	return ""
}

func checkQuery(ctx context.Context, tx pgx.Tx, u auth.User, query string) error {
	if query == "" {
		return nil
	}
	problem, err := search.Check(ctx, tx, u, query)
	if err == nil && problem != "" {
		return httpapi.Invalid(map[string]string{"jql": problem})
	}
	return err
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminsOnly
	}
	in, err := httpapi.Read[api.NewWebhook](w, r)
	if err != nil {
		return err
	}
	h := hook{active: true}
	if errs := s.apply(&h, api.WebhookChange{Name: &in.Name, Url: &in.Url, Events: &in.Events, Jql: in.Jql, Secret: in.Secret, Active: in.Active}); len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	ctx := r.Context()
	err = s.administer(ctx, u, func(tx pgx.Tx) error {
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM webhooks WHERE grant_id IS NULL").Scan(&count); err != nil {
			return err
		}
		if count >= most {
			return httpapi.Fail(http.StatusConflict, "There can be at most 50 webhooks. Delete one first.")
		}
		if err := checkQuery(ctx, tx, u, h.jql); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO webhooks (name, url, secret, events, jql, owner, active) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			h.name, h.url, h.secret, h.events, h.jql, u.AccountID, h.active).Scan(&h.id)
	})
	if err != nil {
		return err
	}
	r.SetPathValue("id", strconv.FormatInt(h.id, 10))
	return s.reply(w, r, u, http.StatusCreated)
}

func (s *Service) change(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminsOnly
	}
	in, err := httpapi.Read[api.WebhookChange](w, r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = s.administer(ctx, u, func(tx pgx.Tx) error {
		// It doesn't hold up people who change issues.
		h, err := find(r, tx, u, " FOR NO KEY UPDATE OF w")
		if err != nil {
			return err
		}
		before := h
		if errs := s.apply(&h, in); len(errs) > 0 {
			return httpapi.Invalid(errs)
		}
		if in.Jql != nil || h.active {
			if err := checkQuery(ctx, tx, u, h.jql); err != nil {
				return err
			}
		}
		if in.TakeOver != nil && *in.TakeOver {
			h.owner.AccountID = u.AccountID
		}
		if _, err := tx.Exec(ctx, "UPDATE webhooks SET name = $2, url = $3, secret = $4, events = $5, jql = $6, owner = $7 WHERE id = $1",
			h.id, h.name, h.url, h.secret, h.events, h.jql, h.owner.AccountID); err != nil {
			return err
		}
		switch {
		case before.active && !h.active:
			return stop(ctx, tx, h.id, "", "")
		case !before.active && h.active:
			// Something may have been queued while it was being turned off.
			if _, err := tx.Exec(ctx, "DELETE FROM webhook_events WHERE webhook_id = $1", h.id); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE webhooks SET active = true, stopped = NULL, query_problem = NULL, lost = 0,
				failures = 0, failing_since = NULL, due_at = now(), turn = turn + 1 WHERE id = $1`, h.id)
		case before.url != h.url:
			_, err = tx.Exec(ctx, "UPDATE webhooks SET failures = 0, failing_since = NULL, due_at = now(), turn = turn + 1 WHERE id = $1", h.id)
		}
		return err
	})
	if err != nil {
		return err
	}
	return s.reply(w, r, u, http.StatusOK)
}

// stop turns a webhook off and drops what waits. reason is empty if a person
// did it.
func stop(ctx context.Context, tx pgx.Tx, id int64, reason, queryProblem string) error {
	if reason != "" {
		if err := audit.Record(ctx, tx, "", "system"); err != nil {
			return err
		}
	}
	// Everyone locks a webhook before its events.
	if _, err := tx.Exec(ctx, "SELECT FROM webhooks WHERE id = $1 FOR NO KEY UPDATE", id); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `WITH dropped AS (DELETE FROM webhook_events WHERE webhook_id = $1 RETURNING 1)
		UPDATE webhooks SET active = false, stopped = nullif($2, ''), query_problem = nullif($3, ''), turn = turn + 1,
			lost = lost + (SELECT count(*) FROM dropped) WHERE id = $1`, id, reason, queryProblem)
	return err
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	err := s.administer(r.Context(), u, func(tx pgx.Tx) error {
		h, err := find(r, tx, u, "")
		if err != nil {
			return err
		}
		_, err = tx.Exec(r.Context(), "DELETE FROM webhooks WHERE id = $1", h.id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
