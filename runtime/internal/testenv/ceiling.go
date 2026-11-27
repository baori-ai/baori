package testenv

import (
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
)

// The states of a run ceiling.
const (
	StateOK      = policyfeed.StateOK
	StateWarning = policyfeed.StateWarning
	StatePaused  = policyfeed.StatePaused
)

// warnAtPercent is the share of the ceiling at which the day warns.
const warnAtPercent = 80

// day is the calendar day of an instant, in UTC: a ceiling and a held message group by it, and midnight is its end.
func day(at time.Time) string {
	return at.UTC().Format(time.DateOnly)
}

// midnightAfter is the next UTC midnight after an instant, when a paused environment runs again.
func midnightAfter(at time.Time) time.Time {
	year, month, date := at.UTC().Date()
	return time.Date(year, month, date+1, 0, 0, 0, 0, time.UTC)
}

// stateOf is the state of a day with runs done under a ceiling: warning from 80 percent, paused once the ceiling is
// reached.
func stateOf(runs, ceiling int) string {
	switch {
	case ceiling > 0 && runs >= ceiling:
		return StatePaused
	case runs*100 >= ceiling*warnAtPercent:
		return StateWarning
	}
	return StateOK
}
