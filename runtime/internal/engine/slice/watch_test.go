package slice

import (
	"context"
	"testing"
	"time"
)

// stepClock is a clock whose time moves by each sleep, or that never wakes when asleep is set.
type stepClock struct {
	now    time.Time
	asleep bool
}

func (c *stepClock) Now() time.Time { return c.now }

func (c *stepClock) Sleep(ctx context.Context, d time.Duration) error {
	if c.asleep {
		<-ctx.Done()
		return ctx.Err()
	}
	c.now = c.now.Add(d)
	return nil
}

func TestAC13AWatchTellsTheTimeLeftOnceNearTheCeilingAndNothingWhenEndedFirst(t *testing.T) {
	start := startOf()
	w := Window{From: start, Until: start.Add(100 * time.Second)}
	told := []time.Duration{}
	stop := w.Watch(&stepClock{now: start}, func(left time.Duration) { told = append(told, left) })
	stop()
	if len(told) != 1 || told[0] != 20*time.Second {
		t.Fatalf("told %v, want 20s once", told)
	}
	quiet := w.Watch(&stepClock{now: start, asleep: true}, func(left time.Duration) { told = append(told, left) })
	quiet()
	if len(told) != 1 {
		t.Fatalf("a watch ended before the near point told %v", told)
	}
}
