package keptline

import (
	"context"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// Memory runs a recall, remember or forget. The worker maps what .about and .with read; the guard checks the grant
// at the verb's access and applies every memory rule in memorystep. A store that does not answer is retried like any
// step, and a refused subject or a write past the cap fails at once.
func Memory(ctx context.Context, h Host) store.StepResult {
	if err := grant.MemoryRefusal(h.Plan, h.Step); err != nil {
		return h.Refuse(err)
	}
	if err := h.seedMemory(ctx); err != nil {
		return h.Refuse(err)
	}
	var outcome memorystep.Outcome
	var line memorystep.Line
	res := h.Retry(ctx, func(ctx context.Context) (store.StepResult, error) {
		var err error
		line, err = h.memoryLine(ctx)
		if err != nil {
			return store.StepResult{}, err
		}
		outcome, err = memorystep.Run(ctx, h.Memory, line)
		if errors.Is(err, memorystep.ErrStore) {
			return store.StepResult{}, fmt.Errorf("%w: %w", wire.ErrNoAnswer, err)
		}
		if err != nil {
			return store.StepResult{}, err
		}
		return store.StepResult{
			Status: events.StatusDone, Output: outcome.Output, UntrustedFields: outcome.UntrustedFields,
		}, nil
	})
	if res.Status == events.StatusDone {
		h.done(outcome.Event, outcome.Value)
		h.report(ctx, memoryReport(line, outcome.Output))
	}
	return res
}

// memoryLine asks the worker for what .about and .with give, and reads their trust from the run's context.
func (h Host) memoryLine(ctx context.Context) (memorystep.Line, error) {
	line := memorystep.Line{Step: h.Step, Op: "mem_" + h.RunID + "_" + h.Path, Writer: h.writer()}
	if h.Step.SubjectKind != "" {
		about, err := h.mapPart(ctx, wire.PartAbout)
		if err != nil {
			return line, err
		}
		line.Subject = about.Input
		h.Hidden.Add(h.Step.SubjectKind, about.Input)
		line.SubjectReads = about.Reads
		line.SubjectUntrusted = about.ReadsPartial || h.Scope.ReadsUntrusted(about.Reads)
	}
	if h.Step.Verb != plan.VerbRemember {
		return line, nil
	}
	with, err := h.mapPart(ctx, wire.PartWith)
	if err != nil {
		return line, err
	}
	line.With, _ = with.Input.(map[string]any)
	if h.Scope.ReadsUntrusted(with.Reads) {
		for name := range line.With {
			line.Untrusted = append(line.Untrusted, name)
		}
	}
	return line, nil
}

// seedMemory asks the worker once a session for the records Memory.fake gave a memory, and writes them into the
// session store before its first line runs. A real store is never seeded.
func (h Host) seedMemory(ctx context.Context) error {
	if !h.Memory.Seeds(h.Step.Memory) {
		return nil
	}
	answer, err := h.fake(ctx, h.Step.Memory)
	if err != nil {
		return err
	}
	return h.Memory.Seed(ctx, h.Step, answer.Output, h.writer())
}
