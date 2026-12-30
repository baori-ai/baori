package driver_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

// stillClock stands still until a test moves it, so what it measures never depends on how busy the machine is.
type stillClock struct {
	mu     sync.Mutex
	at     time.Time
	moved  chan struct{}
	asleep int
}

func newStillClock(at time.Time) *stillClock { return &stillClock{at: at, moved: make(chan struct{})} }

func (c *stillClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

// Set moves the clock and lets each sleeper look at it again.
func (c *stillClock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = at
	close(c.moved)
	c.moved = make(chan struct{})
}

// Sleep waits until the clock was moved to the end of the wait or past it, or the context ends.
func (c *stillClock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	end := c.at.Add(d)
	c.asleep++
	defer func() { c.asleep-- }()
	for c.at.Before(end) {
		if err := c.untilMoved(ctx, c.moved); err != nil {
			return err
		}
	}
	return nil
}

func (c *stillClock) untilMoved(ctx context.Context, moved <-chan struct{}) error {
	c.mu.Unlock()
	defer c.mu.Lock()
	select {
	case <-moved:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("the wait was cancelled: %w", ctx.Err())
	}
}

// sleeping waits until exactly so many waits stand on the clock, so a move is never too early for one of them.
func (c *stillClock) sleeping(t *testing.T, count int) {
	t.Helper()
	eventually(t, fmt.Sprintf("%d waits on the clock", count), func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.asleep == count
	})
}
