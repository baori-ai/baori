// Package slowtool is how the engine runs a slow tool: its call carries a minted ticket, a parked answer turns the step
// into a wait on that ticket, and the first answer posted to it is checked, kept and delivered through the engine's
// waiting-step delivery, in this guard process or any later one.
package slowtool

import (
	"context"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// DefaultDeadline is how long a ticket stays open when the plan names no deadline.
const DefaultDeadline = time.Hour

// Minter gives the ticket address of a ref on the customer's front door.
type Minter interface {
	Mint(ref tickets.Ref) string
}

// Executor is the worker call a slow tool's body runs through.
type Executor interface {
	Execute(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error)
}

// Call is one slow step being run: what its ticket answers, and whether its body parked.
type Call struct {
	mint     Minter
	runID    string
	path     string
	deadline time.Time
	attempt  int
	parked   bool
}

type key struct{}

// WithTicket marks the context of a slow step's run, whose ticket stays open for the deadline given from now.
func WithTicket(ctx context.Context, mint Minter, runID, path string, now time.Time, open time.Duration) (
	context.Context, *Call,
) {
	if open <= 0 {
		open = DefaultDeadline
	}
	call := &Call{mint: mint, runID: runID, path: path, deadline: now.Add(open).Truncate(time.Second)}
	return context.WithValue(ctx, key{}, call), call
}

// Execute runs a body. On a slow step's call it carries the ticket, and a parked answer shows as the parked marker.
func Execute(ctx context.Context, worker Executor, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	call, slow := ctx.Value(key{}).(*Call)
	if slow && call.mint != nil {
		ref := tickets.Ref{RunID: call.runID, Path: call.path, Attempt: req.Attempt, Deadline: call.deadline}
		req.Ticket = &wire.Ticket{URL: call.mint.Mint(ref), Deadline: call.deadline}
	}
	answer, err := worker.Execute(ctx, req)
	if err == nil && slow && answer.Parked {
		call.parked, call.attempt = true, req.Attempt
		answer.Output = Marker(call.runID, call.path, call.deadline)
	}
	return answer, err
}

// Ticket is the ticket a slow step's call left open, and nil when its body did not park or the step is not slow.
func Ticket(ctx context.Context) *store.KeptTicket {
	call, slow := ctx.Value(key{}).(*Call)
	if !slow || !call.parked {
		return nil
	}
	return &store.KeptTicket{Attempt: call.attempt, Deadline: call.deadline}
}

// Return puts a kept ticket back on a slow step's call, so the step waits on that ticket until its own deadline.
func Return(ctx context.Context, kept *store.KeptTicket) {
	if call, slow := ctx.Value(key{}).(*Call); slow && kept != nil {
		call.parked, call.attempt, call.deadline = true, kept.Attempt, kept.Deadline
	}
}

// Marker is what a parked call shows as its tool result, and its waiting step keeps: the run, the step and the
// ticket's deadline, so run history shows when it passed, never the ticket address or token.
func Marker(runID, path string, deadline time.Time) map[string]any {
	return map[string]any{"parked": true, "runId": runID, "step": path, "deadline": deadline.UTC().Format(time.RFC3339)}
}

// Event names the wait of one attempt of one step; a delivery names its run, so it is unique per run.
func Event(path string, attempt int) string {
	return eventPrefix + path + "#" + strconv.Itoa(attempt)
}

// Park turns the result of a call whose body parked into a wait on its ticket, marked untrusted, since what comes is
// an outside service's word, keeping the parked marker with the ticket's deadline (FR-19). Any other result stays as
// it was.
func (c *Call) Park(res store.StepResult) store.StepResult {
	if !c.parked || res.Status != events.StatusDone {
		return res
	}
	waiting := res
	waiting.Status = events.StatusWaiting
	waiting.Awaiting = Event(c.path, c.attempt)
	waiting.Output = Marker(c.runID, c.path, c.deadline)
	waiting.Untrusted = true
	return waiting
}
