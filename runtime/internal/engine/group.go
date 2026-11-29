package engine

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/engine/approved"
	"github.com/baori-ai/baori/runtime/internal/engine/branchrun"
	"github.com/baori-ai/baori/runtime/internal/engine/cards"
	"github.com/baori-ai/baori/runtime/internal/engine/fence"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/groupsplit"
	"github.com/baori-ai/baori/runtime/internal/engine/handover"
	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/engine/restore"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// runParallel runs a parallel group's children at once, each branch in this invocation or, where the invocation seam
// is present, in its own (branchrun.Parallel).
func (r *runner) runParallel(ctx context.Context, a at) flow {
	return branchrun.Parallel[flow](ctx, branching{acting: acting{r}, a: a, f: r.parallelFrame(a)})
}

// branching is a parallel group as branchrun runs it: its run, the group, and the frame its children run in.
type branching struct {
	acting
	a at
	f frame
}

func (b branching) At() (string, *plan.Step) { return b.a.path, b.a.step }

func (b branching) Fence() *fence.Fence { return b.f.fence }

func (b branching) Ends(o flow) bool { return o.kind == flowFail || o.kind == flowStop }

func (b branching) SplitForTime(o flow) bool { return isPaused(o) && o.status == store.RunRunning }

func (b branching) Child(ctx context.Context, i int) flow { return b.r.runStep(ctx, b.child(i)) }

func (b branching) Away() flow {
	return flow{kind: flowPause, status: store.RunRunning, message: branchrun.AwayMarker}
}

func (b branching) Settle(ctx context.Context, i int, outcome flow, work *listening.Siblings) flow {
	return b.r.untilSiblingsEnd(ctx, b.child(i), outcome, work)
}

func (b branching) Joined(ctx context.Context, all []flow) flow {
	return b.r.boundary(ctx, b.a).Ended(merged(all))
}

func (b branching) child(i int) at {
	s := &b.a.step.Steps[i]
	return at{step: s, path: plan.Join(b.a.path, s.ID), key: s.ID, frame: b.f}
}

// runLoop goes through an each or a reduce step's list. The loop package drives the items in their lanes; each item
// runs the inner steps here, as any group runs its children, under <loop>/<item key> with the item as c.item. The
// first item that fails, stops or parks ends the loop with what it ended with.
func (r *runner) runLoop(ctx context.Context, a at) flow {
	boundary, ended := r.boundary(ctx, a), &groupsplit.First[flow]{}
	host := loop.Host{
		Step: a.step, Scope: a.frame.scope, Path: a.path,
		Lanes: r.e.options.Lanes.Cap(r.slices().LanesAllowed(
			slice.LoopRef{Path: a.path, InOrder: a.step.Kind != plan.KindEach}, slice.LaneSignals{ItemsLeft: -1})),
		Order: r.e.options.Lanes.Order(), PageSize: r.e.options.PageSize,
		RunItem: func(ctx context.Context, prefix string, own *scope.Scope) bool {
			inner := frame{scope: own, prefix: prefix, parent: a.span, fence: a.frame.fence}
			return ended.Next(groupsplit.Run(boundary, func() flow { return r.runSteps(ctx, inner, a.step.Steps) }))
		},
	}
	release, err := r.checkpointed(ctx, a, &host)
	if err != nil {
		return flow{kind: flowFail, message: err.Error()}
	}
	err = r.pagedSource(a, &host)
	var output any
	if err == nil {
		output, _, err = loop.Drive(ctx, host)
	}
	handedOver := release()
	last, stopped := ended.Ended()
	switch {
	case handedOver && err == nil && !stopped:
		return r.continueNext()
	case err != nil:
		return flow{kind: flowFail, message: err.Error()}
	case stopped:
		return boundary.Ended(last)
	}
	return flow{output: output}
}

// merged picks what a group's children mean together, reading them in plan order and never by which finished first: an
// unknown write parks the run whatever its siblings did, then a gate's false, then a gate that gave no answer, then the
// first other ending. A child the group itself cut off did not end the group, so its sentence comes only when no child
// ended it for a reason of its own. A sibling waiting for a person only matters when nothing ended the group.
func merged(outcomes []flow) flow {
	for _, wanted := range []func(flow) bool{isParked, isGateFalse, isGateUnread, isOwnEnding, isEnding, isPaused} {
		if i := slices.IndexFunc(outcomes, wanted); i >= 0 {
			return outcomes[i]
		}
	}
	return flow{}
}

func isParked(outcome flow) bool {
	return outcome.kind == flowPause && outcome.status == events.StatusParked
}

func isGateFalse(outcome flow) bool {
	return outcome.kind == flowStop && outcome.stoppedBy != nil && outcome.stoppedBy.Kind == plan.KindGate
}

func isGateUnread(outcome flow) bool {
	return outcome.gateUnread
}

func isOwnEnding(outcome flow) bool {
	return isEnding(outcome) && !outcome.cutOff
}

// markCutOff carries the mark of a result cut off by a cancel, or kept from starting by a sibling, onto its flow.
func markCutOff(outcome flow, res store.StepResult) flow {
	marked := outcome
	marked.cutOff = outcome.cutOff || res.CutOff
	return marked
}

// interrupted is a failure a retry would have had another go at, had a cancel not ended the wait for it. The error is
// the step's own, and the cancel is why it stands.
func interrupted(err, waited error, attempt int) store.StepResult {
	res := failureOf(err, attempt)
	res.CutOff = res.CutOff || errors.Is(waited, context.Canceled)
	return res
}

func isEnding(outcome flow) bool {
	return outcome.kind == flowFail || outcome.kind == flowStop
}

func isPaused(outcome flow) bool {
	return outcome.kind == flowPause
}

// gateNeverReached tells whether a group that failed left a gate behind. Nothing can say that gate would have passed,
// so the run fails as it does for a gate that gave no answer, and no optional, continue or fallback carries past it.
func (r *runner) gateNeverReached(steps []plan.Step, prefix string) bool {
	for i := range steps {
		if r.leftAGate(&steps[i], plan.Join(prefix, steps[i].ID)) {
			return true
		}
	}
	return false
}

// leftAGate judges one step. A gate under a skipped step does not count, and neither does one only in a fallback that
// had no reason to run.
func (r *runner) leftAGate(s *plan.Step, path string) bool {
	res, ran := r.result(path)
	if ran && res.Status == events.StatusSkipped {
		return false
	}
	if (s.Kind == plan.KindGate && !ran) || r.gateNeverReached(childrenOf(s), path) {
		return true
	}
	return s.OrUse != nil && ran && hasFailed(res.Status) && r.leftAGate(s.OrUse, plan.Join(path, s.OrUse.ID))
}

// parallelFrame is where a group's children run. It reads their saved results, so a group entered again on a resume
// knows at once that one ended it.
func (r *runner) parallelFrame(a at) frame {
	f := fence.New(a.frame.fence)
	steps := a.step.Steps
	for i := range steps {
		s := &steps[i]
		res, ran := r.result(plan.Join(a.path, s.ID))
		if ran && branchrun.EndsGroup(s, res) {
			f.Raise(s.ID)
		}
	}
	return frame{scope: a.frame.scope, prefix: a.path, parent: a.span, fence: f}
}

// boundary is a group's child boundaries in this invocation, where it splits for time as the top level does (OQ10),
// and where a branch whose sibling in its own invocation ended the group stops.
func (r *runner) boundary(ctx context.Context, a at) *groupsplit.Boundary[flow] {
	options := groupsplit.Options[flow]{
		End: r.e.options.InvocationEnd, Now: r.e.options.Clock.Now, Arm: r.continueNext, Top: r.top, Path: a.path,
		Split: flow{kind: flowPause, status: store.RunRunning, message: groupsplit.Marker},
	}
	if w := branchrun.WatchOf(ctx); w != nil {
		options.Stopped, options.Stop = w.Ended, flow{kind: flowFail, cutOff: true, message: branchrun.StoppedBySibling}
	}
	return groupsplit.New(options)
}

// restoreSteps puts back the keys the children of a failed group left, at any depth, from their saved results.
func (r *runner) restoreSteps(sc *scope.Scope, prefix string, steps []plan.Step) {
	restore.Steps(sc, r.result, prefix, steps)
}

func (r *runner) announceAgent(a at) {
	r.custom(a, events.NameAgentStarted, map[string]any{
		"agent": a.step.Agent, "version": a.step.Plan.Version, keyStep: ref(a),
	})
}

// runAgent runs a sub-agent's inline plan in a context of its own, under the agent step's path.
func (r *runner) runAgent(ctx context.Context, a at) flow {
	untrusted := a.step.Plan.UntrustedInput(a.input)
	if a.frame.scope.ReadsUntrusted(a.reads) {
		untrusted = []string{plan.InputRoot}
	}
	child := r.newScope(a.input, untrusted)
	f, boundary := frame{scope: child, prefix: a.path, parent: a.span, fence: a.frame.fence}, r.boundary(ctx, a)
	outcome := groupsplit.Steps(boundary, a.step.Plan.Steps, func(one []plan.Step) flow { return r.runSteps(ctx, f, one) })
	if outcome.kind == flowPause {
		return boundary.Ended(outcome)
	}
	if outcome.kind == flowNext {
		output, err := r.output(ctx, outputOf{plan: a.step.Plan, path: a.path, scope: child})
		if err != nil {
			outcome = failureFlow(err)
		}
		outcome.output = output
	}
	r.custom(a, events.NameAgentFinished, map[string]any{
		"agent": a.step.Agent, keyOutcome: agentOutcome(outcome), keyStep: ref(a),
	})
	return outcome
}

func agentOutcome(outcome flow) string {
	if outcome.kind == flowStop {
		return events.OutcomeStopped
	}
	if outcome.kind == flowFail {
		return events.OutcomeFailed
	}
	return events.OutcomeCompleted
}

// besideInParallel tells whether the nearest group holding both steps is a parallel one, so neither waits for the
// other. A step's own fallback is not beside it: it runs only after the step has ended.
func (r *runner) besideInParallel(one, other string) bool {
	return planpath.BesideInParallel(r.top, one, other)
}

// planAround is the plan a step belongs to: the nearest sub-agent above it, or the top plan. A sub-agent's tools run
// on that sub-agent's own grants.
func (r *runner) planAround(path string) *plan.Plan {
	return planpath.Around(r.top, path)
}

// slowWorker carries a slow step's ticket on its call and shows a parked answer as the parked marker.
type slowWorker struct{ Worker }

func (w slowWorker) Execute(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	return slowtool.Execute(ctx, w.Worker, req)
}

// runGrantedTool refuses a tool step whose connection its plan does not grant, before any call to the worker, so the
// tool never runs. Every other tool step runs as before.
func (r *runner) runGrantedTool(ctx context.Context, a at) store.StepResult {
	if err := r.toolRefusal(a); err != nil {
		r.call(a).Refused(err)
		return failureOf(err, 0)
	}
	if a.step.Slow {
		return r.runSlowTool(ctx, a)
	}
	return r.runTool(ctx, a)
}

// toolRefusal says why a tool step may not run: its plan does not grant its connection, or in live mode it names a
// host its connection does not hold or a connector tool the build did not compile for it.
func (r *runner) toolRefusal(a at) error {
	if err := grant.Refusal(r.planAround(a.path), a.step); err != nil {
		return err
	}
	if r.e.options.Mode != ModeLive {
		return nil
	}
	return grant.LiveRefusal(r.e.options.Connections, r.e.options.Tools, a.step, a.input, r.e.options.Connector)
}

// changedWithoutOrder gives the reason an approval is asked whatever its condition says: an earlier answer changed a
// field of the same write that has no order, so a condition that read the value before cannot be trusted
// (D-01M7B22RP1XPJSEPN2X3TPRGJT). Empty when no earlier answer did.
func (r *runner) changedWithoutOrder(a at) string {
	if a.step.Binds == "" {
		return ""
	}
	path := r.boundPath(a)
	if path == "" {
		return ""
	}
	return approved.Unordered(r.approvalsOf(path))
}

// handOver tells the team a gate handed its run to: an outbox message to the team, by the action's via when it names
// one, and a note through the approval channels to each person the approvers file gives the team's role.
func (r *runner) handOver(a at, action *plan.FailureAction) {
	r.tellTeam(a, action, handover.Text(r.run.ID, r.top.Agent, action.To, titleOf(a)))
}

// titleOf names a step by its title, or by its path when it has none.
func titleOf(a at) string {
	if a.step.Title != "" {
		return a.step.Title
	}
	return a.path
}

// tellTeam gives the team a hand-over says the run is handed to its sentence: an outbox message, and a note to each of
// its people on the channel connections they hold.
func (r *runner) tellTeam(a at, action *plan.FailureAction, text string) {
	r.saveOutbox(handover.Outbox(r.outboxOnly(action.Via), action.To), a.path, text)
	holders, lists := r.e.options.Approvers.(Holders)
	if r.e.options.Channels == nil || !lists {
		return
	}
	people, err := holders.Holding(action.To)
	if err != nil {
		r.e.options.Logger.Warn("the approvers file could not name the team a gate handed its run to",
			slog.String("runId", r.run.ID), slog.String("team", action.To), slog.Any("error", err))
		return
	}
	shown := cards.Shown{RunID: r.run.ID, Step: ref(a), Trace: r.stepTrace(a)}
	for _, via := range handover.People(people) {
		note := ChannelNote{
			Kind: NoteHandedOver, Approval: store.Approval{RunID: r.run.ID}, Agent: r.top.Agent, Title: text, Via: via,
		}
		r.e.options.Channels.Send(note, func(sent []CardSent) { r.e.cardRecorder().Record(shown, sent) })
	}
}

// retryExpired tells whether a slow step that failed as its ticket deadline passed has tries left, and gives it set to
// run its next attempt, which mints a new ticket with a fresh deadline (D-01M7QMHPZGG0RRYBM7ZX4PZ9MH).
func (r *runner) retryExpired(a at, saved store.StepResult) (at, bool) {
	if !slowtool.Retries(a.step, saved, stepplan.Tries(a.step)) {
		return a, false
	}
	next := a
	next.expired = &saved
	return next, true
}

// firstTry is the attempt a run of a step starts at: the one after the expired attempt it retries, else the first.
func (a at) firstTry() int {
	if a.expired == nil {
		return 1
	}
	return a.expired.Attempt + 1
}

// operationOf gives the operation id a write goes under: a slow write retried after its ticket deadline is always sent
// again under its first attempt's id, so the provider sees the same idempotency key (D-01M7QNBW9XK6R6CKEE9BFNMWA6).
func (r *runner) operationOf(a at) string {
	if a.expired != nil && a.expired.Operation != "" {
		return a.expired.Operation
	}
	return r.operationFor(a.path)
}

// settledAgain tells whether an error only says the operation already has its answer, as a slow write retried after
// its ticket deadline expects: its first attempt settled the operation when the job started.
func (w *writer) settledAgain(err error) bool {
	return w.a.expired != nil && errors.Is(err, store.ErrSettled)
}

// stopFailed stops the run for a failed step whose line says what to do otherwise. A step whose ticket deadline passed
// and whose line hands over tells the team first; other failing steps keep their hand-over behaviour.
func (r *runner) stopFailed(a at, res store.StepResult) flow {
	if action := a.step.Otherwise; a.step.Slow && res.Expired && action.Action == plan.ActionHandOver && action.To != "" {
		r.tellTeam(a, action, handover.Expired(r.run.ID, r.top.Agent, action.To, titleOf(a), slowtool.ExpiredBy(res)))
	}
	return flow{kind: flowStop, stoppedBy: ref(a), message: res.Error}
}
