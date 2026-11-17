package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/engine/check"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/keptline"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/schema"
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
	if refused, held := r.readHeldToASkip(a); held {
		return refused
	}
	return r.retrying(ctx, a, func(ctx context.Context, attempt int) (store.StepResult, error) {
		call := toolCallID(a, attempt)
		r.emitToolCall(a, call)
		answer, err := r.execute(ctx, a, try{attempt: attempt})
		if err != nil {
			return store.StepResult{}, err
		}
		r.emitToolResult(a, call, answer.Output)
		return doneWith(answer.Output, answer), nil
	})
}

// try says which attempt of a step a call is, and under which operation id when it is a write.
type try struct {
	attempt   int
	operation string
}

// Connector makes the call of a tool on an mcp connection for the guard. An error that is a *connector.Failure is a
// stated failure; any other error leaves it unknown whether the server acted.
type Connector interface {
	Call(ctx context.Context, tool connections.Tool, input any) (any, error)
}

// guardStated is a failure the guard itself saw: the call did not leave, or the server answered that it did not act.
// It is not the worker's word, so live mode takes it as stated and a write that got it is known to have sent nothing.
type guardStated struct {
	message   string
	untrusted bool
	// refused marks a call the guard stopped before anything left, which has its own event already.
	refused bool
}

func (g *guardStated) Error() string {
	return g.message
}

// callConnector makes the call of a connector tool in live mode. The worker holds no key and sees no server, so it is
// never asked. The tool and the input are checked again here, as a retry may have mapped a new input.
func (r *runner) callConnector(ctx context.Context, a at) (wire.ExecuteResponse, error) {
	tool, err := grant.Tool(r.e.options.Tools, a.step)
	if err == nil {
		err = grant.InputRefusal(a.step.Tool, tool, a.input)
	}
	if err == nil {
		err = grant.Uncallable(r.e.options.Connector, r.e.options.Tools, a.step, a.input)
	}
	if err != nil {
		r.connectorRefused(a, err)
		return wire.ExecuteResponse{}, &guardStated{message: err.Error(), refused: true}
	}
	output, err := r.e.options.Connector.Call(ctx, tool, a.input)
	var failure *connector.Failure
	if errors.As(err, &failure) {
		return wire.ExecuteResponse{}, &guardStated{message: failure.Message, untrusted: failure.Untrusted}
	}
	if err != nil {
		return wire.ExecuteResponse{}, fmt.Errorf("%w: %w", wire.ErrNoAnswer, err)
	}
	return wire.ExecuteResponse{Output: output}, nil
}

// execute runs the body of a step, and leaves the event of a connector tool that answered or that was tried and
// gave no usable answer. A call the guard refused before anything left has its event already.
func (r *runner) execute(ctx context.Context, a at, t try) (wire.ExecuteResponse, error) {
	answer, err := r.sendOut(ctx, a, t)
	if !grant.IsConnector(a.step) {
		return answer, err
	}
	var stated *guardStated
	switch {
	case err == nil:
		r.connectorExecuted(a, answer)
	case !errors.As(err, &stated) || !stated.refused:
		r.connectorFailed(a)
	}
	return answer, err
}

func (r *runner) sendOut(ctx context.Context, a at, t try) (wire.ExecuteResponse, error) {
	if r.e.options.Mode == ModeLive && grant.IsConnector(a.step) {
		return r.callConnector(connector.WithActor(connector.WithOperation(ctx, t.operation), r.run.Actor), a)
	}
	return r.worker().Execute(ctx, wire.ExecuteRequest{
		Agent: r.top.Agent, Path: a.path, Input: a.input, Context: a.frame.scope.Snapshot(),
		Attempt: t.attempt, OperationID: t.operation, Person: r.run.Actor.Person(),
	})
}

func doneWith(output any, answer wire.ExecuteResponse) store.StepResult {
	return store.StepResult{Status: events.StatusDone, Output: output, Untrusted: answer.Untrusted, Cost: answer.Cost}
}

func toolCallID(a at, attempt int) string {
	return fmt.Sprintf("%s#%d", a.path, attempt)
}

func (r *runner) emitToolCall(a at, call string) {
	r.emit(a, events.Event{
		Type: events.TypeToolCallStart, ToolCallID: call, ToolCallName: a.step.Tool, Step: ref(a),
		Service: a.step.Service, Access: a.step.Access,
	})
	r.emit(a, events.Event{Type: events.TypeToolCallArgs, ToolCallID: call, Delta: asJSON(r.shownInput(a))})
	r.emit(a, events.Event{Type: events.TypeToolCallEnd, ToolCallID: call})
}

func (r *runner) emitToolResult(a at, call string, output any) {
	r.emit(a, events.Event{
		Type: events.TypeToolCallResult, ToolCallID: call, MessageID: "msg_" + r.e.options.IDs.Hex(spanSize),
		Role: "tool", Content: asJSON(output),
	})
}

func asJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "null"
	}
	return string(data)
}

func (r *runner) runCode(ctx context.Context, a at) store.StepResult {
	return r.retrying(ctx, a, func(ctx context.Context, attempt int) (store.StepResult, error) {
		answer, err := r.execute(ctx, a, try{attempt: attempt})
		if err != nil {
			return store.StepResult{}, err
		}
		output, err := unwrapOutput(a.step, answer.Output)
		if err != nil {
			return store.StepResult{}, err
		}
		return doneWith(output, answer), nil
	})
}

func (r *runner) runAI(ctx context.Context, a at) store.StepResult {
	if r.e.options.Models != nil {
		return r.runModel(ctx, a)
	}
	return r.retrying(ctx, a, func(ctx context.Context, _ int) (store.StepResult, error) {
		answer, err := r.worker().Fake(ctx, wire.FakeRequest{
			Agent: r.top.Agent, Path: a.path, Step: a.step.Step, Input: a.input,
		})
		if err != nil {
			return store.StepResult{}, err
		}
		if err := checkAgainst(a.step.Output, answer.Output); err != nil {
			return store.StepResult{}, fmt.Errorf("step %s: %w", a.path, err)
		}
		output, err := unwrapOutput(a.step, answer.Output)
		if err != nil {
			return store.StepResult{}, err
		}
		return store.StepResult{Status: events.StatusDone, Output: output, Cost: answer.Cost}, nil
	})
}

// checkAgainst validates a value against a schema from the plan; a plan with no schema there checks nothing.
func checkAgainst(rawSchema json.RawMessage, value any) error {
	if len(rawSchema) == 0 {
		return nil
	}
	compiled, err := schema.Compile("", rawSchema)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInput, err)
	}
	return validateWith(compiled, value)
}

// checkCompiled is checkAgainst with each schema compiled once and kept, for an agent's input and output, which every
// run of the agent checks again.
func (e *Engine) checkCompiled(rawSchema json.RawMessage, value any) error {
	if len(rawSchema) == 0 {
		return nil
	}
	held, found := e.schemas.Load(string(rawSchema))
	if !found {
		compiled, err := schema.Compile("", rawSchema)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInput, err)
		}
		held, _ = e.schemas.LoadOrStore(string(rawSchema), compiled)
	}
	compiled, _ := held.(*schema.Schema)
	return validateWith(compiled, value)
}

func validateWith(compiled *schema.Schema, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInput, err)
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return fmt.Errorf("%w: %w", ErrInput, err)
	}
	problems := compiled.Validate(decoded)
	if len(problems) == 0 {
		return nil
	}
	sentences := make([]string, 0, len(problems))
	for _, problem := range problems {
		sentences = append(sentences, problem.String())
	}
	return fmt.Errorf("%w: %s", ErrInput, strings.Join(sentences, "; "))
}

func (r *runner) runGate(ctx context.Context, a at) store.StepResult {
	holds, failure := r.conditionHolds(ctx, a)
	if failure != nil {
		return *failure
	}
	if holds {
		return store.StepResult{Status: events.StatusDone, Attempt: 1, Output: map[string]any{"passed": true}}
	}
	action := a.step.Otherwise
	if action == nil {
		action = &plan.FailureAction{Action: "stop"}
	}
	r.custom(a, events.NameGateStopped, map[string]any{keyStep: ref(a), "action": action})
	if action.Action == plan.ActionHandOver && action.To != "" {
		r.handOver(a, action)
	}
	return store.StepResult{Status: events.StatusStopped, Attempt: 1, StoppedBy: ref(a)}
}

// handOver tells the team a gate handed its run to: an outbox message to the team, by the action's via when it names
// one, and a note through the approval channels to each person the approvers file gives the team's role.
func (r *runner) handOver(a at, action *plan.FailureAction) {
	text := fmt.Sprintf("Run %s of %s is handed to %s: the gate %s did not hold.", r.run.ID, r.top.Agent, action.To,
		gateName(a))
	via := r.outboxOnly(action.Via)
	if len(via) == 0 {
		via = map[string]any{teamChannel: action.To}
	}
	r.saveOutbox(via, a.path, text)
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
	shown := cardsShown{runID: r.run.ID, step: ref(a), trace: r.stepTrace(a)}
	for _, name := range slices.Sorted(maps.Keys(people)) {
		via := map[string]any{}
		for connection, user := range people[name] {
			via[connection] = user
		}
		note := ChannelNote{
			Kind: NoteHandedOver, Approval: store.Approval{RunID: r.run.ID}, Agent: r.top.Agent, Title: text, Via: via,
		}
		r.e.options.Channels.Send(note, func(sent []CardSent) { r.e.recordCards(shown, sent) })
	}
}

// teamChannel is the outbox channel a hand-over goes to when its action names no via.
const teamChannel = "team"

func gateName(a at) string {
	if a.step.Title != "" {
		return a.step.Title
	}
	return a.path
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
	kept := map[string]any{}
	for key, to := range via {
		if !r.e.options.Channels.Holds(key) {
			kept[key] = to
		}
	}
	return kept
}

// tellCards tells the approval channels of a note, with the approval as the store holds it now. They show it away
// from the run's lock, and recordCards writes notify.sent for each card they report.
func (r *runner) tellCards(a at, kind string, given store.Approval) {
	if r.e.options.Channels == nil {
		return
	}
	approval := given
	if current, err := r.e.options.Store.Approval(given.ID); err == nil {
		approval = current
	}
	note := ChannelNote{
		Kind: kind, Approval: approval, Agent: r.top.Agent, Title: approvalText(a), Risk: r.top.Risk, Via: a.step.Via,
	}
	shown := cardsShown{runID: r.run.ID, step: ref(a), trace: r.stepTrace(a), approvalID: approval.ID}
	r.e.options.Channels.Send(note, func(sent []CardSent) { r.e.recordCards(shown, sent) })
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
		if field, value, crossed := check.CrossesLine(judged, w.a.input); crossed {
			return fmt.Errorf("the approval at %s was skipped, and the fallback's %s is %s, which crosses %s%s",
				path, check.FieldWords(field), check.ValueWords(value), check.LineMarker, check.Words(judged))
		}
	}
	return nil
}

// readHeldToASkip holds a read step under a write's path to the line of a skip of that write, as a write fallback is
// held. A fallback under an approval a person answered is left to what the person approved.
func (r *runner) readHeldToASkip(a at) (store.StepResult, bool) {
	w := &writer{r: r, a: a}
	for origin := parentPath(a.path); origin != ""; origin = parentPath(origin) {
		if err := w.heldToTheLineOfASkip(origin); err != nil {
			return w.refuse(events.NameApprovalRefused, err.Error(), 1), true
		}
	}
	return store.StepResult{}, false
}

// The fields of a connector.called value besides its step, and its three outcomes.
const (
	keyConnection   = "connection"
	keyTool         = "tool"
	keyAccess       = "access"
	keyHash         = "hash"
	keySource       = "source"
	outcomeExecuted = "executed"
	outcomeRefused  = "refused"
	outcomeFailed   = "failed"
)

// connectorValue names a connector tool for the audit trail: its connection, its grant name, read or write, and the
// hash the build compiled when the tools table holds the tool. It never carries an input or an answer.
func (r *runner) connectorValue(a at, outcome string) map[string]any {
	connection, _, _ := strings.Cut(a.step.Tool, "/")
	value := map[string]any{
		keyStep: ref(a), keyConnection: connection, keyTool: a.step.Tool, keyAccess: a.step.Access, keyOutcome: outcome,
	}
	if tool, ok := r.e.options.Tools.Find(a.step.Tool); ok && tool.Hash != "" {
		value[keyHash] = tool.Hash
	}
	return value
}

// connectorExecuted leaves the event of a connector tool that answered.
func (r *runner) connectorExecuted(a at, answer wire.ExecuteResponse) {
	value := r.connectorValue(a, outcomeExecuted)
	if source := grant.Source(r.e.options.Mode == ModeLive, answer.Source); source != "" {
		value[keySource] = source
	}
	r.custom(a, events.NameConnectorCalled, value)
}

// connectorFailed leaves the event of a connector tool that was tried and gave no usable answer: the far side said it
// did not act, its answer was refused, or no answer came, so a write may have been sent. The event carries no words
// of the failure, which are on the events of the step itself.
func (r *runner) connectorFailed(a at) {
	value := r.connectorValue(a, outcomeFailed)
	if r.e.options.Mode == ModeLive {
		value[keySource] = grant.SourceLive
	}
	r.custom(a, events.NameConnectorCalled, value)
}

// connectorRefused leaves the event of a connector tool the guard stopped before any call. A step on a tool the
// project wrote leaves none.
func (r *runner) connectorRefused(a at, err error) {
	if !grant.IsConnector(a.step) {
		return
	}
	value := r.connectorValue(a, outcomeRefused)
	value[keyReason] = err.Error()
	r.custom(a, events.NameConnectorCalled, value)
}

// shownInput is the input of a step as an event may carry it, with no value a connector tool marks secret.
func (r *runner) shownInput(a at) any {
	return grant.ShownInput(r.e.options.Tools, a.step, a.input)
}
