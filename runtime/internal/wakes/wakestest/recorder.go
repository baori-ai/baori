// Package wakestest holds a Scheduler for tests that keeps what it was asked to arm, repeat and cancel, and can fail
// every call.
package wakestest

import (
	"context"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// The verbs a call is recorded under.
const (
	VerbOnce   = "once"
	VerbRepeat = "repeat"
	VerbCancel = "cancel"
)

// Call is one request the recorder was given.
type Call struct {
	Verb    string
	Wake    wakes.Wake
	Cadence entries.Schedule
}

// Recorder keeps every call, and answers each with the error FailWith set, or nil.
type Recorder struct {
	mu    sync.Mutex
	calls []Call
	fail  func(Call) error
}

// FailWith makes every later call answer what the function gives for it; nil arms every call again.
func (r *Recorder) FailWith(fail func(Call) error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fail = fail
}

func (r *Recorder) record(call Call) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, call)
	if r.fail == nil {
		return nil
	}
	return r.fail(call)
}

// Once records a one-time wake.
func (r *Recorder) Once(_ context.Context, wake wakes.Wake) error {
	return r.record(Call{Verb: VerbOnce, Wake: wake})
}

// Repeat records a repeating wake.
func (r *Recorder) Repeat(_ context.Context, wake wakes.Wake, cadence entries.Schedule) error {
	return r.record(Call{Verb: VerbRepeat, Wake: wake, Cadence: cadence})
}

// Cancel records a cancel.
func (r *Recorder) Cancel(_ context.Context, wake wakes.Wake) error {
	return r.record(Call{Verb: VerbCancel, Wake: wake})
}

// Calls gives every call so far.
func (r *Recorder) Calls() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Call(nil), r.calls...)
}

// Of gives the calls of one verb so far.
func (r *Recorder) Of(verb string) []Call {
	found := []Call{}
	for _, call := range r.Calls() {
		if call.Verb == verb {
			found = append(found, call)
		}
	}
	return found
}
