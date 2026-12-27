package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

func administration(mux *http.ServeMux, accounts *auth.Service, attachments bool) {
	mux.HandleFunc("GET /rest/api/3/configuration", accounts.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		httpapi.JSON(w, 200, api.Configuration{
			AttachmentsEnabled: &attachments, IssueLinkingEnabled: new(true), SubTasksEnabled: new(true), TimeTrackingEnabled: new(true),
			UnassignedIssuesAllowed: new(true), VotingEnabled: new(true), WatchingEnabled: new(true),
			TimeTrackingConfiguration: &api.TimeTrackingConfiguration{WorkingHoursPerDay: 8, WorkingDaysPerWeek: 5, DefaultUnit: "minute", TimeFormat: "pretty"},
		})
		return nil
	}))
	const banner = "/rest/api/3/announcementBanner"
	const settings = "/rest/gidora/1/server-settings"
	mux.HandleFunc("GET /rest/gidora/1/announcement", httpapi.Handle(func(w http.ResponseWriter, r *http.Request) error {
		signedIn, err := accounts.SignedIn(r)
		if err != nil {
			return err
		}
		var b api.AnnouncementBannerConfiguration
		err = accounts.DB.QueryRow(r.Context(), `SELECT message,revision::text,dismissible,enabled,visibility FROM server_settings
 WHERE enabled AND message<>'' AND (visibility='public' OR $1)`, signedIn).Scan(&b.Message, &b.HashId, &b.IsDismissible, &b.IsEnabled, &b.Visibility)
		if errors.Is(err, pgx.ErrNoRows) {
			w.WriteHeader(204)
			return nil
		}
		if err != nil {
			return err
		}
		httpapi.JSON(w, 200, b)
		return nil
	}))
	for _, pattern := range []string{"GET " + banner, "PUT " + banner, "GET " + settings, "PUT " + settings, "GET /rest/api/3/auditing/record"} {
		mux.HandleFunc(pattern, accounts.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			if !u.Administrator {
				return httpapi.Fail(403, "Only server administrators can use these settings and history.")
			}
			if r.URL.Path == "/rest/api/3/auditing/record" {
				return auditRecords(w, r, accounts, u)
			}
			if r.Method == "PUT" {
				return saveSettings(w, r, accounts, u, r.URL.Path == banner)
			}
			var b api.AnnouncementBannerConfiguration
			out := api.ServerSettings{Banner: &b, TimeZone: new("UTC")}
			err := accounts.DB.QueryRow(r.Context(), "SELECT days,message,revision::text,dismissible,enabled,visibility FROM server_settings").Scan(&out.Days, &b.Message, &b.HashId, &b.IsDismissible, &b.IsEnabled, &b.Visibility)
			if err != nil {
				return err
			}
			if r.URL.Path == banner {
				httpapi.JSON(w, 200, b)
			} else {
				httpapi.JSON(w, 200, out)
			}
			return nil
		}))
	}
}

func saveSettings(w http.ResponseWriter, r *http.Request, accounts *auth.Service, u auth.User, bannerOnly bool) error {
	var days *int
	var b api.AnnouncementBannerConfigurationUpdate
	if bannerOnly {
		in, err := httpapi.Read[api.AnnouncementBannerConfigurationUpdate](w, r)
		if err != nil {
			return err
		}
		b = in
	} else {
		in, err := httpapi.Read[api.ServerSettings](w, r)
		if err != nil {
			return err
		}
		if in.Days < 30 || in.Days > 3650 {
			return httpapi.Invalid(map[string]string{"days": "Enter 30 to 3650 days."})
		}
		days = &in.Days
		if v := in.Banner; v != nil {
			b = api.AnnouncementBannerConfigurationUpdate{Message: v.Message, Visibility: (*string)(v.Visibility), IsEnabled: v.IsEnabled, IsDismissible: v.IsDismissible}
		}
	}
	if b.Visibility != nil && *b.Visibility != "private" && *b.Visibility != "public" {
		return httpapi.Invalid(map[string]string{"visibility": "Use private or public."})
	}
	if b.Message != nil && (strings.ContainsRune(*b.Message, 0) || utf8.RuneCountInString(*b.Message) > 500) {
		return httpapi.Invalid(map[string]string{"message": "Use at most 500 characters without a zero character."})
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, accounts.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		var empty bool
		err := tx.QueryRow(ctx, `UPDATE server_settings SET days=coalesce($1,days),
 revision=CASE WHEN message<>$2 THEN gen_random_uuid() ELSE revision END,
 message=coalesce($2,message),visibility=coalesce($3,visibility),
 enabled=coalesce($4,enabled),dismissible=coalesce($5,dismissible)
 WHERE EXISTS (SELECT FROM users WHERE account_id=$6 AND active AND administrator)
 RETURNING enabled AND trim(message)=''`, days, b.Message, b.Visibility, b.IsEnabled, b.IsDismissible, u.AccountID).Scan(&empty)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.Fail(403, "Only administrators can change settings.")
		}
		if empty {
			return httpapi.Invalid(map[string]string{"message": "Enter an announcement."})
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func auditRecords(w http.ResponseWriter, r *http.Request, accounts *auth.Service, u auth.User) error {
	q := r.URL.Query()
	offset, limit := int32(0), int32(1000)
	for key, target := range map[string]*int32{"offset": &offset, "limit": &limit} {
		if q.Has(key) {
			n, err := strconv.ParseInt(q.Get(key), 10, 32)
			if err != nil || n < 0 || key == "limit" && (n < 1 || n > 1000) {
				return httpapi.Invalid(map[string]string{key: "Use a non-negative offset and a limit of 1 to 1000."})
			}
			*target = int32(n)
		}
	}
	var from, to *time.Time
	for key, target := range map[string]**time.Time{"from": &from, "to": &to} {
		if text := q.Get(key); text != "" {
			date, err := time.Parse(time.DateOnly, text)
			if err != nil {
				return httpapi.Invalid(map[string]string{key: "Use YYYY-MM-DD."})
			}
			if key == "to" {
				date = date.AddDate(0, 0, 1)
			}
			*target = &date
		}
	}
	if from != nil && to != nil && !from.Before(*to) {
		return httpapi.Invalid(map[string]string{"to": "Choose the same day or a later one."})
	}
	const match = ` FROM audit_entries WHERE EXISTS (SELECT FROM users WHERE account_id=$1 AND active AND administrator)
 AND ($2::timestamptz IS NULL OR created >= $2) AND ($3::timestamptz IS NULL OR created < $3)
 AND ($4='' OR category=$4) AND ($5='' OR actor=$5 OR lower(actor_name)=lower($5))
 AND ($6='' OR words @@ plainto_tsquery('simple',$6))`
	args := []any{u.AccountID, from, to, q.Get("category"), q.Get("actor"), strings.TrimSpace(q.Get("filter"))}
	var total int64
	var records []api.AuditRecordBean
	ctx := r.Context()
	err := pgx.BeginTxFunc(ctx, accounts.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT count(*)"+match, args...).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id,created,actor,actor_name,origin,category,action,object_type,object_id,object_name,project_id::text,changes`+match+
			" ORDER BY created DESC,id DESC LIMIT $7 OFFSET $8", append(args, limit, offset)...)
		if err != nil {
			return err
		}
		records, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.AuditRecordBean, error) {
			var item api.AssociatedItemBean
			entry := api.AuditRecordBean{ObjectItem: &item}
			err := row.Scan(&entry.Id, &entry.Created, &entry.AuthorKey, &entry.Description, &entry.EventSource, &entry.Category, &entry.Summary, &item.TypeName, &item.Id, &item.Name, &item.ParentId, &entry.ChangedValues)
			if entry.Created != nil {
				entry.Created = new(entry.Created.UTC())
			}
			return entry, err
		})
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, api.AuditRecords{Records: &records, Total: &total, Offset: &offset, Limit: &limit})
	return nil
}
