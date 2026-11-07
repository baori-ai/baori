//go:build !testclock

package main

import "github.com/baori-ai/baori/runtime/internal/scheduler"

// guardClock is the system clock: a shipped guard reads nothing else.
func guardClock() scheduler.Clock {
	return scheduler.SystemClock{}
}
