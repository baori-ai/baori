package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/schema"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

func kindTable() map[string]kind {
	return map[string]kind{
		plan.KindTool:     {mapped: true, leaf: (*runner).runTool},
		plan.KindCode:     {mapped: true, leaf: (*runner).runCode},
		plan.KindAI:       {mapped: true, leaf: (*runner).runAI},
		plan.KindGate:     {ownCondition: true, leaf: (*runner).runGate},
		plan.KindApproval: {mapped: true, ownCondition: true, leaf: (*runner).runApproval},
		plan.KindNotify:   {mapped: true, leaf: (*runner).runNotify},
		plan.KindWait:     {leaf: (*runner).runWait},
		plan.KindWaitFor:  {leaf: (*runner).runWaitFor},
		plan.KindSequence: {group: (*runner).runSequence},
		plan.KindParallel: {group: (*runner).runParallel},
		plan.KindAgent:    {mapped: true, group: (*runner).runAgent, announce: (*runner).announceAgent},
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

func (r *runner) execute(ctx context.Context, a at, t try) (wire.ExecuteResponse, error) {
	return r.e.options.Worker.Execute(ctx, wire.ExecuteRequest{
		Agent: r.top.Agent, Path: a.path, Input: a.input, Context: a.frame.scope.Snapshot(),
		Attempt: t.attempt, OperationID: t.operation,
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
	r.emit(a, events.Event{Type: events.TypeToolCallArgs, ToolCallID: call, Delta: asJSON(a.input)})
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
	return r.retrying(ctx, a, func(ctx context.Context, _ int) (store.StepResult, error) {
		answer, err := r.e.options.Worker.Fake(ctx, wire.FakeRequest{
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
