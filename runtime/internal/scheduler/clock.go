package scheduler

import (
	"context"
	"fmt"
	"time"
)

// SystemClock is the clock a shipped guard gives the scheduler: the system's time and real waits.
type SystemClock struct{}

// Now reads the system clock.
func (SystemClock) Now() time.Time {
	return time.Now()
}

// Sleep waits for a duration or for the context to end.
func (SystemClock) Sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("the wait was cancelled: %w", ctx.Err())
	}
}
