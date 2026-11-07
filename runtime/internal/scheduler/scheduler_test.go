package scheduler_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

type handClock struct {
	now time.Time
}

func (c *handClock) Now() time.Time { return c.now }

func (c *handClock) Sleep(ctx context.Context, _ time.Duration) error {
	return ctx.Err()
}

type record struct {
	routes  []entries.Route
	started int
	skipped []string
	going   bool
}

func (r *record) Routes() []entries.Route { return r.routes }

func (r *record) StartScheduled(entries.Route) error {
	r.started++
	return nil
}

func (r *record) Skip(_ entries.Route, _ time.Time, reason string) {
	r.skipped = append(r.skipped, reason)
}

func (r *record) StillGoing(entries.Route) bool { return r.going }

func nightly() entries.Route {
	s := schedule("daily", 6, 0, amsterdam)
	return entries.Route{
		Kind: entries.KindSchedule, Address: "daily at 06:00 Europe/Amsterdam", Agent: "nightly-report",
		Schedule: &s,
	}
}

func TestAC6TheClockMovingTo0600StartsExactlyOneRun(t *testing.T) {
	clock := &handClock{now: in(t, amsterdam, "2026-11-07 05:59")}
	rec := &record{routes: []entries.Route{nightly(), {Kind: entries.KindHTTP}}}
	sched := scheduler.New(clock, rec)
	if wait := sched.Tick(); wait != time.Minute || rec.started != 0 {
		t.Fatalf("got wait %v and %d starts at 05:59", wait, rec.started)
	}
	clock.now = in(t, amsterdam, "2026-11-07 06:00")
	sched.Tick()
	sched.Tick()
	if rec.started != 1 {
		t.Errorf("got %d starts, want one", rec.started)
	}
}

func TestFR64AMissedTimeIsSkippedAndAnOverlapIsSkippedWithItsReason(t *testing.T) {
	clock := &handClock{now: in(t, amsterdam, "2026-11-07 05:00")}
	rec := &record{routes: []entries.Route{nightly()}}
	sched := scheduler.New(clock, rec)
	sched.Tick()
	clock.now = in(t, amsterdam, "2026-11-08 07:00")
	sched.Tick()
	if rec.started != 1 || len(rec.skipped) != 1 || rec.skipped[0] != scheduler.Missed {
		t.Errorf("got %d starts and %v, want one start and one missed", rec.started, rec.skipped)
	}
	rec.going = true
	clock.now = in(t, amsterdam, "2026-11-09 06:00")
	sched.Tick()
	if rec.started != 1 || rec.skipped[1] != scheduler.Overlap {
		t.Errorf("got %d starts and %v, want an overlap skip", rec.started, rec.skipped)
	}
}

func TestAC27ARemovedScheduleNoLongerFires(t *testing.T) {
	clock := &handClock{now: in(t, amsterdam, "2026-11-07 05:00")}
	rec := &record{routes: []entries.Route{nightly()}}
	sched := scheduler.New(clock, rec)
	sched.Tick()
	rec.routes = nil
	clock.now = in(t, amsterdam, "2026-11-07 06:00")
	sched.Tick()
	rec.routes = []entries.Route{nightly()}
	sched.Tick()
	if rec.started != 0 {
		t.Errorf("got %d starts, want none: a time before the route came back is unknown", rec.started)
	}
}

func TestRunStopsWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	scheduler.New(&handClock{}, &record{}).Run(ctx)
	if err := (scheduler.SystemClock{}).Sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want cancelled", err)
	}
	if err := (scheduler.SystemClock{}).Sleep(context.Background(), time.Nanosecond); err != nil {
		t.Errorf("got %v", err)
	}
	if (scheduler.SystemClock{}).Now().IsZero() {
		t.Error("the system clock reads zero")
	}
}
