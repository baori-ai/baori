package engine

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/branchrun"
	"github.com/baori-ai/baori/runtime/internal/engine/heldctx"
	"github.com/baori-ai/baori/runtime/internal/engine/hidden"
	"github.com/baori-ai/baori/runtime/internal/engine/inputcheck"
	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/engine/outbox"
	"github.com/baori-ai/baori/runtime/internal/engine/runend"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The codes a RUN_ERROR carries.
const (
	codeWorker  = "worker_unreachable"
	codeStore   = "store_failed"
	codeStopped = runend.Stopped
	codeOutput  = "output_invalid"
	// codeToolFailed, codeBudget and codeOutputFailed are a step with no failure handling left, a run its budget
	// stopped, and a worker that answered, but not with the agent's output, so every failed run carries a code.
	codeToolFailed, codeBudget, codeOutputFailed = runend.ToolFailed, runend.Budget, "output_failed"
)

type flowKind int

const (
	flowNext flowKind = iota
	flowStop
	flowFail
	flowPause
)

// flow says what a finished step means for the steps after it.
type flow struct {
	kind       flowKind
	status     string
	message    string
	code       string
	refused    bool
	gateUnread bool
	cutOff     bool
	stoppedBy  *events.StepRef
	output     any
}

func finalStatus(status string) bool { return stepplan.Final(status) }

type runner struct {
	e     *Engine
	run   store.Run
	top   *plan.Plan
	mu    sync.Mutex
	saved map[string]store.StepResult
	// ledger holds what the run spent and the reservations of its model calls.
	ledger  *ledger.Ledger
	failure error
	// stated is the budget as the plan and the raises give it, which every event shows.
	stated *plan.Budget
	// loops counts, by loop path, the finished items of each running loop and the items it had left.
	loops map[string]*ledger.Count
	// budgetStop is the stated sentence once the run reached its budget.
	budgetStop string
	// month is the agent's month envelope in the spend store, nil when none is enforced.
	month *ledger.Spend
	// steps counts the steps started on the live path, and stretch is when this stretch of the run began.
	steps   int
	stretch time.Time
	// parked is set once an AI step parked at its budget in this stretch.
	parked bool
	// hidden holds the subject ids no event or log of the run carries in clear.
	hidden *hidden.Set
	// holds keeps, by loop path, the done inner results each running loop writes with its next checkpoint.
	holds map[string][]heldStep
	// contexts is what the worker holds of this drive's loop contexts (FR-18).
	contexts heldctx.Contexts
}

// worker gives the worker this run started on, including after a resume, an answer or a settlement.
func (r *runner) worker() Worker {
	return slowWorker{r.e.options.Workers.At(r.run.Worker)}
}

// held gives what the held contexts read of this drive: the run, its worker when it can hold a context, the logger.
func (r *runner) held() heldctx.Drive {
	return heldctx.DriveOf(r.run.ID, r.e.options.Workers.At(r.run.Worker), r.e.options.Logger)
}

func (e *Engine) load(runID string) (*runner, error) {
	run, steps, err := e.options.Store.LoadRun(runID)
	if err != nil {
		return nil, fmt.Errorf("loading run %s: %w", runID, err)
	}
	top, err := plan.Decode(bytes.NewReader(run.Plan))
	if err != nil {
		return nil, fmt.Errorf("reading the plan of run %s: %w", runID, err)
	}
	top.Budget = ledger.Raised(top.Budget, run.Raised)
	r := &runner{e: e, run: run, top: top, saved: make(map[string]store.StepResult, len(steps)), stated: top.Budget}
	if run.Finish != nil {
		top.Budget = ledger.AtMost(top.Budget)
	}
	r.hidden = hidden.New(top, e.options.Memory.SubjectKey(), run.Input)
	r.month, r.steps = r.monthOf(), run.Steps
	r.ledger = ledger.ForRun(r.month, r.top.Budget)
	for _, step := range steps {
		r.saved[step.Path] = step
		r.count(step.Path, step)
	}
	return r, nil
}

func (e *Engine) drive(ctx context.Context, runID string) {
	ctx, unlock := e.runs.Hold(ctx, runID)
	defer unlock()
	defer e.runs.Drive(runID)()
	r, err := e.load(runID)
	if err != nil {
		e.options.Logger.Error("a run could not be loaded", slog.String("runId", runID), slog.Any("error", err))
		return
	}
	defer r.contexts.Drop(ctx, r.held())
	if finalStatus(r.run.Status) {
		return
	}
	r.setStatus(store.RunRunning)
	r.stretch = r.e.options.Clock.Now()
	if r.run.Finish != nil {
		r.finishParked()
	}
	if sentence := r.monthRefused(); sentence != "" {
		r.finish(ctx, nil, r.endFinishing(ctx, flow{kind: flowFail, code: codeBudget, message: sentence}))
		return
	}
	sc, final := r.runTop(ctx)
	if r.heldBack(final) {
		sc, final = r.runTop(ctx)
	}
	r.finish(ctx, sc, r.endFinishing(ctx, final))
}

// runTop drives the plan's steps on a fresh context, which the saved results fill again.
func (r *runner) runTop(ctx context.Context) (*scope.Scope, flow) {
	top := frame{scope: r.newScope(r.run.Input, r.top.UntrustedInput(r.run.Input)), parent: r.run.RootSpan}
	return top.scope, r.runSteps(ctx, top, r.top.Steps)
}

// newScope starts a context with the input, its untrusted fields as the plan states them (ruling A), and the run's
// actor, which the guard alone decided and so is trusted.
func (r *runner) newScope(input any, untrusted []string) *scope.Scope {
	context := scope.New(input, untrusted)
	actor := r.run.Actor.OrNone()
	context.SetActor(actor.Kind, actor.Name, actor.Client)
	return context
}

func (r *runner) runSteps(ctx context.Context, f frame, steps []plan.Step) flow {
	for i := range steps {
		if r.e.runs.Lost(r.run.ID) {
			return flow{kind: flowFail, message: runlock.ErrLost.Error(), cutOff: true}
		}
		if verdict, stop := r.e.control.CheckpointOf(r.run.Agent); stop {
			return r.controlled(verdict)
		}
		if i > 0 && f.prefix == "" && r.handsOver() {
			return r.continueNext()
		}
		if branchrun.Stopped(ctx) {
			return flow{kind: flowFail, cutOff: true, message: branchrun.StoppedBySibling}
		}
		s := &steps[i]
		outcome := r.runStep(ctx, at{step: s, path: plan.Join(f.prefix, s.ID), key: s.ID, frame: f})
		if outcome.kind != flowNext {
			return outcome
		}
		if sentence := r.budgetStopped(); sentence != "" {
			return flow{kind: flowFail, code: codeBudget, message: sentence}
		}
	}
	return flow{}
}

func (r *runner) finish(ctx context.Context, sc *scope.Scope, final flow) {
	r.closeStretch()
	if runlock.Stopped(ctx, &r.e.stopping, r.e.options.Logger, r.run.ID) {
		return
	}
	if final.kind == flowPause {
		if r.parked {
			r.run.Reason, r.run.ParkedAt = store.ReasonBudget, r.e.options.Clock.Now()
		}
		r.setStatus(final.status)
		r.armWaits()
		return
	}
	var result any
	if final.kind == flowNext {
		result, final = r.topOutput(ctx, sc)
	}
	final = r.codedEnding(ctx, final)
	if final.code != "" {
		r.endWithError(final)
		return
	}
	r.endWithOutcome(final, result)
}

// codedEnding gives the run's ending its code: a run cut off on its own, not by a stop of the engine, ends
// guard_stopped, a run whose step its budget refused ends budget_reached, and a store that could not be written ends
// store_failed whatever the run got to.
func (r *runner) codedEnding(ctx context.Context, final flow) flow {
	if final.kind == flowFail {
		final.code = runend.Code(final.code, ctx.Err() != nil, r.budgetStopped)
	}
	if err := r.failed(); err != nil {
		final = flow{kind: flowFail, code: codeStore, message: err.Error()}
	}
	return final
}

func (r *runner) topOutput(ctx context.Context, sc *scope.Scope) (any, flow) {
	output, err := r.output(ctx, outputOf{plan: r.top, scope: sc})
	if err != nil {
		return nil, failureFlow(err)
	}
	if err := r.e.checkCompiled(r.top.Output, output); err != nil {
		return nil, flow{kind: flowFail, code: codeOutput, message: inputcheck.OutputRefused(r.top.Agent, err)}
	}
	return output, flow{}
}

// outputOf names an agent whose output is wanted; the path is empty for the top agent.
type outputOf struct {
	plan  *plan.Plan
	path  string
	scope *scope.Scope
}

func (r *runner) output(ctx context.Context, of outputOf) (any, error) {
	values := func() map[string]any { return r.contextFor(of.scope) }
	return runend.Output(ctx, r.worker(), r.top.Agent, of.plan, of.path, values)
}

func (r *runner) endWithError(final flow) {
	r.setStatus(store.RunFailed)
	r.alert()
	r.e.options.Logger.Error("a run ended with an error",
		slog.String("runId", r.run.ID), slog.String("code", final.code), slog.String("error", r.hidden.Text(final.message)))
	r.append(events.Event{Type: events.TypeRunError, Message: final.message, Code: final.code}, r.rootTrace())
}

func (r *runner) endWithOutcome(final flow, result any) {
	outcome := events.Event{
		Type: events.TypeRunFinished, ThreadID: r.run.ThreadID, Outcome: events.OutcomeCompleted, Result: result,
		Cost: r.ledger.Spent(), DurationMs: events.Millis(r.e.options.Clock.Now().Sub(r.run.Created)),
	}
	status := store.RunCompleted
	if final.kind == flowStop {
		status, outcome.Outcome, outcome.StoppedBy = store.RunStopped, events.OutcomeStopped, final.stoppedBy
	}
	if final.kind == flowFail {
		status, outcome.Outcome = store.RunFailed, events.OutcomeFailed
		r.alert()
	}
	r.run.Result = result
	r.setStatus(status)
	if status == store.RunCompleted {
		r.e.teller().Answered(r.run)
	}
	r.append(outcome, r.rootTrace())
}

func (r *runner) alert() {
	action := r.top.OnFailed
	if action == nil || action.Action != plan.ActionAlert {
		return
	}
	r.saveOutbox(action.Via, "", "run "+r.run.ID+" of "+r.top.Agent+" failed")
}

func (r *runner) setStatus(status string) {
	r.run.Status, r.run.Deadline = status, r.ticketDeadline(status)
	if err := r.e.options.Store.UpdateRun(r.run); err != nil {
		r.fail(fmt.Errorf("recording run status %s: %w", status, err))
		return
	}
	r.indexMoved()
}

func (r *runner) fail(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failure == nil {
		r.failure = err
	}
}

func (r *runner) failed() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.failure
}

func (r *runner) result(path string) (store.StepResult, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	res, ok := r.saved[path]
	return res, ok
}

func (r *runner) save(path string, res store.StepResult) {
	r.mu.Lock()
	r.saved[path] = res
	r.count(path, res)
	held := r.holding(path, res)
	r.mu.Unlock()
	if !held {
		r.saveNow(path, res)
	}
}

// saveNow writes a step result to the store.
func (r *runner) saveNow(path string, res store.StepResult) {
	if err := r.e.options.Store.SaveStep(r.run.ID, path, res); err != nil {
		r.fail(fmt.Errorf("saving step %s: %w", path, err))
		return
	}
	if !strings.Contains(path, "/") {
		r.indexMoved()
	}
}

// Keep holds a step result read again from the store, as a branch in its own invocation saved it there.
func (a acting) Keep(path string, res store.StepResult) {
	a.r.mu.Lock()
	defer a.r.mu.Unlock()
	a.r.saved[path] = res
	a.r.count(path, res)
}

func (r *runner) count(path string, res store.StepResult) {
	if !r.ledger.Count(path, res.Cost) {
		r.e.options.Logger.Warn("a cost in another currency is left out of the run total",
			slog.String("runId", r.run.ID), slog.String("stepId", path))
	}
}

func (r *runner) saveOutbox(via map[string]any, path, text string) []string {
	message := store.Message{RunID: r.run.ID, Path: path, Text: text}
	return outbox.Save(r.e.options.Store.SaveOutbox, r.e.options.Clock.Now, message, via, func(err error) {
		r.fail(fmt.Errorf("writing to the outbox: %w", err))
	})
}

// indexMoved regenerates the run's index after its record moved on. The index is a copy of the record, so a failure is
// logged and the run goes on.
func (r *runner) indexMoved() {
	if r.e.options.RunFolders == nil {
		return
	}
	if err := r.e.options.RunFolders.Moved(context.Background(), r.run.ID); err != nil {
		r.e.options.Logger.Error("the run's index could not be written", slog.String("runId", r.run.ID),
			slog.String("error", err.Error()))
	}
}
