package grant

import (
	"context"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// Failure is the result of a step an error ended at an attempt.
func Failure(err error, attempt int) store.StepResult {
	return store.StepResult{
		Status: events.StatusFailed, Attempt: attempt, Error: err.Error(), Untrusted: StatedUntrusted(err),
		Unreachable: errors.Is(err, wire.ErrUnreachable), CutOff: errors.Is(err, context.Canceled),
	}
}

// Interrupted is a failure a retry would have had another go at, had a cancel not ended the wait for it. The error is
// the step's own, and the cancel is why it stands.
func Interrupted(err, waited error, attempt int) store.StepResult {
	res := Failure(err, attempt)
	res.CutOff = res.CutOff || errors.Is(waited, context.Canceled)
	return res
}

// HeldOnFakes asks the sign-ins of a guard on fakes, nil for none, whether a connector tool step may call the worker
// for the run's person. A refusal is the guard's own stated failure, never retried, so the step fails at attempt 1 and
// the worker sees nothing.
func HeldOnFakes(signIns seams.SignIns, s *plan.Step, actor events.Actor) error {
	if signIns == nil || !IsConnector(s) {
		return nil
	}
	tenant, person := connector.ActorOf(connector.WithActor(context.Background(), actor))
	if person == "" {
		return nil
	}
	if err := signIns.Held(s.Connection, tenant, person); err != nil {
		return &Stated{Message: err.Error(), Refused: true}
	}
	return nil
}
