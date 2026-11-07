//go:build testclock

package main

import (
	"time"

	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// guardClock is a clock POST /api/clock moves, in a guard built for tests.
func guardClock() scheduler.Clock {
	return scheduler.NewManualClock(time.Now())
}
