package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/callback"
	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/engine/modelcall"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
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
	keySentence  = "sentence"
	keyRunTotal  = "runTotal"
	keyBudget    = "budget"
	keyEnvelope  = "envelope"
	keyField     = "field"
	keyEvent     = "event"
)

// Callbacks is the engine's model connections as AI steps parked on a callback reach them.
func (e *Engine) Callbacks() callback.Provider {
	return callback.Provider{Models: e.options.Models, Steps: e.options.Store}
}

// failedLater logs what work that ran after a drive could not do, as nobody waits for its answer.
func (e *Engine) failedLater(runID, what string, err error) {
	if err != nil {
		e.options.Logger.Error(what, slog.String("runId", runID), slog.Any("error", err))
	}
}

func (r *runner) append(e events.Event, trace *events.Trace) {
	stamped := e
	if r.hidden != nil {
		stamped = r.hidden.Event(e)
	}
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
	if a.step.Kind == plan.KindAgent {
		r.hidden.Learn(plan.InputRoot, a.input)
	}
	r.emit(a, events.Event{
		Type: events.TypeStepStarted, StepName: a.path, Step: refAt(a, attempt),
		Input: r.shownInput(a), Reads: slices.Clone(a.reads), ReadsPartial: a.readsPartial,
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
		Output: shownOutput(a.step, res.Output), Error: res.Error, Cost: res.Cost,
		Untrusted:  res.Untrusted || len(res.UntrustedFields) > 0,
		DurationMs: events.Millis(r.e.options.Clock.Now().Sub(a.started)),
	})
	if res.Status == events.StatusFailed || res.Status == store.StepRefused {
		r.e.options.Logger.Warn("a step did not finish",
			slog.String("runId", r.run.ID), slog.String("stepId", a.path), slog.String("error", r.hidden.Text(res.Error)))
	}
}

// shownOutput is a step's output as an event may carry it: a memory line's without its personal fields.
func shownOutput(s *plan.Step, output any) any {
	if s.Kind == plan.KindMemory {
		return memorystep.Shown(s, output)
	}
	return output
}

func (r *runner) emitCost(a at, res store.StepResult) {
	if res.Cost == nil {
		return
	}
	value := map[string]any{keyStep: ref(a), "stepCost": res.Cost, keyRunTotal: r.ledger.Spent()}
	if r.stated != nil && r.stated.Run != nil {
		value[keyBudget] = r.stated.Run
	}
	r.append(events.Custom(events.NameCostUpdated, value), r.rootTrace())
}

// runModel hands an AI step to its model attempts, with the plan around it and the run as their host.
func (r *runner) runModel(ctx context.Context, a at) store.StepResult {
	around := r.planAround(a.path)
	step := modelcall.Step{
		Path: a.path, Name: a.step.Step, Model: a.step.Model, Input: a.input, Schema: a.step.Output,
		Limit: r.callLimit(a), Agent: around.Agent, Connections: around.Connections, Stream: modelcall.Public(a.step.Output),
		Mode: a.step.Mode, Waiting: r.e.callers.Waits(r.run.ID),
	}
	parking := callback.Parking{RunID: r.run.ID, Attempt: a.firstTry(), Open: r.top.ModelCallback.Value, Owner: r.owner()}
	if res, parked := callback.Park(ctx, r.e.options.Models, step, modelHost{r: r, a: a}, parking); parked {
		return res
	}
	res := modelcall.Run(ctx, r.e.options.Models, step, modelHost{r: r, a: a})
	r.e.options.Hub.Live().Clear(r.run.ID, a.path)
	if prior, ok := r.result(a.path); ok && prior.Status == store.StepRunning && prior.Cost != nil {
		var tally scope.Tally
		tally.Add(prior.Cost)
		tally.Add(res.Cost)
		res.Cost = tally.Total()
	}
	return res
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

// Now is the run's clock.
func (h modelHost) Now() time.Time {
	return h.r.e.options.Clock.Now()
}

// Text sends a piece of an attempt's streamed answer to the run's live readers. It carries the step, the attempt, the
// sequence number and the text alone, and the event log never holds it.
func (h modelHost) Text(attemptID string, sequence int, text string) {
	h.r.e.options.Hub.Text(h.r.run.ID, events.Event{
		Type: events.TypeCustom, Name: events.NameModelText, RunID: h.r.run.ID,
		Timestamp: events.Stamp{Time: h.Now()},
		Value: map[string]any{
			keyStep: ref(h.a), events.KeyAttemptID: attemptID, events.KeySequence: sequence, events.KeyText: text,
		},
	})
}

// Reserve holds a call's worst case in the run's ledger under a call id the run makes unique, so a retry reserves
// again under a fresh id.
func (h modelHost) Reserve(id string, worst *events.Cost) *ledger.Refusal {
	if refusal := ledger.TimeRefused(h.r.top.Budget, h.r.elapsed()); refusal != nil {
		return refusal
	}
	return h.r.ledger.Reserve(h.r.callID(id), h.a.path, worst, h.a.step.Budget)
}

// Settle closes a call's reservation in the run's ledger.
func (h modelHost) Settle(id string, cost *events.Cost, estimate bool) {
	h.r.ledger.Settle(h.r.callID(id), cost, estimate)
}

// StopOnce records the run's budget stop and says whether this was the first.
// Park waits at a reached run or month money or token budget when the agent opts in, emitting run.parked with the
// budget reached, the spend so far and the limit. A steps or time limit, or a record that cannot be read, never parks.
func (h modelHost) Park(refusal *ledger.Refusal, sentence string) bool {
	r := h.r
	if r.top.Budget == nil || r.top.Budget.Park == nil || refusal.Envelope == ledger.EnvelopeStep ||
		refusal.Used != "" || r.run.Finish != nil {
		return false
	}
	r.mu.Lock()
	r.parked = true
	r.mu.Unlock()
	value := r.estimate(h.a.path, refusal.Worst)
	maps.Copy(value, map[string]any{
		keyReason: events.ParkBudget, keySentence: sentence, keyEnvelope: refusal.Envelope, keyField: refusal.Field,
		keyRunTotal: refusal.Total, keyBudget: refusal.Limit, "most": r.top.Budget.Park.Most,
	})
	h.Emit(events.NameRunParked, value)
	return true
}

func (h modelHost) StopOnce(sentence string) bool {
	return h.r.stopOnce(sentence)
}

func (r *runner) stopOnce(sentence string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	first := r.budgetStop == ""
	if first {
		r.budgetStop = sentence
	}
	return first
}

// Check lets an answer in only when it meets the step's output schema, with only the schema's own sentence otherwise.
func (h modelHost) Check(output any) (any, error) {
	err := checkAgainst(h.a.step.Output, output)
	if err == nil {
		output, err = stepplan.Unwrap(h.a.step, output)
		if err == nil {
			return output, nil
		}
	}
	return nil, errors.New(strings.TrimPrefix(err.Error(), ErrInput.Error()+": "))
}

func (h modelHost) Sleep(ctx context.Context, d time.Duration) error {
	return h.r.e.options.Clock.Sleep(ctx, d)
}

// estimate is what the work left would cost, as run.parked says it: for the items left of the innermost loop around
// the step, or the worst case of the refused call outside a loop.
func (r *runner) estimate(path string, worst *events.Cost) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	around := ""
	for loop := range r.loops {
		if strings.HasPrefix(path, loop+"/") && len(loop) > len(around) {
			around = loop
		}
	}
	if around == "" {
		return ledger.OfCall(worst)
	}
	calls := func(path string) bool {
		step := r.stepAt(path)
		return step != nil && step.Kind == plan.KindAI
	}
	return r.loops[around].Loop(around, r.saved, calls).Estimate()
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

const runEnds = "the run ends as failed"

// monthOf is the agent's month envelope in the spend store, nil when the guard keeps no store or the plan sets none.
func (r *runner) monthOf() *ledger.Spend {
	if r.e.options.Spend == nil || r.top.Budget == nil || r.top.Budget.Month == nil {
		return nil
	}
	return &ledger.Spend{
		Store: r.e.options.Spend, Agent: r.top.Agent, Run: r.run.ID, Limit: r.top.Budget.Month,
		Now: r.e.options.Clock.Now, Failed: r.fail,
	}
}

// monthRefused gives the stated sentence when the agent's month is spent or its record cannot be read, before any
// step runs, and emits budget.stopped.
func (r *runner) monthRefused() string {
	if r.month == nil {
		return ""
	}
	refusal := r.month.Refused(0, 0)
	if refusal == nil {
		return ""
	}
	sentence := ledger.MonthSentence(r.top.Agent, refusal)
	r.stopOnce(sentence)
	r.append(events.Custom(events.NameBudgetStopped, map[string]any{
		keyReason: sentence, keyRunTotal: refusal.Total, keyBudget: refusal.Limit,
	}), r.rootTrace())
	return sentence
}

// elapsed is how long the run has run, not counting time it waited on a person.
func (r *runner) elapsed() time.Duration {
	return r.run.Active + r.e.options.Clock.Now().Sub(r.stretch)
}

// closeStretch counts the stretch of the run that ends here, in the run and in the agent's month.
func (r *runner) closeStretch() {
	if r.stretch.IsZero() {
		return
	}
	stretch := r.e.options.Clock.Now().Sub(r.stretch)
	r.run.Active += stretch
	r.stretch = time.Time{}
	r.mu.Lock()
	r.run.Steps = r.steps
	r.mu.Unlock()
	if r.month != nil {
		r.month.Ran(stretch)
	}
}

// callLimit cuts a model call off when the run's time budget passes during it.
func (r *runner) callLimit(a at) time.Duration {
	return ledger.CallLimit(stepplan.Timeout(a.step), r.top.Budget, r.elapsed())
}

// limitReached counts a step started on the live path against the run and month steps envelopes, and refuses it once
// a steps or time limit is reached, so its fallback takes over or the run ends. A fallback is neither counted nor
// refused, and nor is a step resumed after a raise, which took its step when it first started.
func (r *runner) limitReached(a at) (store.StepResult, bool) {
	if a.fallback || r.e.options.Models == nil {
		return store.StepResult{}, false
	}
	if prior, ok := r.result(a.path); ok && prior.Status == store.StepRunning && prior.Resumed {
		return store.StepResult{}, false
	}
	refusal := r.countStep(a)
	if refusal == nil {
		return store.StepResult{}, false
	}
	sentence := refusal.Sentence(a.path, runEnds)
	if r.stopOnce(sentence) {
		r.custom(a, events.NameBudgetStopped, map[string]any{
			keyStep: ref(a), keyReason: sentence, keyRunTotal: ledger.OrNone(r.ledger.Spent()), keyBudget: refusal.Limit,
		})
	}
	return store.StepResult{Status: events.StatusFailed, Attempt: 1, Error: sentence}, true
}

// countStep checks the steps and time limits and counts the step, as one act.
func (r *runner) countStep(a at) *ledger.Refusal {
	elapsed := r.elapsed()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.top.Budget != nil {
		if refusal := ledger.Limited(ledger.EnvelopeRun, r.top.Budget.Run, r.steps, elapsed); refusal != nil {
			return refusal
		}
	}
	if r.month != nil {
		if refusal := r.month.Refused(0, r.e.options.Clock.Now().Sub(r.stretch)); refusal != nil &&
			(refusal.Field == ledger.FieldSteps || refusal.Field == ledger.FieldTime) {
			return refusal
		}
		r.month.Started(a.path)
	}
	r.steps++
	return nil
}

// ArmWaitDeadlines times again, in this process, the deadline of every parked waitFor step, for a guard whose own
// loops keep the time, as waitdue.Deadlines.ArmAll says.
func (e *Engine) ArmWaitDeadlines() error {
	return e.deadlines().ArmAll()
}
