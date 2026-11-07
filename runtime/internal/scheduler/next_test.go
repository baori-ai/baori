package scheduler_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

const (
	amsterdam   = "Europe/Amsterdam"
	utc         = "UTC"
	sixToday    = "2026-11-07 06:00"
	midnight    = "2026-11-07 00:00"
	tenPastFive = "2026-11-07 05:10"
)

func at(hour, minute int) (*int, *int) {
	return &hour, &minute
}

func schedule(cadence string, hour, minute int, zone string) entries.Schedule {
	h, m := at(hour, minute)
	return entries.Schedule{Cadence: cadence, Hour: h, Minute: m, Zone: zone}
}

func every15() entries.Schedule {
	return entries.Schedule{Cadence: "everyMinutes", Every: 15, Zone: utc}
}

func hourlyOn(zone string) entries.Schedule {
	return entries.Schedule{Cadence: "hourly", Zone: zone}
}

func in(t *testing.T, zone, text string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := time.ParseInLocation("2006-01-02 15:04", text, loc)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestEveryVerbFiresOnItsNextTime(t *testing.T) {
	cases := []struct {
		name  string
		s     entries.Schedule
		after string
		want  string
	}{
		{"daily later today", schedule("daily", 6, 0, amsterdam), "2026-11-07 05:59", sixToday},
		{"daily at the time is tomorrow", schedule("daily", 6, 0, amsterdam), sixToday, "2026-11-08 06:00"},
		{"weekdays skip the weekend", schedule("weekdays", 9, 0, amsterdam), "2026-11-06 10:00", "2026-11-09 09:00"},
		{"mondays", schedule("mondays", 7, 30, utc), midnight, "2026-11-09 07:30"},
		{"sundays", schedule("sundays", 7, 30, utc), midnight, "2026-11-08 07:30"},
		{"tuesdays", schedule("tuesdays", 7, 30, utc), midnight, "2026-11-10 07:30"},
		{"wednesdays", schedule("wednesdays", 7, 30, utc), midnight, "2026-11-11 07:30"},
		{"thursdays", schedule("thursdays", 7, 30, utc), midnight, "2026-11-12 07:30"},
		{"fridays", schedule("fridays", 7, 30, utc), midnight, "2026-11-13 07:30"},
		{"saturdays", schedule("saturdays", 7, 30, utc), midnight, "2026-11-07 07:30"},
		{"hourly", hourlyOn(utc), tenPastFive, sixToday},
		{"every 15", every15(), tenPastFive, "2026-11-07 05:15"},
		{"an unknown zone is UTC", hourlyOn("Mars/Base"), tenPastFive, sixToday},
	}
	for _, c := range cases {
		zone := c.s.Zone
		if zone == "Mars/Base" {
			zone = utc
		}
		got := scheduler.Next(c.s, in(t, zone, c.after))
		if want := in(t, zone, c.want); !got.Equal(want) {
			t.Errorf("%s: got %v, want %v", c.name, got, want)
		}
	}
}

func TestAC18MonthlyOnLastDayFiresOnTheTrueLastDayOnly(t *testing.T) {
	s := schedule("monthlyOnLastDay", 6, 0, utc)
	cases := []struct{ after, want string }{
		{"2027-02-01 00:00", "2027-02-28 06:00"},
		{"2028-02-28 07:00", "2028-02-29 06:00"},
		{"2026-04-01 00:00", "2026-04-30 06:00"},
		{"2026-04-30 06:00", "2026-05-31 06:00"},
	}
	for _, c := range cases {
		if got := scheduler.Next(s, in(t, utc, c.after)); !got.Equal(in(t, utc, c.want)) {
			t.Errorf("after %s: got %v, want %s", c.after, got, c.want)
		}
	}
}

func TestAC17BothDaylightSavingNightsFireOnce(t *testing.T) {
	s := schedule("daily", 2, 30, amsterdam)
	spring := scheduler.Next(s, in(t, amsterdam, "2026-03-29 00:00"))
	if want := in(t, amsterdam, "2026-03-29 03:30"); !spring.Equal(want) {
		t.Errorf("spring: got %v, want %v", spring, want)
	}
	autumn := scheduler.Next(s, in(t, amsterdam, "2026-10-25 00:00"))
	first := time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC)
	if !autumn.Equal(first) {
		t.Errorf("autumn: got %v, want the first 02:30, %v", autumn, first)
	}
	if again := scheduler.Next(s, autumn); !again.Equal(in(t, amsterdam, "2026-10-26 02:30")) {
		t.Errorf("autumn fired twice: next is %v", again)
	}
}

func TestANeverMatchingCadenceGivesTheZeroTime(t *testing.T) {
	if got := scheduler.Next(entries.Schedule{Cadence: "never", Zone: utc}, time.Unix(0, 0)); !got.IsZero() {
		t.Errorf("got %v, want zero", got)
	}
}
