package eventbridge_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
)

// fires reads a six-field cron() as EventBridge Scheduler does, on a wall-clock time in its zone.
func fires(expression string, local time.Time) bool {
	fields := strings.Fields(strings.TrimSuffix(strings.TrimPrefix(expression, "cron("), ")"))
	return number(fields[0], local.Minute()) && number(fields[1], local.Hour()) && onMonthDay(fields[2], local) &&
		onWeekday(fields[4], local) && fields[3] == "*" && fields[5] == "*"
}

func onMonthDay(field string, local time.Time) bool {
	return field == "?" || field == "*" || (field == "L" && local.AddDate(0, 0, 1).Day() == 1)
}

func onWeekday(field string, local time.Time) bool {
	weekday := []string{"SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT"}[local.Weekday()]
	return field == "?" || field == weekday || (field == "MON-FRI" && weekday != "SAT" && weekday != "SUN")
}

func number(field string, value int) bool {
	if field == "*" {
		return true
	}
	if every, found := strings.CutPrefix(field, "0/"); found {
		n, _ := strconv.Atoi(every)
		return value%n == 0
	}
	n, err := strconv.Atoi(field)
	return err == nil && n == value
}

// firstTimes walks each minute from a start and gives the first times the expression fires in its zone.
func firstTimes(expression, zone string, from time.Time, count int) []time.Time {
	loc, _ := time.LoadLocation(zone)
	found := []time.Time{}
	limit, at := from.AddDate(0, 7, 0), from.Truncate(time.Minute).Add(time.Minute)
	for ; len(found) < count && at.Before(limit); at = at.Add(time.Minute) {
		if fires(expression, at.In(loc)) {
			found = append(found, at.UTC())
		}
	}
	return found
}

func nextTimes(cadence entries.Schedule, from time.Time, count int) []time.Time {
	found := []time.Time{}
	for at := from; len(found) < count; {
		at = scheduler.Next(cadence, at)
		found = append(found, at.UTC())
	}
	return found
}

const (
	amsterdam = "Europe/Amsterdam"
	newYork   = "America/New_York"
	kolkata   = "Asia/Kolkata"
	everyHour = "cron(0 * * * ? *)"
	hourly    = "hourly"
)

type cadenceCase struct {
	name    string
	cadence entries.Schedule
	want    string
	zone    string
}

func daily(cadence string, hour, minute int, zone string) entries.Schedule {
	return entries.Schedule{Cadence: cadence, Hour: &hour, Minute: &minute, Zone: zone}
}

func minutes(every int, zone string) entries.Schedule {
	return entries.Schedule{Cadence: "everyMinutes", Every: every, Zone: zone}
}

func TestAC94EachCadenceIsTheCronAndZoneThatFireAsSchedulerNextDoes(t *testing.T) {
	autumn := time.Date(2026, 10, 22, 0, 0, 0, 0, time.UTC)
	cases := []cadenceCase{
		{"daily across the change", daily("daily", 9, 0, amsterdam), "cron(0 9 * * ? *)", amsterdam},
		{"weekdays across the change", daily("weekdays", 9, 30, newYork), "cron(30 9 ? * MON-FRI *)", newYork},
		{"mondays", daily("mondays", 8, 0, "Europe/London"), "cron(0 8 ? * MON *)", "Europe/London"},
		{"saturdays", daily("saturdays", 7, 15, utc), "cron(15 7 ? * SAT *)", utc},
		{"the last day of the month", daily("monthlyOnLastDay", 18, 0, amsterdam), "cron(0 18 L * ? *)", amsterdam},
		{"hourly in a half-hour zone", entries.Schedule{Cadence: hourly, Zone: kolkata}, everyHour, kolkata},
		{"every 15 minutes", minutes(15, utc), "cron(0/15 * * * ? *)", utc},
		{"every 7 minutes", minutes(7, amsterdam), "cron(0/7 * * * ? *)", amsterdam},
		{"every minute of none", minutes(0, utc), everyHour, utc},
		{"a zone the guard cannot load", daily("daily", 6, 0, "Mars/Olympus"), "cron(0 6 * * ? *)", utc},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expression, zone, err := eventbridge.Expression(tc.cadence)
			if err != nil || expression != tc.want || zone != tc.zone {
				t.Fatalf("got %s in %s (%v), want %s in %s", expression, zone, err, tc.want, tc.zone)
			}
			got, want := firstTimes(expression, zone, autumn, 6), nextTimes(tc.cadence, autumn, 6)
			if !slices.Equal(got, want) {
				t.Errorf("the cron fires at %v, scheduler.Next at %v", got, want)
			}
		})
	}
}

func TestAnUnknownCadenceIsRefusedAndArmsNothing(t *testing.T) {
	if _, _, err := eventbridge.Expression(entries.Schedule{Cadence: "fortnightly", Zone: utc}); err == nil {
		t.Error("an unknown cadence got an expression")
	}
	f := newFake(t)
	client, _ := driver(t, f)
	if err := client.Repeat(context.Background(), routeWake(), entries.Schedule{Cadence: "fortnightly"}); err == nil ||
		len(f.requests()) != 0 {
		t.Errorf("got %v after %d requests", err, len(f.requests()))
	}
}
