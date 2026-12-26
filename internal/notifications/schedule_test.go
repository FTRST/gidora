package notifications

import (
	"testing"
	"time"
)

var everyDay = []time.Weekday{0, 1, 2, 3, 4, 5, 6}

func TestSchedule(t *testing.T) {
	t.Parallel()
	night := func(s schedule) schedule {
		s.from, s.to, s.days = "22:00", "07:00", everyDay
		return s
	}
	// 2027-01-04 is a Monday. Berlin changes on 2027-03-28 and 2027-10-31 at 01:00 UTC.
	for _, test := range []struct {
		name, zone         string
		schedule           schedule
		created, last, now string
		want               string
	}{
		{"at once", "UTC", schedule{}, "2027-01-04T10:00", "", "2027-01-04T10:01", "2027-01-04T10:01"},
		{"daily, today", "Europe/Berlin", schedule{daily: "08:00"}, "2027-01-04T06:00", "", "2027-01-04T06:01", "2027-01-04T07:00"},
		{"daily, tomorrow", "Europe/Berlin", schedule{daily: "08:00"}, "2027-01-04T07:01", "", "2027-01-04T07:02", "2027-01-05T07:00"},
		{"far east", "Pacific/Kiritimati", schedule{daily: "08:00"}, "2027-01-04T17:00", "", "2027-01-04T17:01", "2027-01-04T18:00"},
		{"far west", "Pacific/Pago_Pago", schedule{daily: "20:30"}, "2027-01-04T10:00", "", "2027-01-04T10:01", "2027-01-05T07:30"},
		{"half an hour off", "Asia/Kolkata", schedule{daily: "08:00"}, "2027-01-04T01:00", "", "2027-01-04T01:01", "2027-01-04T02:30"},
		{"late", "UTC", schedule{daily: "08:00"}, "2027-01-04T06:00", "", "2027-01-04T09:30", "2027-01-04T09:30"},
		{"one a day", "UTC", schedule{daily: "10:00"}, "2027-01-04T08:30", "2027-01-04T08:00", "2027-01-04T08:31", "2027-01-05T10:00"},
		{"the day before", "UTC", schedule{daily: "10:00"}, "2027-01-04T08:30", "2027-01-03T10:00", "2027-01-04T08:31", "2027-01-04T10:00"},

		{"quiet evening", "UTC", night(schedule{}), "2027-01-04T22:00", "", "2027-01-04T22:01", "2027-01-05T07:00"},
		{"quiet morning", "UTC", night(schedule{}), "2027-01-04T06:00", "", "2027-01-04T06:59", "2027-01-04T07:00"},
		{"the end is not quiet", "UTC", night(schedule{}), "2027-01-04T06:00", "", "2027-01-04T07:00", "2027-01-04T07:00"},
		{"same day", "UTC", schedule{from: "12:00", to: "13:30", days: everyDay}, "2027-01-04T12:00", "", "2027-01-04T12:30", "2027-01-04T13:30"},
		{"another day", "UTC", schedule{from: "12:00", to: "13:30", days: []time.Weekday{time.Tuesday}}, "2027-01-04T12:00", "", "2027-01-04T12:30", "2027-01-04T12:30"},
		{"after a quiet day began", "UTC", schedule{from: "22:00", to: "07:00", days: []time.Weekday{time.Monday}}, "2027-01-05T01:00", "", "2027-01-05T01:01", "2027-01-05T07:00"},
		{"before a quiet day", "UTC", schedule{from: "22:00", to: "07:00", days: []time.Weekday{time.Monday}}, "2027-01-04T01:00", "", "2027-01-04T01:01", "2027-01-04T01:01"},
		{"daily while quiet", "UTC", night(schedule{daily: "06:00"}), "2027-01-04T12:00", "2027-01-04T07:00", "2027-01-04T12:01", "2027-01-05T07:00"},
		{"daily before midnight while quiet", "UTC", night(schedule{daily: "23:00"}), "2027-01-05T08:00", "2027-01-05T07:00", "2027-01-05T08:01", "2027-01-06T07:00"},
		{"late and quiet", "UTC", night(schedule{daily: "20:00"}), "2027-01-04T12:00", "", "2027-01-04T23:00", "2027-01-05T07:00"},

		{"daily in the skipped hour", "Europe/Berlin", schedule{daily: "02:30"}, "2027-03-27T12:00", "2027-03-27T01:30", "2027-03-27T12:01", "2027-03-28T01:00"},
		{"daily after the skipped hour", "Europe/Berlin", schedule{daily: "02:30"}, "2027-03-28T01:00", "2027-03-28T01:00", "2027-03-28T01:01", "2027-03-29T00:30"},
		{"daily in the repeated hour", "Europe/Berlin", schedule{daily: "02:30"}, "2027-10-30T12:00", "2027-10-30T00:30", "2027-10-30T12:01", "2027-10-31T00:30"},
		{"daily between both", "Europe/Berlin", schedule{daily: "02:30"}, "2027-10-31T00:45", "2027-10-31T00:30", "2027-10-31T00:46", "2027-11-01T01:30"},
		{"quiet until the skipped hour", "Europe/Berlin", schedule{from: "22:00", to: "02:30", days: everyDay}, "2027-03-27T23:00", "", "2027-03-27T23:01", "2027-03-28T01:00"},
		{"quiet until the second of both", "Europe/Berlin", schedule{from: "22:00", to: "02:30", days: everyDay}, "2027-10-31T00:35", "", "2027-10-31T00:36", "2027-10-31T01:30"},
		{"quiet hours that meet", "Europe/Berlin", schedule{from: "02:30", to: "02:00", days: everyDay}, "2027-10-30T12:00", "", "2027-10-30T12:01", "2027-11-01T01:00"},
		{"midnight is skipped", "America/Santiago", schedule{daily: "00:00"}, "2027-09-04T12:00", "", "2027-09-04T12:01", "2027-09-05T04:00"},
	} {
		zone, err := time.LoadLocation(test.zone)
		if err != nil {
			t.Fatal(err)
		}
		at := func(text string) time.Time {
			if text == "" {
				return time.Time{}
			}
			out, err := time.Parse("2006-01-02T15:04", text)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		test.schedule.zone = zone
		if got := test.schedule.when(at(test.created), at(test.last), at(test.now)); !got.Equal(at(test.want)) {
			t.Errorf("%s: %s, want %s", test.name, got.UTC().Format("2006-01-02T15:04"), test.want)
		}
	}
}
