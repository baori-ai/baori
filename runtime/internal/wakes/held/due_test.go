package held_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/heldtable"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/held"
)

func parkAll(t *testing.T, table *heldtable.Table, count int) {
	t.Helper()
	s := held.Scheduler{Store: table, Now: at(noon())}
	for i := range count {
		if err := s.Once(context.Background(), wakes.ForPark(fmt.Sprintf("run%d", i), noon())); err != nil {
			t.Fatal(err)
		}
	}
}

// @obligation SV-96
// @obligation AC-58
func TestAC58TwoTicksForcedTogetherNeverFireOneWakeTwice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "held.db")
	tables := []*heldtable.Table{open(t, path), open(t, path)}
	parkAll(t, tables[0], 60)
	var mu sync.Mutex
	counts := map[string]int{}
	fire := func(_ context.Context, wake wakes.Wake) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		counts[wake.Name]++
		return wakes.OutcomeSwept, nil
	}
	barrier := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, len(tables))
	for i, table := range tables {
		wg.Go(func() {
			<-barrier
			_, errs[i] = held.Ticker{Store: table, Fire: fire, Now: at(noon()), Batch: 7}.Tick(context.Background())
		})
	}
	close(barrier)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	for name, n := range counts {
		if n != 1 {
			t.Fatalf("the wake %s fired %d times", name, n)
		}
	}
	if len(counts) != 60 {
		t.Fatalf("the two ticks fired %d of the 60 due wakes", len(counts))
	}
}

// @obligation AC-56
func TestAC56ATickReadsBoundedBatchesAndLeavesTheRestToTheNextTick(t *testing.T) {
	table := fresh(t)
	parkAll(t, table, 25)
	got := &fired{}
	ticker := held.Ticker{Store: table, Fire: got.fire, Now: at(noon()), Batch: 5, Batches: 3}
	tally, err := ticker.Tick(context.Background())
	if err != nil || tally.Fired != 15 {
		t.Fatalf("one tick fired %d (%v), want three batches of five", tally.Fired, err)
	}
	if tally, _ := ticker.Tick(context.Background()); tally.Fired != 10 {
		t.Fatalf("the next tick fired %d, want the 10 left", tally.Fired)
	}
}

func TestAFailedOneTimeWakeIsHeldAgainARetryLaterUntilItsTriesRunOut(t *testing.T) {
	table := fresh(t)
	parkAll(t, table, 1)
	var log bytes.Buffer
	got := &fired{outcome: wakes.OutcomeFailed, err: errors.New("the store is down")}
	moment := noon()
	ticker := held.Ticker{
		Store: table, Fire: got.fire, Now: func() time.Time { return moment },
		Logger: slog.New(slog.NewTextHandler(&log, nil)),
	}
	for range held.MaxTries + 2 {
		if tally, _ := ticker.Tick(context.Background()); tally.Fired == 1 && tally.Failed != 1 {
			t.Fatalf("a failed fire was not counted: %+v", tally)
		}
		moment = moment.Add(held.DefaultRetry)
	}
	if len(got.wakes) != held.MaxTries || !strings.Contains(log.String(), "held wake dropped") {
		t.Fatalf("a failing wake fired %d times and logged %q, want %d tries then a drop", len(got.wakes),
			log.String(), held.MaxTries)
	}
}

func TestARefusedWakeIsNotHeldAgain(t *testing.T) {
	table := fresh(t)
	parkAll(t, table, 1)
	got := &fired{outcome: wakes.OutcomeRefused, err: errors.New("refused")}
	ticker := held.Ticker{Store: table, Fire: got.fire, Now: at(noon())}
	for range 2 {
		_, _ = ticker.Tick(context.Background())
	}
	if len(got.wakes) != 1 {
		t.Fatalf("a refused wake fired %d times", len(got.wakes))
	}
}

func TestAFailedRepeatingWakeWaitsForItsNextTime(t *testing.T) {
	table := fresh(t)
	daily, cadence := wakes.Daily()
	_ = held.Scheduler{Store: table, Now: at(noon())}.Repeat(context.Background(), daily, cadence)
	got := &fired{outcome: wakes.OutcomeFailed, err: errors.New("down")}
	next := time.Date(2026, 11, 29, 3, 0, 0, 0, time.UTC)
	for _, tick := range []time.Time{next, next.Add(time.Minute), next.Add(24 * time.Hour)} {
		_, _ = held.Ticker{Store: table, Fire: got.fire, Now: at(tick)}.Tick(context.Background())
	}
	if len(got.wakes) != 2 {
		t.Fatalf("a failing daily wake fired %d times over two days, want 2", len(got.wakes))
	}
}

type brokenRestore struct {
	held.Store
}

func (brokenRestore) Restore(context.Context, heldtable.Row) error { return errors.New("gone") }

func TestARestoreThatFailsIsLoggedAndTheTickGoesOn(t *testing.T) {
	table := fresh(t)
	parkAll(t, table, 2)
	var log bytes.Buffer
	got := &fired{outcome: wakes.OutcomeFailed, err: errors.New("down")}
	ticker := held.Ticker{
		Store: brokenRestore{table}, Fire: got.fire, Now: at(noon()), Retry: time.Second,
		Logger: slog.New(slog.NewTextHandler(&log, nil)),
	}
	if tally, err := ticker.Tick(context.Background()); err != nil || tally.Fired != 2 {
		t.Fatalf("the tick gave %+v %v", tally, err)
	}
	if !strings.Contains(log.String(), "held wake not held again") {
		t.Fatalf("a failed restore was not logged: %q", log.String())
	}
}

type stopAfter struct {
	sleeps int
	cancel context.CancelFunc
}

func (c *stopAfter) Now() time.Time { return noon() }

func (c *stopAfter) Sleep(ctx context.Context, _ time.Duration) error {
	c.sleeps++
	if c.sleeps == 2 {
		c.cancel()
	}
	return ctx.Err()
}

func TestTheInProcessLoopTicksEachMinuteUntilItsContextEnds(t *testing.T) {
	table := fresh(t)
	parkAll(t, table, 1)
	got := &fired{}
	ctx, cancel := context.WithCancel(context.Background())
	clock := &stopAfter{cancel: cancel}
	held.Ticker{Store: table, Fire: got.fire, Now: at(noon())}.Loop(ctx, clock, held.Every)
	if clock.sleeps != 2 || len(got.wakes) != 1 {
		t.Fatalf("the loop slept %d times and fired %d wakes, want two ticks and one wake", clock.sleeps,
			len(got.wakes))
	}
}

type brokenClaim struct {
	held.Store
}

func (brokenClaim) Claim(context.Context, time.Time, int, func(heldtable.Row) time.Time) ([]heldtable.Row, error) {
	return nil, heldtable.ErrUnreachable
}

func TestATickThatCannotClaimIsLoggedByTheLoop(t *testing.T) {
	var log bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	ticker := held.Ticker{Store: brokenClaim{}, Now: at(noon()), Logger: slog.New(slog.NewTextHandler(&log, nil))}
	ticker.Loop(ctx, &stopAfter{sleeps: 1, cancel: cancel}, held.Every)
	if !strings.Contains(log.String(), "held wakes tick failed") {
		t.Fatalf("a failed tick was not logged: %q", log.String())
	}
}
