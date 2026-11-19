//go:build !testclock

// Package clock gives the guard its clock: the system clock when shipped, one tests move when built for them.
package clock

import (
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// Guard is the system clock: a shipped guard reads nothing else.
func Guard() scheduler.Clock {
	return scheduler.SystemClock{}
}

// WithTestRoutes adds nothing: a shipped guard has no way to set its clock from outside.
func WithTestRoutes(_ scheduler.Clock, api http.Handler) http.Handler {
	return api
}
