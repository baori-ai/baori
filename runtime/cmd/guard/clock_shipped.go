//go:build !testclock

package main

import (
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// guardClock is the system clock: a shipped guard reads nothing else.
func guardClock() scheduler.Clock {
	return scheduler.SystemClock{}
}

// withTestRoutes adds nothing: a shipped guard has no way to set its clock from outside.
func withTestRoutes(_ scheduler.Clock, api http.Handler) http.Handler {
	return api
}
