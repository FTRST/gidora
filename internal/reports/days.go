package reports

import (
	"time"

	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/notifications"
)

// MaxDays is a year with some room, so that a report stays fast.
const MaxDays = 400

// Days returns the end of each day from first to last, which are such as 2027-01-31, in the
// time zone of whoever reads the report. Today ends now, and there are no later days. The
// names in errors are those that the parameters of a report should have.
func Days(first, last, timeZone string, now time.Time) ([]time.Time, error) {
	_, moments, err := Period(first, last, timeZone, now)
	if err != nil {
		return nil, err
	}
	return moments[1:], nil
}

// Period is Days with the names of the days, and with the moment when the first one starts
// before all others.
func Period(first, last, timeZone string, now time.Time) (days []string, moments []time.Time, err error) {
	bad := map[string]string{}
	day, err := time.Parse(time.DateOnly, first)
	if err != nil {
		bad["from"] = "Send a day, such as 2027-01-31."
	}
	end, err := time.Parse(time.DateOnly, last)
	if err != nil {
		bad["to"] = "Send a day, such as 2027-01-31."
	}
	zone, known := notifications.Zone(timeZone)
	if !known {
		bad["timeZone"] = "Send a time zone, such as Europe/Berlin."
	}
	switch {
	case len(bad) > 0:
	case end.Before(day):
		bad["to"] = "The last day must not be before the first."
	case !end.Before(day.AddDate(0, 0, MaxDays)):
		bad["to"] = "Choose at most 400 days."
	}
	if len(bad) > 0 {
		return nil, nil, httpapi.Invalid(bad)
	}
	days, moments = []string{}, []time.Time{start(day, zone)}
	for ; !day.After(end) && start(day, zone).Before(now); day = day.AddDate(0, 0, 1) {
		until := start(day.AddDate(0, 0, 1), zone)
		if until.After(now) {
			until = now
		}
		days, moments = append(days, day.Format(time.DateOnly)), append(moments, until)
	}
	return days, moments, nil
}

// start returns when a day starts. In some places clocks skip midnight.
func start(day time.Time, zone *time.Location) time.Time {
	at := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zone)
	if at.Day() != day.Day() {
		_, at = at.ZoneBounds()
	}
	return at
}
