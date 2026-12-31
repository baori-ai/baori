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
	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/engine/restore"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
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

// Unread leaves the group to the next invocation, which reads the ends of its branches again.
func (b branching) Unread(ctx context.Context, err error) flow {
	b.r.e.failedLater(b.r.run.ID, siblingsUnread, err)
	return b.r.boundary(ctx, b.a).Ended(splitForTime())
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

func isEnding(outcome flow) bool {
	return outcome.kind == flowFail || outcome.kind == flowStop
}

func isPaused(outcome flow) bool {
	return outcome.kind == flowPause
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
		Split: splitForTime(),
	}
	if w := branchrun.WatchOf(ctx); w != nil {
		options.Stop = flow{kind: flowFail, cutOff: true, message: branchrun.StoppedBySibling}
		options.Stopped = func() (bool, error) { return r.siblingsRead(w.Ended()) }
	}
	return groupsplit.New(options)
}

// splitForTime pauses the run to go on in the next invocation.
func splitForTime() flow {
	return flow{kind: flowPause, status: store.RunRunning, message: groupsplit.Marker}
}

// siblingsUnread is what is logged when a group goes on in the next invocation, as it cannot tell yet what its branches
// did.
const siblingsUnread = "a parallel group goes on later, as the ends of its branches cannot be read"

// siblingsRead passes on whether a sibling ended the group, logging a read that failed.
func (r *runner) siblingsRead(ended bool, err error) (bool, error) {
	r.e.failedLater(r.run.ID, siblingsUnread, err)
	return ended, err
}

// siblingStop is what a branch gives at a child boundary once a sibling ended its group, or while that cannot be read;
// nothing when it goes on.
func (r *runner) siblingStop(ctx context.Context) flow {
	ended, err := r.siblingsRead(branchrun.Stopped(ctx))
	switch {
	case ended:
		return flow{kind: flowFail, cutOff: true, message: branchrun.StoppedBySibling}
	case err != nil:
		return splitForTime()
	}
	return flow{}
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

// stopFailed stops the run for a failed step whose line says what to do otherwise. A line that hands over tells the
// team first, and the saved result keeps that, so a run read again after a resume tells nobody twice.
func (r *runner) stopFailed(a at, res store.StepResult) flow {
	ended := handover.Ended{Run: r.run.ID, Agent: r.top.Agent, Title: titleOf(a)}
	if text, hands := handover.Failed(a.step, res, ended); hands {
		r.tellTeam(a, a.step.Otherwise, text)
		told := res
		told.HandedOver = true
		r.save(a.path, told)
	}
	return flow{kind: flowStop, stoppedBy: ref(a), message: res.Error}
}

func (r *runner) runSequence(ctx context.Context, a at) flow {
	inner := frame{scope: a.frame.scope, prefix: a.path, parent: a.span, fence: a.frame.fence}
	return r.runSteps(ctx, inner, a.step.Steps)
}

// runGroup runs a step made of other steps. Its saved running marker keeps STEP_STARTED to once across a pause.
func (r *runner) runGroup(ctx context.Context, a at, entry kind) flow {
	current := a
	early, proceed := r.enterGroup(ctx, &current, entry)
	if !proceed {
		return r.conclude(ctx, current, early)
	}
	outcome := entry.group(r, ctx, current)
	if outcome.kind == flowPause || outcome.code == codeStore {
		return outcome
	}
	if outcome.kind == flowFail && restore.GateNeverReached(r.result, a.step, a.path) {
		outcome.gateUnread = true
	}
	return r.conclude(ctx, current, groupResult(outcome))
}

func (r *runner) enterGroup(ctx context.Context, a *at, entry kind) (store.StepResult, bool) {
	if saved, resumed := r.result(a.path); resumed {
		a.span = saved.SpanID
		a.started = saved.Started
		a.input = saved.Input
		return store.StepResult{}, true
	}
	early, proceed := r.begin(ctx, a, entry)
	if !proceed {
		return early, false
	}
	r.save(a.path, store.StepResult{
		Status: store.StepRunning, Attempt: 1, Input: a.input, SpanID: a.span, Started: a.started,
	})
	if entry.announce != nil {
		entry.announce(r, *a)
	}
	return store.StepResult{}, true
}

func groupResult(outcome flow) store.StepResult {
	res := store.StepResult{
		Status: events.StatusDone, Attempt: 1, Error: outcome.message, Output: outcome.output, CutOff: outcome.cutOff,
	}
	if outcome.kind == flowStop {
		res.Status = events.StatusStopped
		res.StoppedBy = outcome.stoppedBy
	}
	if outcome.kind == flowFail {
		res.Status = events.StatusFailed
		res.Unreachable = outcome.code == codeWorker
		res.GateUnread = outcome.gateUnread
	}
	if outcome.refused {
		res.Status = store.StepRefused
	}
	return res
}
