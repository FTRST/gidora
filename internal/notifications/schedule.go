package notifications

import (
	"slices"
	"time"
	_ "time/tzdata" // not every server has time zones of its own
)

// schedule is when someone wants emails. The times are such as 08:30 in zone.
type schedule struct {
	zone *time.Location
	// daily is empty for emails at once.
	daily string
	// Quiet hours start on days. Without any, from and to are empty.
	from, to string
	days     []time.Weekday
}

// when returns the moment to email about something from the time created. If it
// has passed, the moment is now. last is the time of the last summary, or zero.
func (s schedule) when(created, last, now time.Time) time.Time {
	next := now
	if s.daily != "" {
		next = s.summary(created, last)
	}
	if next.Before(now) {
		next = now
	}
	return s.afterQuiet(next)
}

// summary returns when the summary with something from the time created goes out.
// There is one a day, counted by when it really goes out.
func (s schedule) summary(created, last time.Time) time.Time {
	for day := s.day(created); ; day = day.AddDate(0, 0, 1) {
		at, _ := s.moments(day, s.daily)
		if at.Before(created) {
			continue
		}
		at = s.afterQuiet(at)
		if last.IsZero() || s.day(at).After(s.day(last)) {
			return at
		}
	}
}

// afterQuiet returns t, or the end of the quiet hours that t is in.
func (s schedule) afterQuiet(t time.Time) time.Time {
	for {
		end := s.quietEnd(t)
		if end.IsZero() {
			return t
		}
		// When clocks change, the next quiet hours can start before these end.
		t = end
	}
}

func (s schedule) quietEnd(t time.Time) time.Time {
	if s.from == "" {
		return time.Time{}
	}
	today := s.day(t)
	for _, day := range []time.Time{today, today.AddDate(0, 0, -1)} {
		if !slices.Contains(s.days, day.Weekday()) {
			continue
		}
		start, _ := s.moments(day, s.from)
		if s.to < s.from {
			day = day.AddDate(0, 0, 1)
		}
		// The later one, so that the clock never shows a quiet hour again.
		if _, end := s.moments(day, s.to); !t.Before(start) && t.Before(end) {
			return end
		}
	}
	return time.Time{}
}

// day returns the date in the zone, as midnight in UTC, where all days are equally long.
func (s schedule) day(t time.Time) time.Time {
	y, m, d := t.In(s.zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// moments returns when clocks show a time on a day. That is two moments if
// clocks go back over it, and the moment of the change if they skip it.
func (s schedule) moments(day time.Time, clock string) (first, last time.Time) {
	of, _ := time.Parse("15:04", clock)
	shown := day.Add(time.Duration(of.Hour())*time.Hour + time.Duration(of.Minute())*time.Minute)
	// What clocks were set to a day before and a day after covers every change.
	at := func(near time.Time) time.Time {
		_, offset := near.In(s.zone).Zone()
		return shown.Add(-time.Duration(offset) * time.Second)
	}
	before, after := at(shown.AddDate(0, 0, -1)), at(shown.AddDate(0, 0, 1))
	right := func(t time.Time) bool {
		local := t.In(s.zone)
		return s.day(t).Equal(day) && local.Hour() == shown.Hour() && local.Minute() == shown.Minute()
	}
	switch {
	case right(before) && right(after):
		return before, after
	case right(before):
		return before, before
	case right(after):
		return after, after
	}
	change, _ := before.In(s.zone).ZoneBounds()
	return change, change
}

// NextOn returns the next scheduled time on one of the given weekdays. As
// for daily summaries, only the earlier occurrence of a repeated hour counts.
func NextOn(zone *time.Location, days []time.Weekday, clock string, after time.Time) time.Time {
	s := schedule{zone: zone}
	today := s.day(after)
	for n := range 8 {
		day := today.AddDate(0, 0, n)
		if slices.Contains(days, day.Weekday()) {
			at, _ := s.moments(day, clock)
			if at.After(after) {
				return at
			}
		}
	}
	return time.Time{}
}
