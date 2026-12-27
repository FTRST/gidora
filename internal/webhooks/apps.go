package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
	"github.com/occupysaas/gidora/internal/search"
)

const appPath = "/rest/api/3/webhook"

// AppRoutes adds the operations for delegated access after Routes.
func (s *Service) AppRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+appPath, s.auth.RequireProgram(s.appList))
	mux.HandleFunc("POST "+appPath, s.auth.RequireProgram(s.register))
	mux.HandleFunc("DELETE "+appPath, s.auth.RequireProgram(s.updateApps))
	mux.HandleFunc("PUT "+appPath+"/refresh", s.auth.RequireProgram(s.updateApps))
	mux.HandleFunc("GET "+appPath+"/failed", s.auth.RequireProgram(s.failedApps))
}

// Serialize the program limit and check the grant again after reading the request.
func (s *Service) appWrite(ctx context.Context, u auth.User, change func(pgx.Tx, []string, time.Time) error) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		var redirects []string
		var expiry time.Time
		// Take the owner's foreign key lock before the program, as consent does.
		_, err := tx.Exec(ctx, "SELECT FROM users WHERE account_id=$1 FOR KEY SHARE", u.AccountID)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, "SELECT redirects FROM oauth_apps WHERE id=$1 FOR UPDATE", u.Program).Scan(&redirects)
		if err == nil {
			err = tx.QueryRow(ctx, `SELECT clock_timestamp()+interval '720 hours' FROM oauth_grants g
				JOIN webhook_grants a ON a.id = g.id
				WHERE g.id = $1 AND a.client = $2 AND a.account_id = $3 FOR SHARE OF g`, u.GrantID, u.Program, u.AccountID).Scan(&expiry)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.Fail(403, "The program no longer has access.")
		}
		if err != nil {
			return err
		}
		return change(tx, redirects, expiry)
	})
}

func (s *Service) register(w http.ResponseWriter, r *http.Request, u auth.User) error {
	// Decode each entry separately so a bad one does not reject its neighbours.
	type batch struct {
		Url      string            `json:"url"`
		Webhooks []json.RawMessage `json:"webhooks"`
	}
	in, err := httpapi.Read[batch](w, r)
	if err != nil {
		return err
	}
	if len(in.Webhooks) < 1 || len(in.Webhooks) > 100 {
		return httpapi.Invalid(map[string]string{"webhooks": "Send 1 to 100 webhooks."})
	}
	ctx := r.Context()
	results := make([]api.RegisteredWebhook, len(in.Webhooks))
	err = s.appWrite(ctx, u, func(tx pgx.Tx, redirects []string, expiry time.Time) error {
		if !auth.WebhookOrigin(in.Url, redirects) || s.CheckURL(in.Url) != "" {
			return httpapi.Invalid(map[string]string{"url": "Use HTTPS on the host and port of a registered HTTPS return address."})
		}
		var total, own int
		var different bool
		if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE l.grant_id = $2),
			coalesce(bool_or(w.url <> $3) FILTER (WHERE l.grant_id = $2), false)
			FROM live_app_webhooks l JOIN webhooks w USING(id) WHERE l.client = $1`, u.Program, u.GrantID, in.Url).Scan(&total, &own, &different); err != nil {
			return err
		}
		if different {
			return httpapi.Invalid(map[string]string{"url": "Use the same address for all webhooks of this grant."})
		}
		_, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		mac := hmac.New(sha256.New, []byte(token))
		mac.Write([]byte("gidora-webhook-v1\n" + in.Url))
		key := hex.EncodeToString(mac.Sum(nil))
		for n, raw := range in.Webhooks {
			var d struct {
				api.WebhookDetails
				Query *string `json:"jqlFilter"`
			}
			problem := ""
			switch {
			case json.Unmarshal(raw, &d) != nil || d.Query == nil:
				problem = "Send events and a jqlFilter string. Use an empty string to match all issues."
			case own >= 5:
				problem = "This grant already has five webhooks."
			case total >= 100:
				problem = "This program already has 100 webhooks."
			default:
				d.JqlFilter = *d.Query
				problem = validateHook(d.WebhookDetails)
				if problem == "" && d.JqlFilter != "" {
					message, err := search.Check(ctx, tx, outsider(u.AccountID), d.JqlFilter)
					if err != nil {
						return err
					}
					problem = message
				}
			}
			if problem != "" {
				results[n].Errors = &[]string{problem}
				continue
			}
			var id int64
			err := tx.QueryRow(ctx, `INSERT INTO webhooks (name, url, secret, events, jql, owner, grant_id, expires_at, field_ids, property_keys)
				VALUES ('OAuth', $1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
				in.Url, key, d.Events, d.JqlFilter, u.AccountID, u.GrantID, expiry, d.FieldIdsFilter, d.IssuePropertyKeysFilter).Scan(&id)
			if err != nil {
				return err
			}
			results[n].CreatedWebhookId = &id
			own++
			total++
		}
		return nil
	})
	if err == nil {
		httpapi.JSON(w, 200, api.ContainerForRegisteredWebhooks{WebhookRegistrationResult: &results})
	}
	return err
}

func validateHook(d api.WebhookDetails) string {
	if len(d.Events) == 0 {
		return "Choose at least one event."
	}
	property := false
	for n, e := range d.Events {
		if slices.Contains(d.Events[:n], e) {
			return "Choose each event once."
		}
		switch string(e) {
		case events.IssueCreated, events.IssueUpdated, events.IssueDeleted, events.CommentCreated, events.CommentUpdated, events.CommentDeleted,
			events.SprintCreated, events.SprintUpdated, events.SprintClosed, events.SprintStarted, events.SprintDeleted:
		case events.PropertySet, events.PropertyDeleted:
			property = true
		default:
			return "Choose supported issue, comment, issue property or sprint events."
		}
	}
	if d.IssuePropertyKeysFilter != nil && !property {
		return "Choose an issue property event to filter property keys."
	}
	for _, filter := range []*[]string{d.FieldIdsFilter, d.IssuePropertyKeysFilter} {
		if filter == nil {
			continue
		}
		if len(*filter) == 0 || len(*filter) > 100 {
			return "Use 1 to 100 entries per filter."
		}
		for _, v := range *filter {
			if strings.TrimSpace(v) == "" || utf8.RuneCountInString(v) > 255 || strings.ContainsFunc(v, unicode.IsControl) {
				return "Use field IDs and property keys of 1 to 255 characters without control characters."
			}
		}
	}
	if len(d.JqlFilter) > 4096 || strings.ContainsRune(d.JqlFilter, 0) {
		return "Use up to 4096 bytes of JQL without zero characters."
	}
	q, err := jql.Parse(d.JqlFilter)
	if err != nil {
		return err.Error()
	}
	if len(q.OrderBy) > 0 || !allowedClause(q.Where) {
		return "Use =, !=, IN or NOT IN with literal values for project, key, type, status, priority, assignee, reporter or parent. Combine with AND or OR."
	}
	return ""
}

func allowedClause(e *jql.Expr) bool {
	if e == nil {
		return true
	}
	switch e.Op {
	case jql.And, jql.Or:
		return allowedClause(e.Left) && allowedClause(e.Right)
	case jql.Equal, jql.NotEqual, jql.In, jql.NotIn:
	default:
		return false
	}
	for _, v := range e.Values {
		if v.Kind != jql.Literal && v.Kind != jql.Number {
			return false
		}
	}
	switch e.Field {
	case "project", "key", "type", "status", "priority", "assignee", "reporter", "parent":
		return true
	}
	return false
}

func (s *Service) updateApps(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.ContainerForWebhookIDs](w, r)
	if err != nil {
		return err
	}
	ids := in.WebhookIds
	if len(ids) < 1 || len(ids) > 100 || slices.Min(ids) <= 0 {
		return httpapi.Invalid(map[string]string{"webhookIds": "Send 1 to 100 positive IDs."})
	}
	ctx := r.Context()
	var out api.WebhooksExpirationDate
	err = s.appWrite(ctx, u, func(tx pgx.Tx, _ []string, expiry time.Time) error {
		if r.Method == "DELETE" {
			_, err := tx.Exec(ctx, "DELETE FROM webhooks WHERE grant_id=$1 AND id=ANY($2)", u.GrantID, ids)
			return err
		}
		out.ExpirationDate = new(expiry.UnixMilli())
		_, err := tx.Exec(ctx, `UPDATE webhooks SET expires_at=$3 WHERE grant_id=$1 AND id=ANY($2)
			AND active AND expires_at > clock_timestamp()`, u.GrantID, ids, expiry)
		return err
	})
	if err != nil {
		return err
	}
	if r.Method == "DELETE" {
		w.WriteHeader(202)
	} else {
		httpapi.JSON(w, 200, out)
	}
	return nil
}

func (s *Service) appList(w http.ResponseWriter, r *http.Request, u auth.User) error {
	start, size, err := httpapi.Page(r.URL.Query(), 100, 100)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT w.id,url,events,jql,expires_at,field_ids,property_keys
		FROM webhooks w JOIN live_app_webhooks l USING(id) WHERE l.grant_id = $1 ORDER BY w.id`, u.GrantID)
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (h api.Webhook, err error) {
		var expiry time.Time
		err = row.Scan(&h.Id, &h.Url, &h.Events, &h.JqlFilter, &expiry, &h.FieldIdsFilter, &h.IssuePropertyKeysFilter)
		h.ExpirationDate = new(expiry.UnixMilli())
		return
	})
	if err != nil {
		return err
	}
	shown := httpapi.Slice(all, start, size)
	total := int64(len(all))
	self, next, last := httpapi.PageLinks(r, s.auth.Origin(r), start, size, len(shown), total)
	httpapi.JSON(w, 200, api.PageBeanWebhook{StartAt: &start, MaxResults: &size, Values: &shown, Total: &total, IsLast: last, Self: self, NextPage: next})
	return nil
}

func (s *Service) failedApps(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	_, size, err := httpapi.Page(q, 100, 100)
	if err != nil {
		return err
	}
	var after int64
	if q.Has("after") {
		after, err = strconv.ParseInt(q.Get("after"), 10, 64)
	}
	if err != nil || after < 0 || size == 0 {
		return httpapi.Fail(400, "Use a nonnegative after and a positive maxResults.")
	}
	ctx := r.Context()
	rows, err := s.DB.Query(ctx, `SELECT w.id, w.owner, w.url, w.jql, w.field_ids, d.identifier::text, d.kind, d.actor, d.happened_at,
			coalesce(d.issue_id, 0), coalesce(d.sprint_id, 0), coalesce(d.project_id, 0), coalesce(d.change_id, 0), coalesce(d.comment_id, 0),
			coalesce(d.property_key, ''), d.tried_at
		FROM webhook_deliveries d JOIN webhooks w ON w.id = d.webhook_id JOIN live_app_webhooks l ON l.id = w.id
		WHERE l.grant_id = $1 AND (d.status IS NULL OR d.status NOT BETWEEN 200 AND 299)
			AND d.tried_at > now() - interval '168 hours' AND floor(extract(epoch FROM d.tried_at)*1000)::bigint > $2
		ORDER BY d.tried_at, d.id`, u.GrantID, after)
	if err != nil {
		return err
	}
	type failure struct {
		job
		tried time.Time
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (j failure, err error) {
		j.app = true
		err = row.Scan(&j.webhook, &j.owner, &j.url, &j.jql, &j.fields, &j.identifier, &j.kind, &j.actor, &j.happened, &j.issue, &j.sprint, &j.project, &j.change, &j.comment, &j.property, &j.tried)
		return
	})
	if err != nil {
		return err
	}
	out := api.FailedWebhooks{MaxResults: size, Values: []api.FailedWebhook{}}
	for _, f := range all {
		at := f.tried.UnixMilli()
		if len(out.Values) >= int(size) && at != after {
			break
		}
		data, err := s.body(ctx, f.job)
		var broken queryError
		if errors.Is(err, errNothing) || errors.As(err, &broken) {
			continue
		}
		if err != nil {
			return err
		}
		out.Values = append(out.Values, api.FailedWebhook{Id: f.identifier, FailureTime: at, Url: f.url, Body: new(string(data))})
		after = at
	}
	if len(out.Values) >= int(size) {
		out.Next = new(fmt.Sprintf("%s%s/failed?after=%d&maxResults=%d", s.auth.Origin(r), appPath, after, size))
	}
	httpapi.JSON(w, 200, out)
	return nil
}
