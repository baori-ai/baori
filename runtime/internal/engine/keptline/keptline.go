// Package keptline runs a memory or knowledge line of a run for the engine. The engine gives each line what it needs
// of the run in a Host; every memory rule stays in memorystep and every knowledge rule in knowledgestep.
package keptline

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/hidden"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// keyStep is the field of an event value that names the step it came from.
const keyStep = "step"

// Attempt is one try of a line's work; a returned error says whether another try may help.
type Attempt func(ctx context.Context) (store.StepResult, error)

// Host is what a memory or knowledge line needs of the run it runs in: the step and the plan around it, who runs it,
// the stores the guard keeps, the worker calls it makes, and the run's own ways to retry, fail, emit and hide.
type Host struct {
	Step       *plan.Step
	Path       string
	Plan       *plan.Plan
	Agent      string
	Version    string
	RunID      string
	Live       bool
	Scope      *scope.Scope
	Ref        *events.StepRef
	Memory     *memorystep.Store
	Knowledge  *knowledgestep.Store
	Hidden     *hidden.Set
	Logger     *slog.Logger
	Now        func() time.Time
	Map        func(ctx context.Context, req wire.MapRequest) (wire.MapResponse, error)
	Fake       func(ctx context.Context, req wire.FakeRequest) (wire.FakeResponse, error)
	Report     func(ctx context.Context, req wire.ReportRequest) (wire.ReportResponse, error)
	Retry      func(ctx context.Context, attempt Attempt) store.StepResult
	Refuse     func(err error) store.StepResult
	Emit       func(name string, value map[string]any)
	TagSubject func(runID, subject string) error
	Fail       func(err error)
	Meter      knowledgestep.Meter
}

func (h Host) writer() memory.Writer {
	return memory.Writer{Now: h.Now(), Run: h.RunID, Agent: h.Agent, AgentVersion: h.Version}
}

func (h Host) mapPart(ctx context.Context, part string) (wire.MapResponse, error) {
	return h.Map(ctx, wire.MapRequest{
		Agent: h.Agent, Path: plan.StepPathOf(h.Path), Part: part, Context: h.Scope.Snapshot(),
	})
}

func (h Host) fake(ctx context.Context, step string) (wire.FakeResponse, error) {
	return h.Fake(ctx, wire.FakeRequest{Agent: h.Agent, Path: plan.StepPathOf(h.Path), Step: step})
}

// tagSubject tags the run with the subject a line touched, by kind and digest, so show and erase find the run.
func (h Host) tagSubject(value map[string]any) {
	kind, _ := value["subjectKind"].(string)
	digest, _ := value["subjectDigest"].(string)
	if kind == "" || digest == "" {
		return
	}
	if err := h.TagSubject(h.RunID, kind+":"+digest); err != nil {
		h.Fail(fmt.Errorf("tagging the run with its subject: %w", err))
	}
}

// done emits what a line did under its event name, with the step it came from.
func (h Host) done(name string, value map[string]any) {
	h.tagSubject(value)
	value[keyStep] = h.Ref
	h.Emit(name, value)
}
