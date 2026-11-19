package callback

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/engine/checkback"
	"github.com/baori-ai/baori/runtime/internal/engine/modelcall"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// ErrNoBackground says a saved response cannot be reached: its connection is gone or has no background mode.
var ErrNoBackground = errors.New("the model connection has no background mode")

// Payload is a finished background call as its step takes it: how it ended, its output, and what it cost, priced.
type Payload struct {
	Outcome string       `json:"outcome"`
	Output  any          `json:"output,omitempty"`
	Reason  string       `json:"reason,omitempty"`
	Cost    *events.Cost `json:"cost,omitempty"`
}

// ErrNotSaved refuses a fetched response that no parked step saved under the connection it came in on.
var ErrNotSaved = errors.New("no step waiting on a callback saved this response under this connection")

// Provider is the guard's model connections as callback steps reach them, and the run database's step reads that
// find the step that saved a response.
type Provider struct {
	Models *modelcall.Models
	// Steps reads one step of a run by its path; nil finds none, so every delivery is refused.
	Steps interface {
		Step(runID, path string) (store.StepResult, error)
	}
}

// Found is one fetched response: the payload once finished, the step its metadata names, and whether it finished.
type Found struct {
	Payload  map[string]any
	Ref      tickets.Ref
	Finished bool
}

// Fetch reads a background response by its id through its connection and prices it under the model it named.
func (p Provider) Fetch(ctx context.Context, connection, id string) (Found, error) {
	if p.Models == nil {
		return Found{}, ErrNoBackground
	}
	background, has := models.BackgroundOf(p.Models.Callers[connection])
	if !has {
		return Found{}, fmt.Errorf("%w: %s", ErrNoBackground, connection)
	}
	answer, metadata := background.Fetch(ctx, id)
	if answer.Outcome == models.OutcomePending {
		return Found{}, nil
	}
	if answer.Outcome == models.OutcomeTransient || answer.Outcome == models.OutcomeTimeout {
		return Found{}, fmt.Errorf("fetching the background response %s: %s", id, answer.Reason)
	}
	attempt, _ := strconv.Atoi(metadata[keyAttempt])
	found := Found{Ref: tickets.Ref{RunID: metadata[keyRun], Path: metadata[keyStep], Attempt: attempt}, Finished: true}
	payload := Payload{Outcome: answer.Outcome, Output: answer.Output, Reason: answer.Reason}
	if entry, ok := p.entry(metadata[keyModel]); ok {
		payload.Cost = entry.Priced(answer)
	}
	found.Payload = asMap(payload)
	return found, nil
}

// Parked finds the step a fetched response answers. The response's metadata only points at a step; the step counts
// only when it is waiting on that very response id, saved under the same connection, and the attempt is the one it
// saved, never the metadata's. A step that ended already is gone; any other is refused with ErrNotSaved.
func (p Provider) Parked(found Found, connection, id string) (tickets.Ref, error) {
	if p.Steps == nil {
		return tickets.Ref{}, ErrNotSaved
	}
	res, err := p.Steps.Step(found.Ref.RunID, found.Ref.Path)
	if errors.Is(err, store.ErrNotFound) {
		return tickets.Ref{}, ErrNotSaved
	}
	if err != nil {
		return tickets.Ref{}, err
	}
	saved, waiting := Of(res)
	if !waiting && res.Status != events.StatusWaiting {
		return tickets.Ref{}, tickets.ErrGone
	}
	if !waiting || saved.Response != id || saved.Connection != connection {
		return tickets.Ref{}, ErrNotSaved
	}
	return tickets.Ref{RunID: found.Ref.RunID, Path: found.Ref.Path, Attempt: res.Attempt}, nil
}

func (p Provider) entry(id string) (models.Entry, bool) {
	for _, entries := range p.Models.Table.Models {
		for _, entry := range entries {
			if entry.ID() == id {
				return entry, true
			}
		}
	}
	return models.Entry{}, false
}

// asMap gives a payload as the run database gives it back, so a repeat compares equal with the answer kept first.
func asMap(payload Payload) map[string]any {
	data, _ := json.Marshal(payload)
	found := map[string]any{}
	_ = json.Unmarshal(data, &found)
	return found
}

// Own gives the check-back of a step parked on a callback, which fetches its response by the saved id; nil for any
// other step.
func (p Provider) Own(res store.StepResult) checkback.Checker {
	saved, ok := Of(res)
	if !ok {
		return nil
	}
	return fetching{p: p, saved: saved}
}

type fetching struct {
	p     Provider
	saved Saved
}

func (f fetching) Check(ctx context.Context, _ wire.CheckRequest) (wire.CheckResponse, error) {
	found, err := f.p.Fetch(ctx, f.saved.Connection, f.saved.Response)
	if err != nil || !found.Finished {
		return wire.CheckResponse{}, err
	}
	return wire.CheckResponse{Ready: true, Output: found.Payload}, nil
}

// Taker is the run as a delivered callback answer lands on its step: its schema check and its ledger.
type Taker interface {
	Check(output any) (any, error)
	Settle(id string, cost *events.Cost, estimate bool)
}

// Done turns the delivery that ended a callback step's wait into its result: the reservation settles at the priced
// cost, and an answer that meets the output schema is the step's output; anything else fails the step with its reason.
// A step that did not park on a callback keeps the delivery as it was.
func Done(waiting, delivered store.StepResult, run Taker) store.StepResult {
	saved, ok := Of(waiting)
	if !ok {
		return delivered
	}
	var payload Payload
	data, _ := json.Marshal(delivered.Output)
	_ = json.Unmarshal(data, &payload)
	run.Settle(saved.Call, payload.Cost, false)
	done := delivered
	done.Cost = payload.Cost
	done.Output = nil
	if payload.Outcome != models.OutcomeAnswered {
		done.Status = events.StatusFailed
		done.Error = fmt.Sprintf("step %s: its background call ended %s: %s", saved.Path, payload.Outcome,
			payload.Reason)
		return done
	}
	output, err := run.Check(payload.Output)
	if err != nil {
		done.Status = events.StatusFailed
		done.Error = fmt.Sprintf("step %s: its background answer does not meet the output schema: %s", saved.Path,
			err)
		return done
	}
	done.Output = output
	return done
}

// Ended cancels the background response of each step parked on a callback as its run ends, and saves each step that
// has a check-back reminder without it, so the ended run asks no check again.
func (p Provider) Ended(ctx context.Context, saved []store.StepResult, logger *slog.Logger,
	save func(path string, res store.StepResult),
) {
	p.Cancel(ctx, saved, logger)
	for _, res := range checkback.Cleared(saved) {
		save(res.Path, res)
	}
}

// Cancel cancels the background response of each step parked on a callback, by its saved id, logging a cancel the
// provider refused; cancelling one already ended changes nothing.
func (p Provider) Cancel(ctx context.Context, saved []store.StepResult, logger *slog.Logger) {
	for _, res := range saved {
		call, ok := Of(res)
		if !ok || p.Models == nil {
			continue
		}
		background, has := models.BackgroundOf(p.Models.Callers[call.Connection])
		if !has {
			continue
		}
		if err := background.Cancel(ctx, call.Response); err != nil {
			logger.Warn("a background model call could not be cancelled", slog.String("stepId", res.Path),
				slog.String("responseId", call.Response), slog.Any("error", err))
		}
	}
}
