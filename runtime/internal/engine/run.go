package engine

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/hidden"
	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// The codes a RUN_ERROR carries.
const (
	codeWorker  = "worker_unreachable"
	codeStore   = "store_failed"
	codeStopped = "guard_stopped"
	codeOutput  = "output_invalid"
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
}

// worker gives the worker this run started on, including after a resume, an answer or a settlement.
func (r *runner) worker() Worker {
	return slowWorker{r.e.options.Workers.At(r.run.Worker)}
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
	r := &runner{e: e, run: run, top: top, saved: make(map[string]store.StepResult, len(steps))}
	r.hidden = hidden.New(top, e.options.Memory.SubjectKey(), run.Input)
	r.month = r.monthOf()
	r.steps = run.Steps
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
	if finalStatus(r.run.Status) {
		return
	}
	r.setStatus(store.RunRunning)
	r.stretch = r.e.options.Clock.Now()
	top := frame{scope: r.newScope(r.run.Input, r.top.UntrustedInput(r.run.Input)), parent: r.run.RootSpan}
	if sentence := r.monthRefused(); sentence != "" {
		r.finish(ctx, top.scope, flow{kind: flowFail, message: sentence})
		return
	}
	r.finish(ctx, top.scope, r.runSteps(ctx, top, r.top.Steps))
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
		if verdict, stop := r.e.control.Checkpoint(); stop {
			return r.controlled(verdict)
		}
		if i > 0 && f.prefix == "" && r.handsOver() {
			return r.continueNext()
		}
		s := &steps[i]
		outcome := r.runStep(ctx, at{step: s, path: plan.Join(f.prefix, s.ID), key: s.ID, frame: f})
		if outcome.kind != flowNext {
			return outcome
		}
		if sentence := r.budgetStopped(); sentence != "" {
			return flow{kind: flowFail, message: sentence}
		}
	}
	return flow{}
}

// slices is the run's slice policy, clamped so an in-order loop gets one lane: the guard's, else the plan's profile's.
func (r *runner) slices() slice.Policy {
	if r.e.options.Slices != nil {
		return slice.Clamp(r.e.options.Slices)
	}
	return slice.Clamp(slice.ForPlan(r.top.Profile))
}

// handsOver asks the slice policy, between two steps, whether this invocation hands the run over to the next. With the
// default policy that is split rule 3: an invocation with an end and under a minute left.
func (r *runner) handsOver() bool {
	return r.slices().ShouldHandOver(r.times(0))
}

// times is where this invocation stands, for the slice policy.
func (r *runner) times(sinceCheckpoint time.Duration) slice.Times {
	end, now := r.e.options.InvocationEnd, r.e.options.Clock.Now()
	return slice.Times{
		Elapsed: now.Sub(r.e.started), TimeLeft: end.Sub(now), Ends: !end.IsZero(), SinceCheckpoint: sinceCheckpoint,
	}
}

// continueNext ends this invocation's drive between two top-level steps, as its time runs low (split rule 3): the run
// stays running, its lease is let go as the drive ends, and a one-time wake starts the next invocation, which resumes
// it from its record.
func (r *runner) continueNext() flow {
	r.e.arm(slog.String("runId", r.run.ID), wakes.ForContinue(r.run.ID, r.e.options.Clock.Now()))
	return flow{kind: flowPause, status: store.RunRunning}
}

func (r *runner) finish(ctx context.Context, sc *scope.Scope, outcome flow) {
	r.closeStretch()
	if outcome.kind == flowPause {
		if r.parked {
			r.run.Reason, r.run.ParkedAt = store.ReasonBudget, r.e.options.Clock.Now()
		}
		r.setStatus(outcome.status)
		r.armWaits()
		return
	}
	final := outcome
	var result any
	if final.kind == flowNext {
		result, final = r.topOutput(ctx, sc)
	}
	if err := ctx.Err(); err != nil && final.kind == flowFail && final.code == "" {
		final.code = codeStopped
	}
	if err := r.failed(); err != nil {
		final = flow{kind: flowFail, code: codeStore, message: err.Error()}
	}
	if final.code != "" {
		r.endWithError(final)
		return
	}
	r.endWithOutcome(final, result)
}

func (r *runner) topOutput(ctx context.Context, sc *scope.Scope) (any, flow) {
	output, err := r.output(ctx, outputOf{plan: r.top, scope: sc})
	if err != nil {
		return nil, failureFlow(err)
	}
	if err := r.e.checkCompiled(r.top.Output, output); err != nil {
		problem := strings.TrimPrefix(err.Error(), ErrInput.Error()+": ")
		return nil, flow{kind: flowFail, code: codeOutput, message: fmt.Sprintf("The output of %s does not match "+
			"its output schema: %s. The output was held back and not stored; fix what the agent returns.",
			r.top.Agent, problem)}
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
	if len(of.plan.Output) == 0 && len(of.plan.OutputReads) == 0 {
		return nil, nil
	}
	resp, err := r.worker().Output(ctx, wire.OutputRequest{
		Agent: r.top.Agent, Path: of.path, Context: of.scope.Snapshot(),
	})
	if err != nil {
		return nil, fmt.Errorf("asking for the output of %s: %w", of.plan.Agent, err)
	}
	return resp.Output, nil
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
		status = store.RunStopped
		outcome.Outcome = events.OutcomeStopped
		outcome.StoppedBy = final.stoppedBy
	}
	if final.kind == flowFail {
		status = store.RunFailed
		outcome.Outcome = events.OutcomeFailed
		r.alert()
	}
	r.run.Result = result
	r.setStatus(status)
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

func (r *runner) count(path string, res store.StepResult) {
	if !r.ledger.Count(path, res.Cost) {
		r.e.options.Logger.Warn("a cost in another currency is left out of the run total",
			slog.String("runId", r.run.ID), slog.String("stepId", path))
	}
}

func (r *runner) saveOutbox(via map[string]any, path, text string) []string {
	channels := slices.Sorted(maps.Keys(via))
	for _, channel := range channels {
		to, _ := via[channel].(string)
		err := r.e.options.Store.SaveOutbox(store.Message{
			RunID: r.run.ID, Path: path, Channel: channel, To: to, Text: text, Created: r.e.options.Clock.Now(),
		})
		if err != nil {
			r.fail(fmt.Errorf("writing to the outbox: %w", err))
		}
	}
	return channels
}

// Workers lists every worker with its live runs. Running, waiting and parked runs all hold their worker.
func (e *Engine) Workers() ([]WorkerStatus, error) {
	runs, err := e.options.Store.Runs("")
	if err != nil {
		return nil, fmt.Errorf("listing the runs: %w", err)
	}
	live := map[int]int{}
	for _, run := range runs {
		if !stepplan.Final(run.Status) {
			live[run.Worker]++
		}
	}
	return e.options.Workers.Statuses(live), nil
}

// AddWorker makes a new worker current for every run started from now on.
func (e *Engine) AddWorker(address string, worker Worker) int {
	return e.options.Workers.Add(address, worker)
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
