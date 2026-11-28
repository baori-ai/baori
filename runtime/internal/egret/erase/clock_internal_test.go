package erase

import (
	"context"
	"testing"
	"time"
)

// TestTheRouteClockNeverSleeps: the limiter's clock answers at once.
func TestTheRouteClockNeverSleeps(t *testing.T) {
	if err := (clock{now: time.Now}).Sleep(context.Background(), time.Hour); err != nil {
		t.Fatal(err)
	}
}
