package streamtest

import (
	"context"
	"sync"
	"time"
)

// Clock is a clock a test moves by hand: Sleep returns only once Advance has moved the time past its end.
type Clock struct {
	mu       sync.Mutex
	now      time.Time
	sleepers map[chan struct{}]time.Time
}

// NewClock returns a clock standing at start.
func NewClock(start time.Time) *Clock {
	return &Clock{now: start, sleepers: map[chan struct{}]time.Time{}}
}

// Now is the time the test has moved the clock to.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Sleep waits until the clock is moved past d from now, or the context ends.
func (c *Clock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	woken := make(chan struct{})
	c.sleepers[woken] = c.now.Add(d)
	c.mu.Unlock()
	select {
	case <-woken:
		return nil
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.sleepers, woken)
		c.mu.Unlock()
		return ctx.Err()
	}
}

// Sleeping is how many sleepers wait on the clock.
func (c *Clock) Sleeping() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.sleepers)
}

// Advance moves the clock on and wakes every sleeper whose end it passed.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	for woken, end := range c.sleepers {
		if !end.After(c.now) {
			delete(c.sleepers, woken)
			close(woken)
		}
	}
}
