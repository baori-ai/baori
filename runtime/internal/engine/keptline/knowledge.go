package keptline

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

// Knowledge runs a search. The plan must grant the set for read, the worker maps what .for reads, and the guard
// searches; what comes back is always untrusted. A store that does not answer is retried, then fails the step.
func Knowledge(ctx context.Context, h Host) store.StepResult {
	if err := grant.KnowledgeRefusal(h.Plan, h.Step); err != nil {
		return h.Refuse(err)
	}
	if err := h.fakeKnowledge(ctx); err != nil {
		return h.Refuse(err)
	}
	var outcome knowledgestep.Outcome
	var line knowledgestep.Line
	res := h.Retry(ctx, func(ctx context.Context) (store.StepResult, error) {
		question, err := h.mapPart(ctx, wire.PartFor)
		if err != nil {
			return store.StepResult{}, err
		}
		line = knowledgestep.Line{Step: h.Step, Question: question.Input, Meter: h.Meter}
		if err := h.knowledgeAbout(ctx, &line); err != nil {
			return store.StepResult{}, err
		}
		outcome, err = knowledgestep.Run(ctx, h.Knowledge, line)
		if errors.Is(err, knowledgestep.ErrStore) {
			return store.StepResult{}, fmt.Errorf("%w: %w", wire.ErrNoAnswer, err)
		}
		if err != nil {
			return store.StepResult{}, err
		}
		return store.StepResult{
			Status: events.StatusDone, Output: outcome.Output, Untrusted: true, Input: chosenOf(outcome),
		}, nil
	})
	if res.Status == events.StatusDone {
		if outcome.Synced != nil {
			h.Emit(events.NameKnowledgeSynced, outcome.Synced)
		}
		h.done(events.NameKnowledgeSearched, outcome.Value)
		h.report(ctx, searchReport(line, len(outcome.Output)))
	}
	return res
}

// knowledgeAbout asks the worker for the subject .about gives a filtered search, and reads its trust from the context.
func (h Host) knowledgeAbout(ctx context.Context, line *knowledgestep.Line) error {
	if h.Step.SubjectKind == "" {
		return nil
	}
	about, err := h.mapPart(ctx, wire.PartAbout)
	if err != nil {
		return err
	}
	h.Hidden.Add(h.Step.SubjectKind, about.Input)
	line.Subject, line.SubjectReads = about.Input, about.Reads
	line.SubjectUntrusted = about.ReadsPartial || h.Scope.ReadsUntrusted(about.Reads)
	return nil
}

// fakeKnowledge asks the worker once a session for the documents Knowledge.fake gave a set with a connection source,
// and reads them in before its first search. A real store is never given them.
func (h Host) fakeKnowledge(ctx context.Context) error {
	if !h.Knowledge.FakesWanted(h.Step) {
		return nil
	}
	answer, err := h.fake(ctx, h.Step.Set)
	if err != nil {
		return err
	}
	return h.Knowledge.ReadFakes(ctx, h.Step, answer.Output, h.Now())
}

// chosenOf keeps the passages a shaped result was made from in the run record, so "why did it say that?" can be
// answered from the passages themselves.
func chosenOf(outcome knowledgestep.Outcome) any {
	if outcome.Chosen == nil {
		return nil
	}
	return map[string]any{"chosen": outcome.Chosen}
}
