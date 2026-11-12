package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// runKnowledge runs a search. The plan must grant the set for read, the worker maps what .for reads, and the guard
// searches; what comes back is always untrusted. A store that does not answer is retried, then fails the step.
func (r *runner) runKnowledge(ctx context.Context, a at) store.StepResult {
	if err := grant.KnowledgeRefusal(r.planAround(a.path), a.step); err != nil {
		return failureOf(err, 0)
	}
	var outcome knowledgestep.Outcome
	res := r.retrying(ctx, a, func(ctx context.Context, _ int) (store.StepResult, error) {
		question, err := r.mapPart(ctx, a, wire.PartFor)
		if err != nil {
			return store.StepResult{}, err
		}
		outcome, err = knowledgestep.Run(ctx, r.e.options.Knowledge, knowledgestep.Line{
			Step: a.step, Question: question.Input,
		})
		if errors.Is(err, knowledgestep.ErrStore) {
			return store.StepResult{}, fmt.Errorf("%w: %w", wire.ErrNoAnswer, err)
		}
		if err != nil {
			return store.StepResult{}, err
		}
		return store.StepResult{Status: events.StatusDone, Output: outcome.Output, Untrusted: true}, nil
	})
	if res.Status == events.StatusDone {
		outcome.Value[keyStep] = ref(a)
		r.custom(a, events.NameKnowledgeSearched, outcome.Value)
	}
	return res
}
