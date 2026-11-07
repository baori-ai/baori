package scheduler_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

func TestAManualClockWakesASleeperOnlyWhenMovedPastTheWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Date(2026, 11, 7, 5, 59, 0, 0, time.UTC)
		clock := scheduler.NewManualClock(start)
		woke := make(chan error, 1)
		go func() { woke <- clock.Sleep(context.Background(), time.Minute) }()
		synctest.Wait()
		clock.Set(start.Add(30 * time.Second))
		synctest.Wait()
		select {
		case err := <-woke:
			t.Fatalf("the sleeper woke before the clock passed the wait: %v", err)
		default:
		}
		clock.Set(start.Add(time.Minute))
		if err := <-woke; err != nil {
			t.Fatal(err)
		}
		if clock.Now().Before(start.Add(time.Minute)) {
			t.Errorf("got %v", clock.Now())
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := clock.Sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
			t.Errorf("got %v, want cancelled", err)
		}
	})
}

func TestAManualClockRunsOnBetweenMoves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Date(2026, 11, 7, 5, 59, 0, 0, time.UTC)
		clock := scheduler.NewManualClock(start)
		if err := clock.Sleep(context.Background(), time.Second); err != nil {
			t.Fatal(err)
		}
		if got := clock.Now().Sub(start); got < time.Second {
			t.Errorf("the clock moved %v, want a second", got)
		}
	})
}
