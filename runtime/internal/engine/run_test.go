package engine_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	codeA    = `{"id":"first","kind":"code","step":"a"}`
	codeB    = `{"id":"second","kind":"code","step":"b"}`
	codeC    = `{"id":"third","kind":"code","step":"c"}`
	gateStep = `{"id":"check","kind":"gate","title":"Check","condition":{"reads":["first"]},` +
		`"otherwise":{"action":"handover","to":"support"}}`
	readStep = `{"id":"lookup","kind":"tool","tool":"lookup-order","service":"shop","access":"read",` +
		`"retry":{"tries":2,"backoff":[1]}}`
)

func outputs(value any) workertest.Script {
	return workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{Output: value}, nil
		},
	}
}

// @obligation AC-2
func TestStepsRunInPlanOrder(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.runToRest(planOf(t, codeA, codeB, codeC), nil)
		got := startedPaths(b.events(runID))
		if want := []string{"first", "second", "third"}; !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
		if got := b.status(runID); got != store.RunCompleted {
			t.Errorf("status: got %s, want completed", got)
		}
		b.expectValidStream(runID)
	})
}

func TestEachStepSeesTheOutputsBeforeIt(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("first", outputs("value"))
		b.runToRest(planOf(t, codeA, codeB), map[string]any{"a": 1.0})
		calls := b.stub.CallsTo(workertest.EndpointExecute, "second")
		if len(calls) != 1 || !strings.Contains(string(calls[0].Raw), `"first":"value"`) {
			t.Errorf("got %+v, want the second step to see the first's output", calls)
		}
		if !strings.Contains(string(calls[0].Raw), `"input":{"a":1}`) {
			t.Errorf("got %s, want the second step to see the run input", calls[0].Raw)
		}
	})
}

// @obligation AC-4
func TestAGateThatFailsStopsTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("check", workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
				return wire.ConditionResponse{Result: false}, nil
			},
		})
		runID := b.runToRest(planOf(t, codeA, gateStep, codeB), nil)
		found := b.events(runID)
		if len(named(found, events.NameGateStopped)) != 1 {
			t.Errorf("got no gate.stopped")
		}
		if got := finishedStatus(t, found, "check"); got != events.StatusStopped {
			t.Errorf("step status: got %s, want stopped", got)
		}
		last := lastEvent(t, found)
		if last.Outcome != events.OutcomeStopped || last.StoppedBy == nil || last.StoppedBy.Path != "check" {
			t.Errorf("got %+v, want RUN_FINISHED stopped by check", last)
		}
		if got := b.stub.CallsTo(workertest.EndpointExecute, "second"); len(got) != 0 {
			t.Errorf("the step after the gate ran: %+v", got)
		}
		if got := b.status(runID); got != store.RunStopped {
			t.Errorf("status: got %s, want stopped", got)
		}
		b.expectValidStream(runID)
	})
}

func TestAGateThatHoldsPasses(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.runToRest(planOf(t, gateStep, codeB), nil)
		if got := b.status(runID); got != store.RunCompleted {
			t.Errorf("status: got %s, want completed", got)
		}
		output, ok := b.stepResult(runID, "check").Output.(map[string]any)
		if !ok || output["passed"] != true {
			t.Errorf("got %v, want passed true", output)
		}
	})
}

const (
	aiFirst = `{"id":"one","kind":"ai","step":"a-one","model":"cheap","output":{"type":"object"}}`
	aiWrap  = `{"id":"two","kind":"ai","step":"a-two","model":"cheap","unwrap":"text",` +
		`"output":{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}}`
)

func faked(output any, amount float64, tokens int) workertest.Script {
	return workertest.Script{
		Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
			return wire.FakeResponse{Output: output, Cost: &events.Cost{
				Money: &plan.Money{Amount: amount, Currency: "EUR"}, TokensIn: tokens, TokensOut: tokens,
			}}, nil
		},
	}
}

// @obligation AC-13
func TestCostsAddUpExactly(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("one", faked(map[string]any{}, 0.0004, 310))
		b.stub.On("two", faked(map[string]any{textKey: "hi"}, 0.0031, 820))
		runID := b.runToRest(planOf(t, aiFirst, aiWrap), nil)
		found := b.events(runID)
		updates := named(found, events.NameCostUpdated)
		if len(updates) != 2 {
			t.Fatalf("got %d cost.updated, want 2", len(updates))
		}
		total, _ := updates[1].Value["runTotal"].(*events.Cost)
		if total == nil || total.Money.Amount != 0.0035 || total.TokensIn != 1130 {
			t.Errorf("runTotal: got %+v, want exactly 0.0035 EUR and 1130 tokens", total)
		}
		last := lastEvent(t, found)
		if last.Cost == nil || last.Cost.Money.Amount != 0.0035 || last.Cost.TokensOut != 1130 {
			t.Errorf("RUN_FINISHED cost: got %+v, want exactly 0.0035 EUR", last.Cost)
		}
		if got := b.stepResult(runID, "two").Output; got != "hi" {
			t.Errorf("the unwrapped output: got %v, want hi", got)
		}
		b.expectValidStream(runID)
	})
}

func TestAnAIOutputThatBreaksItsSchemaFailsTheStep(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("two", faked(map[string]any{textKey: 5.0}, 0.1, 1))
		runID := b.runToRest(planOf(t, aiWrap), nil)
		if got := b.stepResult(runID, "two").Status; got != events.StatusFailed {
			t.Errorf("got %s, want failed", got)
		}
		if got := lastEvent(t, b.events(runID)).Outcome; got != events.OutcomeFailed {
			t.Errorf("got %s, want a failed outcome", got)
		}
	})
}

func failFirstTries(count int) workertest.Script {
	return workertest.Script{
		Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			if req.Attempt <= count {
				return wire.ExecuteResponse{}, &wire.CallError{Message: busyMessage, Retryable: true}
			}
			return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
		},
	}
}

func TestAReadRetriesPerItsPolicy(t *testing.T) {
	cases := []struct {
		name     string
		failures int
		status   string
		attempts int
	}{
		{"first try works", 0, events.StatusDone, 1},
		{"second try works", 1, events.StatusDone, 2},
		{"both tries fail", 2, events.StatusFailed, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				b.stub.On("lookup", failFirstTries(tc.failures))
				runID := b.runToRest(planOf(t, readStep), nil)
				if got := b.stepResult(runID, "lookup").Status; got != tc.status {
					t.Errorf("status: got %s, want %s", got, tc.status)
				}
				if got := len(b.stub.CallsTo(workertest.EndpointExecute, "lookup")); got != tc.attempts {
					t.Errorf("attempts: got %d, want %d", got, tc.attempts)
				}
				b.expectValidStream(runID)
			})
		})
	}
}

// @obligation AC-18
func TestAPlanTheGuardCannotRunIsRefusedBeforeAnyStep(t *testing.T) {
	cases := []struct {
		name string
		mode string
		step string
		want string
	}{
		{"each", engine.ModeFakes, `{"id":"loop","kind":"each","steps":[` + codeA + `]}`, "step loop is a each step"},
		{
			"ai in live mode", engine.ModeLive, aiFirst,
			"step one is an ai step, which is not supported by this guard yet in live mode",
		},
		{
			"more approvals than approvers", engine.ModeFakes,
			`{"id":"ask","kind":"approval","approvers":["a"],"count":2,"via":{"email":true}}`, "asks for 2 approvals",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				e := b.newEngine(tc.mode)
				defer e.Close()
				_, err := e.Start(engine.StartRequest{Plan: planOf(t, codeB, tc.step)})
				if !errors.Is(err, engine.ErrRefused) {
					t.Fatalf("got %v, want ErrRefused", err)
				}
				if !strings.Contains(err.Error(), tc.want) {
					t.Errorf("got %q, want it to contain %q", err, tc.want)
				}
				runs, _ := b.store.Runs("")
				if len(runs) != 0 || len(b.stub.Calls()) != 0 {
					t.Errorf("got runs %v and calls %v, want none", runs, b.stub.Calls())
				}
			})
		})
	}
}

func TestStartRefusesAnInputThatBreaksTheSchema(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		p := decodePlan(t, `{"plan":1,"agent":"demo","version":"1.0.0","input":{"type":"object","required":["id"]},`+
			`"steps":[`+codeA+`]}`)
		_, err := b.engine.Start(engine.StartRequest{Plan: p, Input: map[string]any{}})
		if !errors.Is(err, engine.ErrInput) {
			t.Errorf("got %v, want ErrInput", err)
		}
	})
}

func TestStepsOfASequenceCarryItsPathPrefix(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.runToRest(planOf(t, `{"id":"group","kind":"sequence","steps":[`+codeA+`,`+codeB+`]}`, codeC), nil)
		got := startedPaths(b.events(runID))
		want := []string{"group", "group.first", "group.second", "third"}
		if !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
		b.expectValidStream(runID)
	})
}

func TestAReadThatOutlivesItsTimeoutGetsItsNextTry(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		step := `{"id":"lookup","kind":"tool","tool":"t","access":"read","retry":{"tries":2,"timeout":"10s"}}`
		tries := 0
		b.stub.On("lookup", workertest.Script{
			Execute: func(ctx context.Context, _ wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				tries++
				if tries == 2 {
					return wire.ExecuteResponse{Output: map[string]any{}}, nil
				}
				<-ctx.Done()
				return wire.ExecuteResponse{}, wire.ErrNoAnswer
			},
		})
		runID := b.runToRest(planOf(t, step), nil)
		expect(t, "tries", tries, 2)
		expect(t, "status", b.status(runID), store.RunCompleted)
	})
}
