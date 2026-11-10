package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/engine/modelcall"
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
	return r.ledger.Spent()
}

func sortedKeys(values map[string]any) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// runModel hands an AI step to its model attempts, with the plan around it and the run as their host.
func (r *runner) runModel(ctx context.Context, a at) store.StepResult {
	around := r.planAround(a.path)
	step := modelcall.Step{
		Path: a.path, Name: a.step.Step, Model: a.step.Model, Input: a.input, Schema: a.step.Output,
		Limit: timeoutOf(a.step), Agent: around.Agent, Connections: around.Connections,
	}
	return modelcall.Run(ctx, r.e.options.Models, step, modelHost{r: r, a: a})
}

// modelHost is the run as one AI step's model attempts see it.
type modelHost struct {
	r *runner
	a at
}

func (h modelHost) Emit(name string, value map[string]any) {
	value[keyStep] = ref(h.a)
	h.r.custom(h.a, name, value)
}

// Reserve holds a call's worst case in the run's ledger under a call id the run makes unique, so a retry reserves
// again under a fresh id.
func (h modelHost) Reserve(id string, worst *events.Cost) *ledger.Refusal {
	return h.r.ledger.Reserve(h.r.callID(id), h.a.path, worst, h.a.step.Budget)
}

// Settle closes a call's reservation in the run's ledger.
func (h modelHost) Settle(id string, cost *events.Cost, estimate bool) {
	h.r.ledger.Settle(h.r.callID(id), cost, estimate)
}

// StopOnce records the run's budget stop and says whether this was the first.
func (h modelHost) StopOnce(sentence string) bool {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	first := h.r.budgetStop == ""
	if first {
		h.r.budgetStop = sentence
	}
	return first
}

// Check lets an answer in only when it meets the step's output schema, with only the schema's own sentence otherwise.
func (h modelHost) Check(output any) (any, error) {
	err := checkAgainst(h.a.step.Output, output)
	if err == nil {
		output, err = unwrapOutput(h.a.step, output)
		if err == nil {
			return output, nil
		}
	}
	return nil, errors.New(strings.TrimPrefix(err.Error(), ErrInput.Error()+": "))
}

func (h modelHost) Sleep(ctx context.Context, d time.Duration) error {
	return h.r.e.options.Clock.Sleep(ctx, d)
}

// budgetStopped gives the stated sentence once the run reached its budget, empty before.
func (r *runner) budgetStopped() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.budgetStop
}

// callID names one model call of the run in the ledger and the spend record.
func (r *runner) callID(id string) string {
	return r.run.ID + "/" + id
}

// limits are the run envelopes the ledger enforces on every model call.
func (r *runner) limits() []ledger.Limit {
	if r.top.Budget == nil {
		return nil
	}
	return []ledger.Limit{{Name: ledger.EnvelopeRun, Envelope: r.top.Budget.Run}}
}
