package scheduler

import (
	"context"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

// The reasons a scheduled time is skipped, as the run list shows them.
const (
	Missed  = "the guard was not looking at this time, so it did not start"
	Overlap = "the run this schedule started before is still going, so this one did not start"
	// Paused is a time Pause skipped; it is not run after Unpause.
	Paused = "Pause is in force, so this time was skipped and is not run after Unpause"
)

// Clock is the time the scheduler reads and waits on. A test drives it; the guard gives the system clock.
type Clock interface {
	Now() time.Time
	Sleep(ctx context.Context, d time.Duration) error
}

// Starter is the guard's side: the one checked start, the record of a skip, and whether a run is still going.
type Starter interface {
	Routes() []entries.Route
	StartScheduled(route entries.Route) error
	Skip(route entries.Route, at time.Time, reason string)
	StillGoing(route entries.Route) bool
}

// maxWait bounds a sleep, so a reload that adds a schedule is seen within it.
const maxWait = time.Minute

// Scheduler fires schedule and sync routes at their times, one run or sync per time at most.
type Scheduler struct {
	clock   Clock
	starter Starter
	due     map[string]time.Time
}

// New returns a scheduler; Run drives it.
func New(clock Clock, starter Starter) *Scheduler {
	return &Scheduler{clock: clock, starter: starter, due: map[string]time.Time{}}
}

func keyOf(route entries.Route) string {
	return route.Kind + "\x00" + route.Set + "\x00" + route.Agent + "\x00" + route.Address
}

// Run fires until the context ends. Times before it started are unknown to it.
func (s *Scheduler) Run(ctx context.Context) {
	for {
		wait := s.Tick()
		if s.clock.Sleep(ctx, wait) != nil {
			return
		}
	}
}

// Tick fires every time that has come and says how long until the next one.
func (s *Scheduler) Tick() time.Duration {
	now := s.clock.Now()
	wait := maxWait
	seen := map[string]bool{}
	for _, route := range s.starter.Routes() {
		if route.Schedule == nil {
			continue
		}
		key := keyOf(route)
		seen[key] = true
		next, known := s.due[key]
		if !known {
			next = Next(*route.Schedule, now)
		}
		next = s.fire(route, next, now)
		s.due[key] = next
		wait = min(wait, next.Sub(now))
	}
	for key := range s.due {
		if !seen[key] {
			delete(s.due, key)
		}
	}
	return max(wait, time.Second)
}

// fire handles every time of one route up to now: each but the last was missed; the last starts unless the run of
// the time before is still going. It gives the next time to wait for.
func (s *Scheduler) fire(route entries.Route, next, now time.Time) time.Time {
	var times []time.Time
	for !next.After(now) && !next.IsZero() {
		times = append(times, next)
		next = Next(*route.Schedule, next)
	}
	for i, at := range times {
		switch {
		case i < len(times)-1:
			s.starter.Skip(route, at, Missed)
		case s.starter.StillGoing(route):
			s.starter.Skip(route, at, Overlap)
		default:
			_ = s.starter.StartScheduled(route)
		}
	}
	return next
}
