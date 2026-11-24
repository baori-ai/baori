package lambdart

import (
	"context"
	"encoding/json"
	"time"
)

// WakeFunc hands a scheduler wake's payload to the guard's wake handler, with the time the invocation has left. The
// bootstrap runs the guard's own wake command; lambdart keeps no wake logic of its own.
type WakeFunc func(ctx context.Context, payload []byte, timeLeft time.Duration) error

// The kinds of wake the wakes driver writes (wakes.KindSweep and wakes.KindRoute), and the keys of its payload.
const (
	wakeSweep = "sweep"
	wakeRoute = "route"
)

// handled is the answer to a wake the guard handled.
const handled = `{"wake":"handled"}`

// wake says whether the event is a scheduler wake in the shape the wakes driver writes (wakes.Payload, through
// eventbridge.Input): only the keys kind, name, at and step, with kind sweep or route and a name and a time. An HTTP or
// WebSocket event carries version or requestContext, so a body that looks like a wake is never read as one.
func (next invoked) wake() bool {
	for key := range next.keys {
		if key != "kind" && key != "name" && key != "at" && key != "step" {
			return false
		}
	}
	var payload struct {
		Kind string `json:"kind"`
		Name string `json:"name"`
		At   string `json:"at"`
	}
	if json.Unmarshal(next.raw, &payload) != nil {
		return false
	}
	return (payload.Kind == wakeSweep || payload.Kind == wakeRoute) && payload.Name != "" && payload.At != ""
}

// runWake hands the wake to the Wake seam with the time left before the invocation's deadline, less the margin, and
// answers {"wake":"handled"}; a seam that fails, or none, is reported on the Runtime API's error path as
// Baori.WakeFailed, so the scheduler's retry policy delivers the wake again.
func (l Loop) runWake(ctx context.Context, next invoked) error {
	if l.Wake == nil {
		return l.fail(ctx, next.id, errWakeFailed)
	}
	var left time.Duration
	if !next.deadline.IsZero() {
		left = max(next.deadline.Add(-l.margin()).Sub(l.now()), time.Millisecond)
	}
	bounded, cancel := l.bounded(ctx, next)
	defer cancel()
	if err := l.Wake(bounded, next.raw, left); err != nil {
		l.logf("lambdart: the wake of invocation %s was not handled", next.id)
		return l.fail(ctx, next.id, errWakeFailed)
	}
	return l.post(ctx, next.id, "/response", jsonType, []byte(handled), nil)
}
