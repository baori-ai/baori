// Package replay is what a done write keeps of its answer and how a run that comes back gives it again: the output, the
// untrusted mark, the cost and the ticket a slow write waits on. A replay sends nothing.
package replay

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Outcome is the one update that records a write done together with the answer a replay gives again.
func Outcome(ctx context.Context, res store.StepResult) store.Outcome {
	answer, _ := json.Marshal(res.Output)
	return store.Outcome{Status: store.OpDone, Answer: answer, Facts: &store.AnswerFacts{
		Untrusted: res.Untrusted, Cost: res.Cost, Ticket: slowtool.Ticket(ctx),
	}}
}

// Result is the step result a done operation gives again, and false when it kept no answer. An answer kept by an older
// guard says nothing of its trust, so it is given back untrusted. A slow write's ticket goes back on its call, so the
// step waits on the same ticket until the same deadline.
func Result(ctx context.Context, op store.Operation) (store.StepResult, bool) {
	var output any
	if op.Answer == nil || json.Unmarshal(op.Answer, &output) != nil {
		return store.StepResult{}, false
	}
	res := store.StepResult{Status: events.StatusDone, Output: output, Attempt: op.Attempt, Untrusted: true}
	if op.Facts != nil {
		res.Untrusted, res.Cost = op.Facts.Untrusted, op.Facts.Cost
		slowtool.Return(ctx, op.Facts.Ticket)
	}
	return res, true
}

// Records is what Unsettled reads of the store.
type Records interface {
	Unresolved(runID string) ([]store.Operation, error)
	Unanswered(runID string) ([]store.Operation, error)
	LoadRun(runID string) (store.Run, []store.StepResult, error)
}

// Unsettled lists the writes of a run a person has to settle: each one sent with no answer, and each done one whose
// step is parked because its answer was not kept.
func Unsettled(s Records, runID string) ([]store.Operation, error) {
	open, err := s.Unresolved(runID)
	if err != nil {
		return nil, fmt.Errorf("listing the writes of run %s: %w", runID, err)
	}
	done, err := s.Unanswered(runID)
	if err != nil {
		return nil, fmt.Errorf("listing the done writes of run %s: %w", runID, err)
	}
	if len(done) == 0 {
		return open, nil
	}
	_, steps, err := s.LoadRun(runID)
	if err != nil {
		return nil, fmt.Errorf("reading the steps of run %s: %w", runID, err)
	}
	parked := map[string]bool{}
	for _, step := range steps {
		parked[step.Path] = step.Status == events.StatusParked
	}
	for _, op := range done {
		if parked[op.Path] {
			open = append(open, op)
		}
	}
	return open, nil
}

// Unknown says what the guard does not know about an unsettled write.
func Unknown(op store.Operation) string {
	if op.Status == store.OpDone {
		return "what " + op.Tool + " answered: it was done and its answer was not kept"
	}
	return "whether " + op.Tool + " took effect: it was sent and no answer came back"
}
