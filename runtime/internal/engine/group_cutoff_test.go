package engine_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	innerCode = `{"id":"inner","kind":"code"}`
	subOutput = `{"id":"slow","kind":"agent","agent":"sub","plan":{"plan":1,"agent":"sub","version":"1.0.0",` +
		`"outputReads":["inner"],"steps":[` + innerCode + `]}}`
	subPlain = `{"id":"slow","kind":"agent","agent":"sub","plan":{"plan":1,"agent":"sub","version":"1.0.0",` +
		`"steps":[` + innerCode + `]}}`
	whenSlow   = `{"id":"slow","kind":"code","condition":{"reads":["input"]}}`
	aiSlow     = `{"id":"slow","kind":"ai","step":"s","model":"cheap","output":{"type":"object"}}`
	notifySlow = `{"id":"slow","kind":"notify","via":{"email":true}}`
	backedUp   = `{"id":"slow","kind":"code","orUse":{"id":"backup","kind":"code"}}`
	nestedSlow = `{"id":"nest","kind":"sequence","steps":[{"id":"slow","kind":"code"}]}`
	askSlow    = `{"id":"slow","kind":"approval","approvers":["lead"],"via":{"email":true}}`
	skipBinds  = `{"id":"slow","kind":"approval","approvers":["lead"],"via":{"email":true},"binds":"refund",` +
		`"condition":{"reads":["input"]}}`
	askBinds = `{"id":"slow","kind":"approval","approvers":["lead"],"via":{"email":true},"binds":"refund"}`
)

// heldCall is one call the worker holds: reaching it says the child is under way, and only the group's cancel ends it
// for the engine.
type heldCall struct {
	reached chan struct{}
	release chan struct{}
}

func (h heldCall) wait() {
	close(h.reached)
	<-h.release
}

func onMap(h heldCall) workertest.Script {
	return workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
		h.wait()
		return wire.MapResponse{}, nil
	}}
}

func onExecute(h heldCall) workertest.Script {
	return workertest.Script{Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		h.wait()
		return wire.ExecuteResponse{}, nil
	}}
}

func onCondition(h heldCall) workertest.Script {
	return workertest.Script{Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
		h.wait()
		return wire.ConditionResponse{}, nil
	}}
}

func onFake(h heldCall) workertest.Script {
	return workertest.Script{Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
		h.wait()
		return wire.FakeResponse{}, nil
	}}
}

func onOutput(h heldCall) workertest.Script {
	return workertest.Script{Output: func(wire.OutputRequest) (wire.OutputResponse, error) {
		h.wait()
		return wire.OutputResponse{}, nil
	}}
}

// cutOffCase is a child of a group cancelled while it waits on one call to the worker.
type cutOffCase struct {
	name   string
	step   string
	after  []string
	path   string
	script func(heldCall) workertest.Script
	setup  func(*bench)
}

func skipSlow(b *bench) {
	b.stub.On(slowPath, workertest.Script{Condition: conditionFalse()})
}

func failSlow(b *bench) {
	b.stub.On(slowPath, alwaysFails())
}

func cutOffCases() []cutOffCase {
	return []cutOffCase{
		{name: "a read", step: slowRead, path: slowPath, script: onExecute},
		{name: "a code step", step: `{"id":"slow","kind":"code"}`, path: slowPath, script: onExecute},
		{name: "an ai step", step: aiSlow, path: slowPath, script: onFake},
		{name: "a notify step", step: notifySlow, path: slowPath, script: onExecute},
		{name: "a mapping", step: slowRead, path: slowPath, script: onMap},
		{name: "a condition", step: whenSlow, path: slowPath, script: onCondition},
		{name: "a step in a nested group", step: nestedSlow, path: "g.nest.slow", script: onExecute},
		{name: "the step behind a failure", step: backedUp, path: "g.slow.backup", script: onExecute, setup: failSlow},
		{name: "a sub-agent's mapping", step: subPlain, path: slowPath, script: onMap},
		{name: "a step in a sub-agent", step: subPlain, path: "g.slow.inner", script: onExecute},
		{name: "a sub-agent's output", step: subOutput, path: slowPath, script: onOutput},
		{name: "what an approval shows", step: askSlow, path: slowPath, script: onMap},
		{
			name: "a binding when the approval is asked", step: askBinds, after: []string{loneWrite},
			path: refundPath, script: onMap,
		},
		{
			name: "a binding at a skip", step: skipBinds, after: []string{loneWrite},
			path: refundPath, script: onMap, setup: skipSlow,
		},
	}
}

func TestAChildCutOffAtAnyWorkerCallDoesNotOutrankTheRealFailure(t *testing.T) {
	for _, tc := range cutOffCases() {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			held := heldCall{reached: make(chan struct{}), release: make(chan struct{})}
			defer close(held.release)
			if tc.setup != nil {
				tc.setup(b)
			}
			b.stub.On(tc.path, tc.script(held))
			b.stub.On(failingPath, workertest.Script{
				Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
					<-held.reached
					return wire.ExecuteResponse{}, &wire.CallError{Message: realCause}
				},
			})
			group := `{"id":"g","kind":"parallel","steps":[` + tc.step + `,` + failingRead + `]}`
			runID := b.runToRest(planOf(t, append([]string{group}, tc.after...)...), nil)
			expectTheRealEnding(b, runID)
		})
	}
}

// A child waiting out its retry backoff has a failure of its own, but the group's cancel is what ended its tries.
func TestAChildCutOffInItsBackoffDoesNotOutrankTheRealFailure(t *testing.T) {
	retried := map[string]string{
		"a read":  `{"id":"slow","kind":"tool","tool":"look","access":"read","retry":{"tries":2,"backoff":[60]}}`,
		"a write": `{"id":"slow","kind":"tool","tool":"pay","access":"write","retry":{"tries":2,"backoff":[60]}}`,
	}
	for name, step := range retried {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				b.stub.On(slowPath, workertest.Script{
					Execute: alwaysFailsWith(&wire.CallError{Message: "try again", Retryable: true}),
				})
				b.stub.On(failingPath, workertest.Script{
					Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
						synctest.Wait()
						return wire.ExecuteResponse{}, &wire.CallError{Message: realCause}
					},
				})
				group := `{"id":"g","kind":"parallel","steps":[` + step + `,` + failingRead + `]}`
				expectTheRealEnding(b, b.runToRest(planOf(b.t, group), nil))
			})
		})
	}
}

// The mark only ranks endings. When the run's own cancel cuts every child off, one of them still speaks for the group
// and the run still fails.
func TestARunCancelledWithEveryChildCutOffStillFails(t *testing.T) {
	b, _ := overHTTP(t)
	subHeld := heldCall{reached: make(chan struct{}), release: make(chan struct{})}
	readHeld := heldCall{reached: make(chan struct{}), release: make(chan struct{})}
	defer close(subHeld.release)
	defer close(readHeld.release)
	b.stub.On(slowPath, onOutput(subHeld))
	b.stub.On(failingPath, onExecute(readHeld))
	group := `{"id":"g","kind":"parallel","steps":[` + subOutput + `,` + failingRead + `]}`
	runID := b.start(planOf(t, group, afterStep), nil)
	<-subHeld.reached
	<-readHeld.reached
	b.engine.Close()
	expect(t, "run status", b.status(runID), store.RunFailed)
	if got := b.stepResult(runID, "g").Error; !strings.Contains(got, context.Canceled.Error()) {
		t.Errorf("got %q, want the cancel named", got)
	}
	expect(t, "next step runs", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 0)
	expect(t, "the last event", lastEvent(t, b.events(runID)).Type, events.TypeRunError)
}
