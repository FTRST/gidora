package notifications

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// settings are the columns of users, as u, that say when someone gets emails.
type settings struct {
	Zone            string
	Daily, From, To *string
	Days            []int32
}

const scheduleColumns = "u.time_zone, u.email_daily, u.quiet_from, u.quiet_to, u.quiet_days"

func (s *settings) fields() []any { return []any{&s.Zone, &s.Daily, &s.From, &s.To, &s.Days} }

func (s settings) schedule() schedule {
	var out schedule
	var err error
	if out.zone, err = time.LoadLocation(s.Zone); err != nil {
		out.zone = time.UTC // an older Gidora may not know it
	}
	if s.Daily != nil {
		out.daily = *s.Daily
	}
	if s.From != nil && s.To != nil {
		out.from, out.to = *s.From, *s.To
		for _, day := range s.Days {
			out.days = append(out.days, time.Weekday(day))
		}
	}
	return out
}

func (s service) scheduleRoutes(mux *http.ServeMux) {
	const path = "/rest/gidora/1/email-schedule"
	mux.HandleFunc("GET "+path, s.Require(s.getSchedule))
	mux.HandleFunc("PUT "+path, s.Require(s.setSchedule))
}

func dayName(day time.Weekday) string { return strings.ToLower(day.String()) }

func (s service) getSchedule(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var in settings
	if err := s.DB.QueryRow(r.Context(), "SELECT "+scheduleColumns+" FROM users u WHERE u.account_id = $1", u.AccountID).Scan(in.fields()...); err != nil {
		return err
	}
	out := api.EmailSchedule{TimeZone: in.Zone, Daily: in.Daily}
	if in.From != nil && in.To != nil {
		out.Quiet = &api.QuietHours{From: *in.From, To: *in.To}
		for _, day := range in.Days {
			out.Quiet.Days = append(out.Quiet.Days, api.QuietHoursDays(dayName(time.Weekday(day))))
		}
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

var (
	halfHour = regexp.MustCompile(`^([01][0-9]|2[0-3]):[03]0$`)
	// Leaves out what servers have beside the IANA names, such as Local and posix/UTC.
	zoneName = regexp.MustCompile(`^[A-Z][A-Za-z0-9_+-]*(/[A-Za-z0-9_+-]+)*$`)
)

// Zone returns the time zone with this IANA name, and whether there is one.
func Zone(name string) (*time.Location, bool) {
	zone, err := time.LoadLocation(name)
	return zone, err == nil && zoneName.MatchString(name) && name != "Local"
}

// setSchedule replaces everything. What is left out is turned off.
func (s service) setSchedule(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.EmailSchedule](w, r)
	if err != nil {
		return err
	}
	const wrongTime = "Send a full or half hour, such as 08:30."
	bad := map[string]string{}
	if _, known := Zone(in.TimeZone); !known {
		bad["timeZone"] = "Send a time zone, such as Europe/Berlin."
	}
	if in.Daily != nil && !halfHour.MatchString(*in.Daily) {
		bad["daily"] = wrongTime
	}
	next := settings{Zone: in.TimeZone, Daily: in.Daily, Days: []int32{}}
	if q := in.Quiet; q != nil {
		next.From, next.To = &q.From, &q.To
		for day := time.Sunday; day <= time.Saturday; day++ {
			if slices.Contains(q.Days, api.QuietHoursDays(dayName(day))) {
				next.Days = append(next.Days, int32(day))
			}
		}
		switch {
		case !halfHour.MatchString(q.From) || !halfHour.MatchString(q.To):
			bad["quiet"] = wrongTime
		case q.From == q.To:
			bad["quiet"] = "Send an end that differs from the start."
		case len(next.Days) == 0 || len(next.Days) != len(q.Days):
			bad["quiet"] = "Send each day once, such as monday, and at least one."
		}
	}
	if len(bad) > 0 {
		return httpapi.Invalid(bad)
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `UPDATE users SET time_zone = $2, email_daily = $3, quiet_from = $4, quiet_to = $5, quiet_days = $6
			WHERE account_id = $1`, u.AccountID, next.Zone, next.Daily, next.From, next.To, next.Days); err != nil {
			return err
		}
		return RecheckMail(r.Context(), tx, u.AccountID)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// RecheckMail lets the sender reconsider held mail after a schedule or time zone change.
func RecheckMail(ctx context.Context, tx pgx.Tx, account string) error {
	_, err := tx.Exec(ctx, `UPDATE notifications SET email_at = least(email_at, now() + interval '1 minute')
			WHERE recipient = $1 AND email_at IS NOT NULL AND email_held_until IS NOT NULL`, account)
	return err
}
