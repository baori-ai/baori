package engine

import (
	"fmt"
	"log/slog"
	"slices"
	"sort"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The fields custom event values share.
const (
	keyStep      = "step"
	keyOperation = "operationId"
	keyDigest    = "digest"
	keyOutcome   = "outcome"
	keyApproval  = "approvalId"
	keyAttempt   = "attempt"
	keyReason    = "reason"
)

func (r *runner) append(e events.Event, trace *events.Trace) {
	stamped := e
	stamped.RunID = r.run.ID
	stamped.Timestamp = events.Stamp{Time: r.e.options.Clock.Now()}
	stamped.Trace = trace
	if _, err := r.e.options.Store.AppendEvent(r.run.ID, stamped); err != nil {
		r.fail(fmt.Errorf("recording event %s: %w", e.Type, err))
		return
	}
	r.e.options.Hub.Notify(r.run.ID)
}

func (r *runner) rootTrace() *events.Trace {
	return &events.Trace{TraceID: r.run.TraceID, SpanID: r.run.RootSpan}
}

func (r *runner) stepTrace(a at) *events.Trace {
	return &events.Trace{TraceID: r.run.TraceID, SpanID: a.span, ParentSpanID: a.frame.parent}
}

func (r *runner) emit(a at, e events.Event) {
	r.append(e, r.stepTrace(a))
}

func (r *runner) custom(a at, name string, value map[string]any) {
	r.emit(a, events.Custom(name, value))
}

func ref(a at) *events.StepRef {
	return &events.StepRef{ID: a.step.ID, Path: a.path, Kind: a.step.Kind, Title: a.step.Title}
}

func refAt(a at, attempt int) *events.StepRef {
	found := ref(a)
	found.Attempt = attempt
	return found
}

func (r *runner) emitStarted(a at, attempt int) {
	r.emit(a, events.Event{
		Type: events.TypeStepStarted, StepName: a.path, Step: refAt(a, attempt),
		Input: a.input, Reads: slices.Clone(a.reads), ReadsPartial: a.readsPartial,
	})
}

func wireStatus(status string) string {
	if status == store.StepRefused {
		return events.StatusFailed
	}
	return status
}

func (r *runner) emitFinished(a at, res store.StepResult) {
	r.emit(a, events.Event{
		Type: events.TypeStepFinished, StepName: a.path, Step: refAt(a, res.Attempt), Status: wireStatus(res.Status),
		Output: res.Output, Error: res.Error, Cost: res.Cost, Untrusted: res.Untrusted,
		DurationMs: events.Millis(r.e.options.Clock.Now().Sub(a.started)),
	})
	if res.Status == events.StatusFailed || res.Status == store.StepRefused {
		r.e.options.Logger.Warn("a step did not finish",
			slog.String("runId", r.run.ID), slog.String("stepId", a.path), slog.String("error", res.Error))
	}
}

func (r *runner) emitCost(a at, res store.StepResult) {
	if res.Cost == nil {
		return
	}
	value := map[string]any{keyStep: ref(a), "stepCost": res.Cost, "runTotal": r.totalSpend()}
	if r.top.Budget != nil && r.top.Budget.Run != nil {
		value["budget"] = r.top.Budget.Run
	}
	r.append(events.Custom(events.NameCostUpdated, value), r.rootTrace())
}

func (r *runner) totalSpend() *events.Cost {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.spend.Total()
}

func sortedKeys(values map[string]any) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
