// Package entrywait lets a caller of a way in wait for the run it started: with Prefer: wait=<seconds>, the answer
// holds until the run finishes or the wait runs out, whichever comes first. The wait listens for the run's own signal
// on the events hub and reads the run's status card once per signal, and the run database only when the card is gone
// or says the run finished; it never polls. Waiting callers are limited in number, and a
// caller past the limit is answered at once, as if it had not asked.
package entrywait

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The bounds of a wait: the cap when the guard is told none, the most an operator may raise it to, and how many
// callers may wait at once when the guard is told no limit.
const (
	DefaultCap   = 30 * time.Second
	Ceiling      = 60 * time.Second
	DefaultLimit = 32
)

// Clock is the time a wait runs out by.
type Clock interface {
	Sleep(ctx context.Context, d time.Duration) error
}

// Options wires a waiter: the cap and the limit, zero for their defaults, the clock, the hub the runs signal on, how
// a run is read, and how its status card on the front desk is read, nil for none.
type Options struct {
	Cap    time.Duration
	Limit  int
	Clock  Clock
	Hub    *events.Hub
	Load   func(runID string) (store.Run, error)
	Status func(runID string) (string, bool)
}

// Waiter holds callers until their run finishes.
type Waiter struct {
	options Options
	mu      sync.Mutex
	waiting int
}

// New returns a waiter, its cap held to the ceiling.
func New(options Options) *Waiter {
	if options.Cap <= 0 {
		options.Cap = DefaultCap
	}
	options.Cap = min(options.Cap, Ceiling)
	if options.Limit <= 0 {
		options.Limit = DefaultLimit
	}
	return &Waiter{options: options}
}

// Cap is the longest a caller waits.
func (w *Waiter) Cap() time.Duration {
	return w.options.Cap
}

// Asked reads how long a request asks to wait from its Prefer header, held to the cap; a larger ask is clamped, never
// refused. It says false when the request does not ask.
func (w *Waiter) Asked(r *http.Request) (time.Duration, bool) {
	for _, header := range r.Header.Values("Prefer") {
		for preference := range strings.SplitSeq(header, ",") {
			name, value, found := strings.Cut(strings.TrimSpace(preference), "=")
			if !found || !strings.EqualFold(strings.TrimSpace(name), "wait") {
				continue
			}
			seconds, err := strconv.Atoi(strings.Trim(strings.TrimSpace(value), `"`))
			if err != nil || seconds <= 0 {
				return 0, false
			}
			return min(time.Duration(seconds)*time.Second, w.options.Cap), true
		}
	}
	return 0, false
}

// Wait holds the caller until the run finishes, for at most the given time, and gives the finished run. It says false
// at once when as many callers wait as the limit allows, when the wait runs out, or when the caller goes away.
func (w *Waiter) Wait(ctx context.Context, runID string, most time.Duration) (store.Run, bool) {
	if !w.take() {
		return store.Run{}, false
	}
	defer w.give()
	signal, leave := w.options.Hub.Subscribe(runID)
	defer leave()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	expired := make(chan struct{})
	go func() {
		_ = w.options.Clock.Sleep(ctx, most)
		close(expired)
	}()
	for {
		if run, err := w.read(runID); err == nil && Finished(run.Status) {
			return run, true
		}
		select {
		case <-signal:
		case <-expired:
			return store.Run{}, false
		}
	}
}

// read reads the run from the run database unless its live status card says it is still going, so a signal while the
// run goes on costs no run database read. A finished status, a missing or expired card, is confirmed against the run
// database, which wins.
func (w *Waiter) read(runID string) (store.Run, error) {
	if w.options.Status != nil {
		if status, found := w.options.Status(runID); found && !Finished(status) {
			return store.Run{ID: runID, Status: status}, nil
		}
	}
	return w.options.Load(runID)
}

func (w *Waiter) take() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.waiting >= w.options.Limit {
		return false
	}
	w.waiting++
	return true
}

func (w *Waiter) give() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.waiting--
}

// Finished says a run has ended and will not go on.
func Finished(status string) bool {
	return status == store.RunCompleted || status == store.RunStopped || status == store.RunFailed ||
		status == store.RunSkipped
}

// Answer is what a caller that waited is told: the run, how it ended and, when it completed, its output, which the
// guard checked against the agent's output schema before it kept it.
func Answer(run store.Run) map[string]any {
	answer := map[string]any{"runId": run.ID, "status": run.Status}
	if run.Status == store.RunCompleted && run.Result != nil {
		answer["output"] = run.Result
	}
	return answer
}
