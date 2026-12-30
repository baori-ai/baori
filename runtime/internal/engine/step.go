package engine

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"time"

	"github.com/baori-ai/baori/runtime/internal/disclosure"
	"github.com/baori-ai/baori/runtime/internal/engine/approved"
	"github.com/baori-ai/baori/runtime/internal/engine/checkback"
	"github.com/baori-ai/baori/runtime/internal/engine/fence"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// frame is where a list of steps runs: its context, its path prefix and the span it hangs under.
type frame struct {
	scope  *scope.Scope
	prefix string
	parent string
	fence  *fence.Fence
}

// at is one step being run.
type at struct {
	step         *plan.Step
	path         string
	key          string
	frame        frame
	span         string
	started      time.Time
	input        any
	reads        []string
	readsPartial bool
	// fallback marks a step that runs as another's fallback; a steps or time limit never refuses it.
	fallback bool
	// expired is the attempt whose ticket deadline passed that this run of the step retries; nil on a first run.
	expired *store.StepResult
}

// kind is how the engine runs one step kind. A leaf runs and returns its result; a group runs its children and returns
// where they got to.
type kind struct {
	mapped       bool
	ownCondition bool
	leaf         func(r *runner, ctx context.Context, a at) store.StepResult
	group        func(r *runner, ctx context.Context, a at) flow
	announce     func(r *runner, a at)
}

func (r *runner) runStep(ctx context.Context, a at) flow {
	if err := r.failed(); err != nil {
		return flow{kind: flowFail, code: codeStore, message: err.Error()}
	}
	saved, ok := r.result(a.path)
	if held, stop := r.barred(a.path, saved, ok); stop {
		return held
	}
	if retry, again := r.retryExpired(a, saved); ok && again {
		return r.runLeaf(ctx, retry, r.e.kinds[a.step.Kind])
	}
	if ok && saved.Status != store.StepRunning {
		r.replayChildren(ctx, a, saved)
		return r.settle(ctx, a, saved)
	}
	entry := r.e.kinds[a.step.Kind]
	if entry.group != nil {
		return r.runGroup(ctx, a, entry)
	}
	return r.runLeaf(ctx, a, entry)
}

// replayChildren puts a finished group's children back into the context. They all have saved results, so nothing is
// asked of the worker again. A group that failed may hold children that never ran, so it only reads what was saved.
func (r *runner) replayChildren(ctx context.Context, a at, saved store.StepResult) {
	if !stepplan.IsContainer(a.step.Kind) {
		return
	}
	if saved.Status == events.StatusDone {
		r.runSteps(ctx, frame{scope: a.frame.scope, prefix: a.path, parent: saved.SpanID}, a.step.Steps)
	}
	if hasFailed(saved.Status) {
		r.restoreSteps(a.frame.scope, a.path, a.step.Steps)
	}
}

func (r *runner) runLeaf(ctx context.Context, a at, entry kind) flow {
	current := a
	early, proceed := r.begin(ctx, &current, entry)
	if !proceed {
		return r.conclude(ctx, current, early)
	}
	if refused, stop := r.limitReached(current); stop {
		return r.conclude(ctx, current, refused)
	}
	return r.conclude(ctx, current, entry.leaf(r, ctx, current))
}

// begin runs what comes before a step's work and emits STEP_STARTED; it gives a result when the step ends there.
func (r *runner) begin(ctx context.Context, a *at, entry kind) (store.StepResult, bool) {
	a.span = r.e.options.IDs.Hex(stepplan.SpanSize)
	a.started = r.e.options.Clock.Now()
	a.reads = stepplan.DeclaredReads(a.step)
	early, proceed := r.prepare(ctx, a, entry)
	r.emitStarted(*a, a.firstTry())
	return early, proceed
}

func (r *runner) prepare(ctx context.Context, a *at, entry kind) (store.StepResult, bool) {
	s := a.step
	if !entry.ownCondition && s.Condition != nil {
		holds, failure := r.conditionHolds(ctx, *a)
		if failure != nil {
			failure.GateUnread = stepplan.HoldsGate(s)
			return *failure, false
		}
		if !holds {
			return store.StepResult{Status: events.StatusSkipped, Attempt: 1}, false
		}
	}
	if !s.After.IsZero() {
		if err := r.e.options.Clock.Sleep(ctx, r.waitLength(s.After.Value)); err != nil {
			return failureOf(err, 1), false
		}
	}
	if entry.mapped {
		return r.mapInput(ctx, a)
	}
	return store.StepResult{}, true
}

func (r *runner) conditionHolds(ctx context.Context, a at) (bool, *store.StepResult) {
	return r.conditionOn(ctx, a, a.frame.scope.Snapshot)
}

// conditionOn asks for a condition on the context the given function reads.
func (r *runner) conditionOn(ctx context.Context, a at, read func() map[string]any) (bool, *store.StepResult) {
	holds := false
	res := r.retrying(ctx, a, func(ctx context.Context, _ int) (store.StepResult, error) {
		answer, err := r.worker().Condition(ctx, wire.ConditionRequest{
			Agent: r.top.Agent, Path: plan.StepPathOf(a.path), Context: read(),
		})
		holds = answer.Result
		return store.StepResult{Status: events.StatusDone}, err
	})
	if res.Status != events.StatusDone {
		return false, &res
	}
	return holds, nil
}

func (r *runner) mapInput(ctx context.Context, a *at) (store.StepResult, bool) {
	res := r.retrying(ctx, *a, func(ctx context.Context, _ int) (store.StepResult, error) {
		answer, err := r.contexts.Map(ctx, r.held(), a.frame.scope, r.worker(), wire.MapRequest{
			Agent: r.top.Agent, Path: plan.StepPathOf(a.path),
		})
		a.input = r.told(a.path, r.e.options.Tools.Filled(a.step, answer.Input))
		a.reads, a.readsPartial = answer.Reads, answer.ReadsPartial
		return store.StepResult{Status: events.StatusDone}, err
	})
	return res, res.Status == events.StatusDone
}

// told gives a step's mapped input with the AI disclosure at the top of its message, when it opens a conversation.
func (r *runner) told(path string, input any) any {
	return r.e.teller().Told(r.writing(path, input))
}

func (r *runner) writing(path string, input any) disclosure.Writing {
	return disclosure.Writing{
		Run: r.run, Top: r.top, Path: path, Input: input,
		Saved: func(yield func(string, store.StepResult) bool) {
			r.mu.Lock()
			defer r.mu.Unlock()
			maps.All(r.saved)(yield)
		},
		Approved: func() []map[string]any {
			r.mu.Lock()
			defer r.mu.Unlock()
			return approved.Inputs(r.saved, path)
		},
	}
}

// conclude records what a step ended with and works out what it means for the steps after it.
func (r *runner) conclude(ctx context.Context, a at, res store.StepResult) flow {
	final := res
	final.SpanID, final.Started, final.Input = a.span, a.started, a.input
	final.Untrusted = res.Untrusted || a.step.Untrusted || a.frame.scope.ReadsUntrusted(a.reads)
	r.hidden.Learn(a.key, final.Output)
	r.hidden.Kept(a.key, final.Output)
	r.hidden.Kept(a.key, a.input)
	r.emitFinished(a, final)
	r.save(a.path, final)
	if a.step.Kind == plan.KindTool && final.Status == events.StatusDone {
		r.e.teller().Sent(r.writing(a.path, a.input))
	}
	r.emitCost(a, final)
	return r.settle(ctx, a, final)
}

// settle turns a result, fresh or saved, into the context and the next move. Replaying saved results through it is what
// rebuilds the context on resume.
func (r *runner) settle(ctx context.Context, a at, res store.StepResult) flow {
	switch res.Status {
	case events.StatusDone, events.StatusSkipped:
		if !stepplan.IsContainer(a.step.Kind) {
			r.hidden.Learn(a.key, res.Output)
			r.hidden.Kept(a.key, res.Output)
			a.frame.scope.Set(a.key, res.Output, res.Untrusted, res.UntrustedFields...)
		}
		return flow{}
	case events.StatusWaiting:
		if res.Answered != nil {
			return r.resumeApproval(ctx, a, res)
		}
		return flow{kind: flowPause, status: store.RunWaiting}
	case events.StatusParked:
		return flow{kind: flowPause, status: store.RunParked}
	case events.StatusStopped:
		return flow{kind: flowStop, stoppedBy: stopper(a, res), message: res.Error, cutOff: res.CutOff}
	case store.StepRefused:
		return flow{kind: flowFail, code: codeToolFailed, refused: true, message: res.Error}
	default:
		return markCutOff(r.afterFailure(ctx, a, res), res)
	}
}

func stopper(a at, res store.StepResult) *events.StepRef {
	if res.StoppedBy != nil {
		return res.StoppedBy
	}
	return ref(a)
}

func (r *runner) afterFailure(ctx context.Context, a at, res store.StepResult) flow {
	s := a.step
	if s.Kind == plan.KindGate || res.GateUnread {
		return gateFailure(res)
	}
	if s.OrUse != nil && !res.NoFallback {
		return r.runFallback(ctx, a, res)
	}
	if s.Optional || (s.Otherwise != nil && s.Otherwise.Action == plan.ActionContinue) {
		a.frame.scope.Set(a.key, nil, false)
		return flow{}
	}
	if res.Unreachable {
		return flow{kind: flowFail, code: codeWorker, message: res.Error}
	}
	if s.Otherwise != nil {
		return r.stopFailed(a, res)
	}
	return flow{kind: flowFail, code: cmp.Or(slowtool.RunCode(res), codeToolFailed), message: res.Error}
}

// gateFailure ends the run when a gate could not be evaluated, wherever it sits (D-01M6JTY1Y34QJX3YMGMC2P7176). That is
// neither a false, so nothing stops the run in the gate's name, nor a true, so no fallback, optional or continue
// carries the plan past it, on the gate or on a group around it. Each group saves the mark, so a resume reads it too.
func gateFailure(res store.StepResult) flow {
	if res.Unreachable {
		return flow{kind: flowFail, code: codeWorker, message: res.Error, gateUnread: true}
	}
	return flow{kind: flowFail, code: codeToolFailed, message: res.Error, gateUnread: true}
}

func (r *runner) runFallback(ctx context.Context, a at, res store.StepResult) flow {
	fallback := a.step.OrUse
	path := plan.Join(a.path, fallback.ID)
	next := at{step: fallback, path: path, key: a.key, frame: a.frame, fallback: true}
	if _, resumed := r.result(path); !resumed {
		current := a
		current.span = res.SpanID
		r.custom(current, events.NameFallbackUsed, map[string]any{
			keyStep: ref(a), "error": res.Error,
			"fallback": &events.StepRef{ID: fallback.ID, Path: path, Kind: fallback.Kind, Title: fallback.Title},
		})
	}
	return r.runStep(ctx, next)
}

// attemptFunc is one try of a step's work; a returned error says whether another try may help.
type attemptFunc func(ctx context.Context, attempt int) (store.StepResult, error)

func (r *runner) retrying(ctx context.Context, a at, attempt attemptFunc) store.StepResult {
	tries := stepplan.Tries(a.step)
	for n := a.firstTry(); ; n++ {
		res, err := stepplan.TryOnce(ctx, a.step, func(c context.Context) (store.StepResult, error) { return attempt(c, n) })
		if err == nil {
			res.Attempt = n
			return res
		}
		if n >= tries || !wire.Retryable(err) {
			return failureOf(err, n)
		}
		if waited := r.backoff(ctx, a.step, n); waited != nil {
			return interrupted(err, waited, n)
		}
	}
}

func (r *runner) backoff(ctx context.Context, s *plan.Step, done int) error {
	return stepplan.Backoff(ctx, r.e.options.Clock.Sleep, s, done)
}

func failureOf(err error, attempt int) store.StepResult {
	return store.StepResult{
		Status: events.StatusFailed, Attempt: attempt, Error: err.Error(), Untrusted: grant.StatedUntrusted(err),
		Unreachable: errors.Is(err, wire.ErrUnreachable), CutOff: errors.Is(err, context.Canceled),
	}
}

// waitLength is how long a wait lasts: at most a short while in fakes mode.
func (r *runner) waitLength(d time.Duration) time.Duration {
	return stepplan.WaitLength(r.e.options.Mode == ModeFakes, d)
}

// runSlowTool runs a slow tool as any tool, its call carrying a ticket open until the step's deadline; a body that
// parked leaves the step waiting on that ticket (D-01M7Q8MN8KGC4SSQXW7TCZ3NQG). A write settles its operation when the
// job started, so a resumed run never starts it again (D-01M7Q9FB73RMCTPKHSGCHXTHJ1).
func (r *runner) runSlowTool(ctx context.Context, a at) store.StepResult {
	now := r.e.options.Clock.Now()
	ticketed, call := slowtool.WithTicket(ctx, r.e.options.Tickets, r.run.ID, a.path, now, a.step.Deadline.Value)
	return checkback.Mark(call.Park(r.runTool(ticketed, a)), r.owner(), a.step.CheckBack.Value, now)
}

func (e *Engine) answering() slowtool.Answering {
	return slowtool.Answering{
		Store: e.options.Store, Now: e.options.Clock.Now, Free: e.runs.Free, Drive: e.resume,
		Failed: func(runID string, err error) {
			e.failedLater(runID, "a held ticket answer could not be given to its run", err)
		},
		Keeps: e.control.Keeps,
		Deliver: func(runID, event string, payload any) error {
			_, err := e.Deliver(Delivery{Event: event, RunID: runID, Payload: payload})
			return err
		},
		Early: e.Deliver,
	}
}

// AnswerCallback takes a model callback's answer, fetched by the response id its AI step saved, through first answer
// wins; the ticket route never reaches it.
func (e *Engine) AnswerCallback(ref tickets.Ref, payload any) (bool, error) {
	return e.answering().Callback(ref, payload)
}

// AnswerTicket takes an answer posted to a slow tool's ticket: checked against the tool's output schema, the first is
// kept and becomes the step's output, marked untrusted, and the run goes on from its record.
func (e *Engine) AnswerTicket(ref tickets.Ref, payload any) (bool, error) {
	return e.answering().Answer(ref, payload)
}

// UseSlowTools gives slow tool calls their ticket addresses and makes each run's lock take its store lease too. The
// guard calls it once, before any run is driven.
func (e *Engine) UseSlowTools(mint slowtool.Minter, leases *runlock.Leases) {
	e.options.Tickets = mint
	e.runs.Leased(leases)
	e.options.Store = e.runs.Guard(e.options.Store)
}

// watchCeiling emits work.near_ceiling once when a step's attempt is still running 80 percent of the way to the ceiling
// of its invocation or its time profile (B18), with the time left; it never fails the run, and a server with no
// profile has no ceiling. The function it gives ends the watch when the attempt ends.
func (r *runner) watchCeiling(a at, attempt int) func() {
	stretch := r.stretch
	if stretch.IsZero() {
		stretch = r.e.options.Clock.Now()
	}
	w, ok := slice.CeilingOf(r.e.started, r.e.options.InvocationEnd, stretch, r.top.Profile)
	if !ok {
		return func() {}
	}
	return w.Watch(r.e.options.Clock, func(left time.Duration) {
		r.custom(a, events.NameWorkNearCeiling, map[string]any{
			keyStep: ref(a), keyAttempt: attempt, "timeLeftMs": left.Milliseconds(),
		})
	})
}
