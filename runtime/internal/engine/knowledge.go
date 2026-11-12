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
	if err := r.fakeKnowledge(ctx, a); err != nil {
		return failureOf(err, 0)
	}
	var outcome knowledgestep.Outcome
	var line knowledgestep.Line
	res := r.retrying(ctx, a, func(ctx context.Context, _ int) (store.StepResult, error) {
		question, err := r.mapPart(ctx, a, wire.PartFor)
		if err != nil {
			return store.StepResult{}, err
		}
		line = knowledgestep.Line{Step: a.step, Question: question.Input}
		if err := r.knowledgeAbout(ctx, a, &line); err != nil {
			return store.StepResult{}, err
		}
		outcome, err = knowledgestep.Run(ctx, r.e.options.Knowledge, line)
		if errors.Is(err, knowledgestep.ErrStore) {
			return store.StepResult{}, fmt.Errorf("%w: %w", wire.ErrNoAnswer, err)
		}
		if err != nil {
			return store.StepResult{}, err
		}
		return store.StepResult{Status: events.StatusDone, Output: outcome.Output, Untrusted: true}, nil
	})
	if res.Status == events.StatusDone {
		if outcome.Synced != nil {
			r.custom(a, events.NameKnowledgeSynced, outcome.Synced)
		}
		r.tagSubject(outcome.Value)
		outcome.Value[keyStep] = ref(a)
		r.custom(a, events.NameKnowledgeSearched, outcome.Value)
		r.report(ctx, a, searchReport(line, len(outcome.Output)))
	}
	return res
}

// knowledgeAbout asks the worker for the subject .about gives a filtered search, and reads its trust from the context.
func (r *runner) knowledgeAbout(ctx context.Context, a at, line *knowledgestep.Line) error {
	if a.step.SubjectKind == "" {
		return nil
	}
	about, err := r.mapPart(ctx, a, wire.PartAbout)
	if err != nil {
		return err
	}
	r.hidden.add(a.step.SubjectKind, about.Input)
	line.Subject, line.SubjectReads = about.Input, about.Reads
	line.SubjectUntrusted = about.ReadsPartial || a.frame.scope.ReadsUntrusted(about.Reads)
	return nil
}

// fakeKnowledge asks the worker once a session for the documents Knowledge.fake gave a set with a connection source,
// and reads them in before its first search. A real store is never given them.
func (r *runner) fakeKnowledge(ctx context.Context, a at) error {
	kept := r.e.options.Knowledge
	if !kept.FakesWanted(a.step) {
		return nil
	}
	answer, err := r.worker().Fake(ctx, wire.FakeRequest{Agent: r.top.Agent, Path: a.path, Step: a.step.Set})
	if err != nil {
		return err
	}
	return kept.ReadFakes(ctx, a.step, answer.Output, r.e.options.Clock.Now())
}
