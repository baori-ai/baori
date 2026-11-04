package engine_test

import (
	"context"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// The plans under testdata/compiled are what compileAgent in packages/baori gives for these flows, unedited. Their
// condition reads are what the compiler recorded, which is why they cannot decide anything: the && and || conditions
// record only input.amount and other.risky, and c.decide records only decide.
//
//	Direct               screen.optional, large.when(c => c.screen?.risky), payment
//	ShortCircuitAnd      screen.optional, large.when(c => c.input.amount > 100 && c.screen?.risky), payment
//	ShortCircuitOr       other, screen.optional, large.when(c => c.other.risky || c.screen?.risky), payment
//	Helper               screen.optional, large.when(c => screenIsRisky(c)), payment
//	ThroughDecide        screen.optional, decide.with(screen), large.when(c => c.decide), payment
//	ThroughSubAgent      screen.optional, inner.with(screen)[mark, innerAsk.when(c => c.input.risky), sent]
//	AfterEarlierSubAgent earlier[screen.optional], large.when(c => c.input.amount > 100), payment
const (
	paymentPath   = "payment"
	innerAskPath  = "inner.innerAsk"
	innerSentPath = "inner.sent"
	earlierScreen = "earlier.screen"
	riskyField    = "risky"
	compiledDir   = "testdata/compiled/"
)

func compiledPlan(t *testing.T, name string) *plan.Plan {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS(compiledDir), name+".json")
	if err != nil {
		t.Fatalf("reading the compiled plan %s: %v", name, err)
	}
	return decodePlan(t, string(data))
}

// compiledCase is one compiled flow: which step fails, and the condition as its JavaScript reads the context, so a
// false here is the false the worker would answer.
type compiledCase struct {
	name, file, failing, ask, send string
	amount                         float64
	holds                          func(c map[string]any) bool
}

func riskyIn(c map[string]any, key string) bool {
	object, _ := c[key].(map[string]any)
	risky, _ := object[riskyField].(bool)
	return risky
}

func amountIn(c map[string]any) float64 {
	input, _ := c["input"].(map[string]any)
	amount, _ := input[amountKey].(float64)
	return amount
}

func compiledCases() []compiledCase {
	readsScreenOnly := func(c map[string]any) bool { return riskyIn(c, screenPath) }
	overAHundredAndRisky := func(c map[string]any) bool { return amountIn(c) > 100 && riskyIn(c, screenPath) }
	otherOrScreen := func(c map[string]any) bool { return riskyIn(c, "other") || riskyIn(c, screenPath) }
	decide := func(c map[string]any) bool { held, _ := c["decide"].(bool); return held }
	inputRisky := func(c map[string]any) bool { return riskyIn(c, "input") }
	overAHundred := func(c map[string]any) bool { return amountIn(c) > 100 }
	return []compiledCase{
		{"c.screen?.risky", "Direct", screenPath, askPath, paymentPath, 140, readsScreenOnly},
		{"the && stops at the amount", "ShortCircuitAnd", screenPath, askPath, paymentPath, 40, overAHundredAndRisky},
		{"the && reaches screen", "ShortCircuitAnd", screenPath, askPath, paymentPath, 140, overAHundredAndRisky},
		{"the || reaches screen", "ShortCircuitOr", screenPath, askPath, paymentPath, 140, otherOrScreen},
		{"a helper", "Helper", screenPath, askPath, paymentPath, 140, readsScreenOnly},
		{"c.decide after a step that read screen", "ThroughDecide", screenPath, askPath, paymentPath, 140, decide},
		{"a sub-agent's input carrying screen", "ThroughSubAgent", screenPath, innerAskPath, innerSentPath, 140, inputRisky},
		{"an earlier sub-agent", "AfterEarlierSubAgent", earlierScreen, askPath, paymentPath, 40, overAHundred},
	}
}

// scriptCompiled answers every step of a compiled plan; the lookup at the failing path is left to the test.
func scriptCompiled(b *bench, tc compiledCase) {
	b.t.Helper()
	order := map[string]any{orderKey: "1042", amountKey: tc.amount}
	falseAnswer := outputs(map[string]any{riskyField: false})
	asks := workertest.Script{
		Map: mapTo(order),
		Condition: func(req wire.ConditionRequest) (wire.ConditionResponse, error) {
			return wire.ConditionResponse{Result: tc.holds(req.Context)}, nil
		},
	}
	b.stub.On(tc.ask, asks)
	b.stub.On(tc.send, workertest.Script{Map: mapTo(order)})
	b.stub.On("other", workertest.Script{Map: mapTo(map[string]any{orderKey: "1042"}), Execute: falseAnswer.Execute})
	b.stub.On("decide", workertest.Script{
		Map: mapTo(map[string]any{riskyField: false}),
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{Output: map[string]any{"decide": false}}, nil
		},
	})
	b.stub.On("inner", workertest.Script{
		Map: mapTo(map[string]any{orderKey: "1042", amountKey: tc.amount, riskyField: false}),
	})
	b.stub.On("inner.mark", workertest.Script{
		Map:     mapTo(map[string]any{riskyField: false}),
		Execute: outputs(map[string]any{"noted": true}).Execute,
	})
	b.stub.On("earlier", workertest.Script{Map: mapTo(map[string]any{orderKey: "1042"})})
}

func (tc compiledCase) sends(b *bench) int {
	return len(b.stub.CallsTo(workertest.EndpointExecute, tc.send))
}

// @obligation AC-49
func TestAFalseOnACompiledPlanAsksAPersonOnceAnyStepHasFailed(t *testing.T) {
	for _, tc := range compiledCases() {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			scriptCompiled(b, tc)
			b.stub.On(tc.failing, workertest.Script{
				Map:     mapTo(map[string]any{orderKey: "1042"}),
				Execute: alwaysFails().Execute,
			})
			runID := b.runToRest(compiledPlan(t, tc.file), compiledInput(tc.amount))
			expect(t, "condition asked", len(b.stub.CallsTo(workertest.EndpointCondition, tc.ask)), 1)
			expect(t, "status", b.status(runID), store.RunWaiting)
			expect(t, "approval.skipped events", len(named(b.events(runID), events.NameApprovalSkipped)), 0)
			expect(t, "sends before an answer", tc.sends(b), 0)
			expectFailedShown(b, runID, tc.failing)
			b.answer(pendingApproval(b).ID, approveWith(nil))
			expect(t, "sends", tc.sends(b), 1)
			expect(t, "final status", b.status(runID), store.RunCompleted)
			b.expectValidStream(runID)
		})
	}
}

// @obligation AC-49
func TestAFalseOnACompiledPlanStillSkipsWhenNothingHasFailed(t *testing.T) {
	for _, tc := range compiledCases() {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			scriptCompiled(b, tc)
			b.stub.On(tc.failing, workertest.Script{
				Map:     mapTo(map[string]any{orderKey: "1042"}),
				Execute: outputs(map[string]any{riskyField: false}).Execute,
			})
			runID := b.runToRest(compiledPlan(t, tc.file), compiledInput(tc.amount))
			expect(t, "approval.requested events", len(named(b.events(runID), events.NameApprovalRequested)), 0)
			expect(t, "approval.skipped events", len(named(b.events(runID), events.NameApprovalSkipped)), 1)
			expect(t, "sends", tc.sends(b), 1)
			expect(t, "final status", b.status(runID), store.RunCompleted)
			b.expectValidStream(runID)
		})
	}
}

// @obligation AC-49
func TestATrueOnACompiledPlanBesideAFailureIsAPlainRequest(t *testing.T) {
	tc := compiledCases()[0]
	tc.holds = func(map[string]any) bool { return true }
	b, _ := overHTTP(t)
	scriptCompiled(b, tc)
	b.stub.On(tc.failing, workertest.Script{
		Map:     mapTo(map[string]any{orderKey: "1042"}),
		Execute: alwaysFails().Execute,
	})
	runID := b.runToRest(compiledPlan(t, tc.file), compiledInput(tc.amount))
	expect(t, "status", b.status(runID), store.RunWaiting)
	if text := asText(t, shownOnTheRequest(b, runID)); strings.Contains(text, failedStepsKey) {
		t.Errorf("a true is a plain request, and this one shows %s", text)
	}
}

// @obligation AC-49
func TestAFailureInACompiledSubAgentIsStillKnownAfterAResume(t *testing.T) {
	tc := compiledCases()[7]
	b, _ := overHTTP(t)
	scriptCompiled(b, tc)
	b.stub.On(tc.failing, workertest.Script{
		Map:     mapTo(map[string]any{orderKey: "1042"}),
		Execute: alwaysFails().Execute,
	})
	runID := b.runToRest(compiledPlan(t, tc.file), compiledInput(tc.amount))
	expect(t, "status", b.status(runID), store.RunWaiting)

	b.engine.Close()
	fresh := engineOn(b, b.stub)
	t.Cleanup(fresh.Close)
	b.engine = fresh
	b.answer(pendingApproval(b).ID, approveWith(nil))

	expect(t, "sends", tc.sends(b), 1)
	expect(t, "final status", b.status(runID), store.RunCompleted)
	b.expectValidStream(runID)
}

func compiledInput(amount float64) map[string]any {
	return map[string]any{orderKey: "1042", amountKey: amount}
}
