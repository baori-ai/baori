// Package scheduler fires the schedule routes of entries.json from a clock it is given, through the guard's one checked
// start. The scheduler reads only that clock. The package also holds the two clocks a guard gives it: SystemClock, the
// system's time and real waits, and ManualClock, which a test moves and which runs at the system's speed between moves.
package scheduler

import (
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

const searchDays = 400

func weekdayOf(cadence string) (time.Weekday, bool) {
	days := []string{"sundays", "mondays", "tuesdays", "wednesdays", "thursdays", "fridays", "saturdays"}
	for i, day := range days {
		if day == cadence {
			return time.Weekday(i), true
		}
	}
	return time.Sunday, false
}

func onDay(cadence string, day time.Time) bool {
	switch cadence {
	case "daily":
		return true
	case "weekdays":
		return day.Weekday() != time.Saturday && day.Weekday() != time.Sunday
	case "monthlyOnLastDay":
		return day.AddDate(0, 0, 1).Day() == 1
	}
	want, named := weekdayOf(cadence)
	return named && day.Weekday() == want
}

// wall is a wall-clock time in a zone at its first occurrence. A time a daylight-saving gap skips lands just after
// the gap, as time.Date normalizes it; a time a repeated hour holds twice is its first.
func wall(day time.Time, hour, minute int, loc *time.Location) time.Time {
	at := time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, loc)
	earlier := at.Add(-time.Hour).In(loc)
	if earlier.Hour() == hour && earlier.Minute() == minute && earlier.Day() == day.Day() {
		return earlier
	}
	return at
}

// Next is the first time the schedule fires strictly after a moment. A zone the guard cannot load reads as UTC.
func Next(s entries.Schedule, after time.Time) time.Time {
	loc, err := time.LoadLocation(s.Zone)
	if err != nil {
		loc = time.UTC
	}
	if s.Cadence == "hourly" || s.Cadence == "everyMinutes" {
		return nextMinute(s, after, loc)
	}
	hour, minute := 0, 0
	if s.Hour != nil {
		hour = *s.Hour
	}
	if s.Minute != nil {
		minute = *s.Minute
	}
	local := after.In(loc)
	day := time.Date(local.Year(), local.Month(), local.Day(), 12, 0, 0, 0, loc)
	for range searchDays {
		if onDay(s.Cadence, day) {
			if at := wall(day, hour, minute, loc); at.After(after) {
				return at
			}
		}
		day = day.AddDate(0, 0, 1)
	}
	return time.Time{}
}

func nextMinute(s entries.Schedule, after time.Time, loc *time.Location) time.Time {
	every := 60
	if s.Cadence == "everyMinutes" && s.Every > 0 {
		every = s.Every
	}
	at := after.Truncate(time.Minute).Add(time.Minute)
	for at.In(loc).Minute()%every != 0 {
		at = at.Add(time.Minute)
	}
	return at
}
