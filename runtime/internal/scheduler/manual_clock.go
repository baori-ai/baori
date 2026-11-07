package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// ManualClock is a clock only a test moves. Sleep waits until the clock is set past the end of the wait. Only a guard
// built with the testclock tag can reach one from outside.
type ManualClock struct {
	mu    sync.Mutex
	now   time.Time
	moved chan struct{}
}

// NewManualClock returns a clock standing at a time.
func NewManualClock(at time.Time) *ManualClock {
	return &ManualClock{now: at, moved: make(chan struct{})}
}

// Now reads the clock.
func (c *ManualClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Set moves the clock and wakes every sleeper.
func (c *ManualClock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = at
	close(c.moved)
	c.moved = make(chan struct{})
}

func (c *ManualClock) state() (time.Time, chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now, c.moved
}

// Sleep waits until the clock has moved past the wait, or the context ends.
func (c *ManualClock) Sleep(ctx context.Context, d time.Duration) error {
	start, _ := c.state()
	for {
		now, moved := c.state()
		if !now.Before(start.Add(d)) {
			return nil
		}
		select {
		case <-moved:
		case <-ctx.Done():
			return fmt.Errorf("the wait was cancelled: %w", ctx.Err())
		}
	}
}
