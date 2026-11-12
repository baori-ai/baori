package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// runMemory runs a recall, remember or forget. The worker maps what .about and .with read; the guard checks the grant
// at the verb's access and applies every memory rule in memorystep. A store that does not answer is retried like any
// step, and a refused subject or a write past the cap fails at once.
func (r *runner) runMemory(ctx context.Context, a at) store.StepResult {
	if err := grant.MemoryRefusal(r.planAround(a.path), a.step); err != nil {
		return failureOf(err, 0)
	}
	if err := r.seedMemory(ctx, a); err != nil {
		return failureOf(err, 0)
	}
	var outcome memorystep.Outcome
	var line memorystep.Line
	res := r.retrying(ctx, a, func(ctx context.Context, _ int) (store.StepResult, error) {
		var err error
		line, err = r.memoryLine(ctx, a)
		if err != nil {
			return store.StepResult{}, err
		}
		outcome, err = memorystep.Run(ctx, r.e.options.Memory, line)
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
		r.tagSubject(outcome.Value)
		outcome.Value[keyStep] = ref(a)
		r.custom(a, outcome.Event, outcome.Value)
		r.report(ctx, a, memoryReport(line, outcome.Output))
	}
	return res
}

// tagSubject tags the run with the subject a line touched, by kind and digest, so show and erase find the run.
func (r *runner) tagSubject(value map[string]any) {
	kind, _ := value["subjectKind"].(string)
	digest, _ := value["subjectDigest"].(string)
	if kind == "" || digest == "" {
		return
	}
	if err := r.e.options.Store.TagSubject(r.run.ID, kind+":"+digest); err != nil {
		r.fail(fmt.Errorf("tagging the run with its subject: %w", err))
	}
}

// memoryLine asks the worker for what .about and .with give, and reads their trust from the run's context.
func (r *runner) memoryLine(ctx context.Context, a at) (memorystep.Line, error) {
	line := memorystep.Line{
		Step: a.step, Op: "mem_" + r.run.ID + "_" + a.path,
		Writer: memory.Writer{
			Now: r.e.options.Clock.Now(), Run: r.run.ID, Agent: r.top.Agent, AgentVersion: r.top.Version,
		},
	}
	if a.step.SubjectKind != "" {
		about, err := r.mapPart(ctx, a, wire.PartAbout)
		if err != nil {
			return line, err
		}
		line.Subject = about.Input
		r.hidden.add(a.step.SubjectKind, about.Input)
		line.SubjectReads = about.Reads
		line.SubjectUntrusted = about.ReadsPartial || a.frame.scope.ReadsUntrusted(about.Reads)
	}
	if a.step.Verb != plan.VerbRemember {
		return line, nil
	}
	with, err := r.mapPart(ctx, a, wire.PartWith)
	if err != nil {
		return line, err
	}
	line.With, _ = with.Input.(map[string]any)
	if a.frame.scope.ReadsUntrusted(with.Reads) {
		for name := range line.With {
			line.Untrusted = append(line.Untrusted, name)
		}
	}
	return line, nil
}

func (r *runner) mapPart(ctx context.Context, a at, part string) (wire.MapResponse, error) {
	return r.worker().Map(ctx, wire.MapRequest{
		Agent: r.top.Agent, Path: a.path, Part: part, Context: a.frame.scope.Snapshot(),
	})
}

// seedMemory asks the worker once a session for the records Memory.fake gave a memory, and writes them into the
// session store before its first line runs. A real store is never seeded.
func (r *runner) seedMemory(ctx context.Context, a at) error {
	store := r.e.options.Memory
	if !store.Seeds(a.step.Memory) {
		return nil
	}
	answer, err := r.worker().Fake(ctx, wire.FakeRequest{Agent: r.top.Agent, Path: a.path, Step: a.step.Memory})
	if err != nil {
		return err
	}
	return store.Seed(ctx, a.step, answer.Output, memory.Writer{
		Now: r.e.options.Clock.Now(), Run: r.run.ID, Agent: r.top.Agent, AgentVersion: r.top.Version,
	})
}
