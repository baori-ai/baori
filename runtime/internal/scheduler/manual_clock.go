package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// ManualClock is a clock a test moves. Between moves it runs at the system's speed, so waits inside a run still end;
// a move wakes every sleeper at once. Only a guard built with the testclock tag can reach one from outside.
type ManualClock struct {
	mu     sync.Mutex
	offset time.Duration
	moved  chan struct{}
}

// NewManualClock returns a clock standing at a time.
func NewManualClock(at time.Time) *ManualClock {
	return &ManualClock{offset: time.Until(at), moved: make(chan struct{})}
}

// Now reads the clock.
func (c *ManualClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(c.offset)
}

// Set moves the clock and wakes every sleeper.
func (c *ManualClock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.offset = time.Until(at)
	close(c.moved)
	c.moved = make(chan struct{})
}

func (c *ManualClock) state() (time.Time, chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(c.offset), c.moved
}

// Sleep waits until the clock has passed the end of the wait, or the context ends.
func (c *ManualClock) Sleep(ctx context.Context, d time.Duration) error {
	start, _ := c.state()
	end := start.Add(d)
	for {
		now, moved := c.state()
		if !now.Before(end) {
			return nil
		}
		timer := time.NewTimer(end.Sub(now))
		select {
		case <-timer.C:
		case <-moved:
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("the wait was cancelled: %w", ctx.Err())
		}
		timer.Stop()
	}
}
