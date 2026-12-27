package reports

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/occupysaas/gidora/internal/httpapi"
)

func TestDays(t *testing.T) {
	now := time.Date(2027, 6, 15, 10, 30, 0, 0, time.UTC)
	for _, tc := range []struct{ first, last, zone, want string }{
		{"2027-01-30", "2027-02-01", "UTC", "2027-01-31T00:00:00Z 2027-02-01T00:00:00Z 2027-02-02T00:00:00Z"},
		// Clocks change on the 28th.
		{"2027-03-27", "2027-03-28", "Europe/Berlin", "2027-03-27T23:00:00Z 2027-03-28T22:00:00Z"},
		// The 4th began at one o'clock.
		{"2018-11-03", "2018-11-04", "America/Sao_Paulo", "2018-11-04T03:00:00Z 2018-11-05T02:00:00Z"},
		{"2027-06-14", "2027-06-20", "UTC", "2027-06-15T00:00:00Z 2027-06-15T10:30:00Z"},
		{"2027-06-16", "2027-06-20", "UTC", ""},
		// There it is the 16th already.
		{"2027-06-16", "2027-06-16", "Pacific/Kiritimati", "2027-06-15T10:30:00Z"},
	} {
		ends, err := Days(tc.first, tc.last, tc.zone, now)
		if err != nil {
			t.Fatal(tc, err)
		}
		var got []string
		for _, end := range ends {
			got = append(got, end.UTC().Format(time.RFC3339))
		}
		if strings.Join(got, " ") != tc.want {
			t.Errorf("%v: %v", tc, got)
		}
	}
	if ends, err := Days("2026-01-01", "2027-02-04", "UTC", now); err != nil || len(ends) != MaxDays {
		t.Errorf("the most days: %d, %v", len(ends), err)
	}
	for _, tc := range []struct{ first, last, zone, wrong string }{
		{"", "x", "", "from,timeZone,to"}, {"2027-02-30", "2027-03-01", "UTC", "from"}, {"2027-01-02", "2027-01-01", "UTC", "to"},
		{"2026-01-01", "2027-02-05", "UTC", "to"}, {"0001-01-01", "9999-12-31", "UTC", "to"},
		{"2027-01-01", "2027-01-01", "Local", "timeZone"}, {"2027-01-01", "2027-01-01", "../UTC", "timeZone"},
	} {
		_, err := Days(tc.first, tc.last, tc.zone, now)
		var bad *httpapi.Error
		if !errors.As(err, &bad) {
			t.Fatal(tc, err)
		}
		if got := strings.Join(slices.Sorted(maps.Keys(bad.Fields)), ","); got != tc.wrong {
			t.Errorf("%v: %s", tc, got)
		}
	}
}

func TestPeriod(t *testing.T) {
	now := time.Date(2027, 6, 15, 10, 30, 0, 0, time.UTC)
	for _, tc := range []struct{ first, last, days, moments string }{
		{"2027-06-14", "2027-06-20", "2027-06-14 2027-06-15", "2027-06-13T22:00:00Z 2027-06-14T22:00:00Z 2027-06-15T10:30:00Z"},
		{"2027-06-16", "2027-06-20", "", "2027-06-15T22:00:00Z"},
	} {
		days, moments, err := Period(tc.first, tc.last, "Europe/Berlin", now)
		if err != nil {
			t.Fatal(tc, err)
		}
		var got []string
		for _, moment := range moments {
			got = append(got, moment.UTC().Format(time.RFC3339))
		}
		if strings.Join(days, " ") != tc.days || strings.Join(got, " ") != tc.moments {
			t.Errorf("%v: %v, %v", tc, days, got)
		}
	}
}
