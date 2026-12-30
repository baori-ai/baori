package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/engine/branchrun"
	"github.com/baori-ai/baori/runtime/internal/engine/check"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/handover"
	"github.com/baori-ai/baori/runtime/internal/engine/inputcheck"
	"github.com/baori-ai/baori/runtime/internal/engine/keptline"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

func kindTable() map[string]kind {
	return map[string]kind{
		plan.KindTool:      {mapped: true, leaf: (*runner).runGrantedTool},
		plan.KindCode:      {mapped: true, leaf: (*runner).runCode},
		plan.KindAI:        {mapped: true, leaf: (*runner).runAI},
		plan.KindGate:      {ownCondition: true, leaf: (*runner).runGate},
		plan.KindApproval:  {mapped: true, ownCondition: true, leaf: (*runner).runApproval},
		plan.KindNotify:    {mapped: true, leaf: (*runner).runNotify},
		plan.KindWait:      {leaf: (*runner).runWait},
		plan.KindWaitFor:   {leaf: (*runner).runWaitFor},
		plan.KindSequence:  {group: (*runner).runSequence},
		plan.KindParallel:  {group: (*runner).runParallel},
		plan.KindEach:      {group: (*runner).runLoop},
		plan.KindReduce:    {group: (*runner).runLoop},
		plan.KindResearch:  {group: (*runner).runResearch},
		plan.KindAgent:     {mapped: true, group: (*runner).runAgent, announce: (*runner).announceAgent},
		plan.KindMemory:    {leaf: (*runner).runMemory},
		plan.KindKnowledge: {leaf: (*runner).runKnowledge},
	}
}

func (r *runner) runMemory(ctx context.Context, a at) store.StepResult {
	return keptline.Memory(ctx, r.kept(a))
}

func (r *runner) runKnowledge(ctx context.Context, a at) store.StepResult {
	return keptline.Knowledge(ctx, r.kept(a))
}

// kept gives a memory or knowledge line what it needs of the run it runs in.
func (r *runner) kept(a at) keptline.Host {
	w := r.worker()
	return keptline.Host{
		Step: a.step, Path: a.path, Plan: r.planAround(a.path), Agent: r.top.Agent, Version: r.top.Version,
		RunID: r.run.ID, Live: r.e.options.Mode == ModeLive, Scope: a.frame.scope, Ref: ref(a),
		Memory: r.e.options.Memory, Knowledge: r.e.options.Knowledge, Hidden: r.hidden, Logger: r.e.options.Logger,
		Now: r.e.options.Clock.Now, Map: w.Map, Fake: w.Fake, Report: w.Report,
		Retry: func(ctx context.Context, attempt keptline.Attempt) store.StepResult {
			return r.retrying(ctx, a, func(ctx context.Context, _ int) (store.StepResult, error) { return attempt(ctx) })
		},
		Refuse:     func(err error) store.StepResult { return failureOf(err, 0) },
		Emit:       func(name string, value map[string]any) { r.custom(a, name, value) },
		TagSubject: r.e.options.Store.TagSubject, Fail: r.fail, Meter: modelHost{r: r, a: a},
	}
}

func (r *runner) runTool(ctx context.Context, a at) store.StepResult {
	if a.step.Access == plan.AccessWrite {
		return r.runWrite(ctx, a)
	}
	return r.runRead(ctx, a)
}

func (r *runner) runRead(ctx context.Context, a at) store.StepResult {
	if refused, held := r.readHeldToASkip(ctx, a); held {
		return refused
	}
	return r.retrying(ctx, a, func(ctx context.Context, attempt int) (store.StepResult, error) {
		call := stepplan.ToolCallID(a.path, attempt)
		r.emitToolCall(a, call)
		answer, err := r.execute(ctx, a, try{attempt: attempt})
		if err != nil {
			return store.StepResult{}, err
		}
		r.emitToolResult(a, call, answer.Output)
		return stepplan.DoneWith(answer.Output, answer), nil
	})
}

// try says which attempt of a step a call is, and under which operation id when it is a write.
type try struct {
	attempt   int
	operation string
}

// execute runs the body of a step, and leaves the event of a connector tool that answered or that was tried and
// gave no usable answer. A call the guard refused before anything left has its event already.
func (r *runner) execute(ctx context.Context, a at, t try) (wire.ExecuteResponse, error) {
	if !grant.IsConnector(a.step) {
		defer r.watchCeiling(a, t.attempt)()
		return r.sendOut(ctx, a, t)
	}
	answer, err := r.sendOut(ctx, a, t)
	r.call(a).Ended(answer, err)
	return answer, err
}

// call is a connector tool step's call as the grant package makes it and tells the audit trail of it.
func (r *runner) call(a at) grant.Call {
	return grant.Call{
		Step: a.step, Input: a.input, Ref: ref(a), Tools: r.e.options.Tools, Connector: r.e.options.Connector,
		Live: r.e.options.Mode == ModeLive,
		Tell: func(value map[string]any) { r.custom(a, events.NameConnectorCalled, value) },
	}
}

func (r *runner) sendOut(ctx context.Context, a at, t try) (wire.ExecuteResponse, error) {
	if r.e.options.Mode == ModeLive && grant.IsConnector(a.step) {
		acting := connector.WithActor(connector.WithOperation(ctx, t.operation), r.run.Actor)
		return r.call(a).Send(builtin.WithCaller(acting, r.builtinCaller()))
	}
	if err := r.heldOnFakes(a); err != nil {
		return wire.ExecuteResponse{}, err
	}
	return r.contexts.Execute(ctx, r.held(), a.frame.scope, r.worker(), wire.ExecuteRequest{
		Agent: r.top.Agent, Path: plan.StepPathOf(a.path), Input: a.input,
		Attempt: t.attempt, OperationID: t.operation, Person: r.run.Actor.Person(),
	})
}

// heldOnFakes asks the sign-ins, on fakes, whether a connector tool step may call the worker for the run's person. A
// refusal is the guard's own stated failure, with its refused event, never retried, so the step fails at attempt 1
// and the worker sees nothing.
func (r *runner) heldOnFakes(a at) error {
	held := r.e.options.SignIns
	if held == nil || r.e.options.Mode != ModeFakes || !grant.IsConnector(a.step) {
		return nil
	}
	tenant, actor := connector.ActorOf(connector.WithActor(context.Background(), r.run.Actor))
	if actor == "" {
		return nil
	}
	if err := held.Held(a.step.Connection, tenant, actor); err != nil {
		r.call(a).Refused(err)
		return &grant.Stated{Message: err.Error(), Refused: true}
	}
	return nil
}

func (r *runner) emitToolCall(a at, call string) {
	for _, event := range stepplan.ToolCallEvents(call, ref(a), a.step, r.shownInput(a)) {
		r.emit(a, event)
	}
}

func (r *runner) emitToolResult(a at, call string, output any) {
	r.emit(a, stepplan.ToolResultEvent(call, "msg_"+r.e.options.IDs.Hex(stepplan.SpanSize), output))
}

func (r *runner) runCode(ctx context.Context, a at) store.StepResult {
	return r.retrying(ctx, a, func(ctx context.Context, attempt int) (store.StepResult, error) {
		answer, err := r.execute(ctx, a, try{attempt: attempt})
		if err != nil {
			return store.StepResult{}, err
		}
		output, err := stepplan.Unwrap(a.step, answer.Output)
		if err != nil {
			return store.StepResult{}, err
		}
		return stepplan.DoneWith(output, answer), nil
	})
}

func (r *runner) runAI(ctx context.Context, a at) store.StepResult {
	if r.e.options.Models != nil {
		return r.runModel(ctx, a)
	}
	return r.retrying(ctx, a, func(ctx context.Context, _ int) (store.StepResult, error) {
		answer, err := r.worker().Fake(ctx, wire.FakeRequest{
			Agent: r.top.Agent, Path: plan.StepPathOf(a.path), Step: a.step.Step, Input: a.input,
		})
		if err != nil {
			return store.StepResult{}, err
		}
		if err := checkAgainst(a.step.Output, answer.Output); err != nil {
			return store.StepResult{}, fmt.Errorf("step %s: %w", a.path, err)
		}
		output, err := stepplan.Unwrap(a.step, answer.Output)
		if err != nil {
			return store.StepResult{}, err
		}
		return store.StepResult{Status: events.StatusDone, Output: output, Cost: answer.Cost}, nil
	})
}

// checkAgainst validates a value against a schema from the plan; a plan with no schema there checks nothing.
func checkAgainst(rawSchema json.RawMessage, value any) error {
	return inputcheck.Against(rawSchema, value)
}

func (r *runner) runGate(ctx context.Context, a at) store.StepResult {
	holds, failure := r.conditionHolds(ctx, a)
	if failure != nil {
		return *failure
	}
	if holds {
		return store.StepResult{Status: events.StatusDone, Attempt: 1, Output: map[string]any{"passed": true}}
	}
	action := stepplan.OtherwiseOrStop(a.step)
	r.custom(a, events.NameGateStopped, map[string]any{keyStep: ref(a), "action": action})
	return store.StepResult{Status: events.StatusStopped, Attempt: 1, StoppedBy: ref(a)}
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
	if outcome.kind == flowFail && r.gateNeverReached(childrenOf(a.step), a.path) {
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

func (r *runner) runNotify(ctx context.Context, a at) store.StepResult {
	preview := ""
	res := r.retrying(ctx, a, func(ctx context.Context, attempt int) (store.StepResult, error) {
		answer, err := r.execute(ctx, a, try{attempt: attempt})
		preview = answer.Preview
		return store.StepResult{Status: events.StatusDone}, err
	})
	if res.Status != events.StatusDone {
		return res
	}
	text := a.step.Text
	if text == "" {
		text = preview
	}
	sent := r.tellChannels(a, a.step.Via, text)
	res.Output = map[string]any{"sent": sent}
	return res
}

// tellChannels writes one outbox message per channel and emits notify.sent for each.
func (r *runner) tellChannels(a at, via map[string]any, text string) []any {
	sent := make([]any, 0, len(via))
	for _, channel := range r.saveOutbox(via, a.path, text) {
		to, _ := via[channel].(string)
		r.custom(a, events.NameNotifySent, map[string]any{
			keyStep: ref(a), "channel": channel, "to": to, "preview": text, "outbox": true,
		})
		sent = append(sent, channel)
	}
	return sent
}

// outboxOnly leaves out of an approval's via the keys that name an approval channel's connection: those show a card
// there instead, so they are no outbox target.
func (r *runner) outboxOnly(via map[string]any) map[string]any {
	if r.e.options.Channels == nil {
		return via
	}
	return handover.OutboxOnly(via, r.e.options.Channels.Holds)
}

// heldToTheLineOfASkip holds a read fallback's whole input to the line of each upper check that cleared a skip of the
// write it falls back from. Nobody answered that skip, so a field of the fallback's own has only the line to answer
// to. A fallback under an approval a person answered is left to what the person approved.
func (w *writer) heldToTheLineOfASkip(origin string) error {
	for _, path := range w.r.approvalsBinding(origin) {
		approval, _ := w.r.result(path)
		judged := check.SkippedCheck(w.r.stepAt(path))
		if approval.Binding == nil || !approval.Binding.Skipped || judged == nil {
			continue
		}
		if err := check.SkipCrossed(path, judged, w.a.input); err != nil {
			return err
		}
	}
	return nil
}

// readHeldToASkip holds a read step under a write's path to the line of a skip of that write, as a write fallback is
// held. A fallback under an approval a person answered is left to what the person approved.
func (r *runner) readHeldToASkip(ctx context.Context, a at) (store.StepResult, bool) {
	w := &writer{r: r, a: a}
	for origin := parentPath(a.path); origin != ""; origin = parentPath(origin) {
		if err := w.heldToTheLineOfASkip(origin); err != nil {
			return w.refuse(ctx, events.NameApprovalRefused, err.Error(), 1), true
		}
	}
	return store.StepResult{}, false
}

// shownInput is the input of a step as an event may carry it, with no value a connector tool marks secret.
func (r *runner) shownInput(a at) any {
	return grant.ShownInput(r.e.options.Tools, a.step, a.input)
}

// HandleBranch is the keyed handler of a branch wake (wakes.BranchPrefix): it runs one branch of a parallel group in
// this invocation, as branchrun.Handle says.
func (e *Engine) HandleBranch(ctx context.Context, name string) error {
	return branchrun.Handle(ctx, name, e.open)
}

// Drive replays the run's top-level steps from their saved results up to the one that holds the group, and runs that
// one, which reaches the focused branch alone.
func (a acting) Drive(ctx context.Context, group string) {
	head, _, _ := strings.Cut(group, ".")
	r := a.r
	top := frame{scope: r.newScope(r.run.Input, r.top.UntrustedInput(r.run.Input)), parent: r.run.RootSpan}
	for i := range r.top.Steps {
		s := &r.top.Steps[i]
		outcome := r.runStep(ctx, at{step: s, path: s.ID, key: s.ID, frame: top})
		if s.ID == head || outcome.kind != flowNext {
			return
		}
	}
}
