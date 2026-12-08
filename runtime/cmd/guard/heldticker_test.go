package main

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/held"
)

// sleepTold is the guard's clock with each sleep told on slept before it waits, so a test knows a loop finished a
// pass without waiting on the wall clock.
type sleepTold struct {
	*scheduler.ManualClock
	slept chan struct{}
}

func (c sleepTold) Sleep(ctx context.Context, d time.Duration) error {
	c.slept <- struct{}{}
	return c.ManualClock.Sleep(ctx, d)
}

// @obligation AC-63
func TestAC63ADigitalOceanServeFiresItsHeldWakesEachMinuteAndNoOtherInstallDoes(t *testing.T) {
	g := deliveryGuard(t)
	g.options.Wakes, g.recorder = wakesHeld, nil
	s := g.serving()
	opened, e, api, err := start(context.Background(), &s)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }()
	defer e.Close()
	sweep := wakes.Wake{Kind: wakes.KindSweep, Name: wakes.DailyName, At: slotAt(9).Add(-time.Minute)}
	if err := (held.Scheduler{Store: s.held, Now: g.clock.Now}).Once(context.Background(), sweep); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var owner sync.WaitGroup
	elsewhere := s
	elsewhere.env = func(string) string { return keyedwire.TargetAzure }
	startHeldTicker(ctx, &owner, elsewhere, e, api)
	onDigitalOcean := s
	onDigitalOcean.env = func(string) string { return keyedwire.TargetDigitalOcean }
	told := sleepTold{ManualClock: g.clock, slept: make(chan struct{}, 1)}
	onDigitalOcean.clock = told
	startHeldTicker(ctx, &owner, onDigitalOcean, e, api)
	<-told.slept
	cancel()
	owner.Wait()
	if logs := g.logs.String(); strings.Count(logs, `"wake":"sweep-daily"`) != 1 {
		t.Errorf("the serve loop fired %d times: %s", strings.Count(logs, `"wake":"sweep-daily"`), logs)
	}
}

func TestHeldWakesOffADurableStoreAreRefusedNamingTheStoreToDeclare(t *testing.T) {
	if _, _, err := heldOf(context.Background(), serving{}); err == nil ||
		!strings.Contains(err.Error(), "declare a store in config/store.ts") {
		t.Fatalf("held wakes with no store gave %v", err)
	}
}

func TestAWakesModeTheGuardDoesNotKnowOrDevBesideHeldIsRefused(t *testing.T) {
	for _, options := range []serveOptions{{Wakes: "cron"}, {Wakes: wakesHeld, Dev: true}} {
		if err := checkWakes(options); err == nil {
			t.Errorf("the options %+v were taken", options)
		}
	}
}

func TestATickOrAStopOnAStoreThatIsGoneGivesTheErrorBack(t *testing.T) {
	g := deliveryGuard(t)
	g.options.Wakes, g.recorder = wakesHeld, nil
	s := g.serving()
	opened, e, _, err := start(context.Background(), &s)
	if err != nil {
		t.Fatal(err)
	}
	e.Close()
	_ = opened.Close()
	s.holder = "guard_test"
	if err := tickHeld(context.Background(), s, nil); err == nil || !strings.Contains(err.Error(), "guard wake --due") {
		t.Errorf("a tick on a closed store gave %v", err)
	}
	if err := freeLease(s)(context.Background(), "run_1"); err == nil {
		t.Error("a stop on a closed store let go of nothing and said nothing")
	}
}
