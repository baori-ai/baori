package engine_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	stepX  = "x"
	whenX  = `{"id":"x","kind":"code","condition":{"reads":["input"]}}`
	groupX = `{"id":"x","kind":"sequence","condition":{"reads":["input"]},"steps":[` + codeA + `]}`
)

func conditionFalse() func(wire.ConditionRequest) (wire.ConditionResponse, error) {
	return func(wire.ConditionRequest) (wire.ConditionResponse, error) {
		return wire.ConditionResponse{Result: false}, nil
	}
}

func conditionBroken() func(wire.ConditionRequest) (wire.ConditionResponse, error) {
	return func(wire.ConditionRequest) (wire.ConditionResponse, error) {
		return wire.ConditionResponse{}, &wire.CallError{Message: brokenMessage}
	}
}

func TestAFalseConditionSkipsTheStepAndTheRunGoesOn(t *testing.T) {
	cases := []struct {
		name string
		step string
	}{
		{"a leaf", whenX},
		{"a group", groupX},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				b.stub.On(stepX, workertest.Script{Condition: conditionFalse()})
				runID := b.runToRest(planOf(b.t, tc.step, afterStep), nil)
				expect(b.t, "step status", b.stepResult(runID, stepX).Status, events.StatusSkipped)
				expect(b.t, "body calls", len(b.stub.CallsTo(workertest.EndpointExecute, stepX)), 0)
				expect(b.t, "next step", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 1)
				b.expectValidStream(runID)
			})
		})
	}
}

func TestAConditionThatCannotBeAskedFailsTheStep(t *testing.T) {
	cases := []struct {
		name string
		step string
	}{
		{"a leaf", whenX},
		{"a group", groupX},
		{"a gate", `{"id":"x","kind":"gate","condition":{"reads":["a"]},"otherwise":{"action":"stop"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				b.stub.On(stepX, workertest.Script{Condition: conditionBroken()})
				runID := b.runToRest(planOf(b.t, tc.step), nil)
				expect(b.t, "step status", b.stepResult(runID, stepX).Status, events.StatusFailed)
			})
		})
	}
}

func TestAGateWithNoOtherwiseStillStops(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.stub.On(stepX, workertest.Script{Condition: conditionFalse()})
		runID := b.runToRest(planOf(b.t, `{"id":"x","kind":"gate","condition":{"reads":["a"]}}`), nil)
		expect(b.t, "status", b.status(runID), store.RunStopped)
	})
}

func TestAMappingThatFailsFailsTheStepAfterItsTries(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.stub.On("lookup", workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{}, &wire.CallError{Message: busyMessage, Retryable: true}
			},
		})
		runID := b.runToRest(planOf(b.t, readStep), nil)
		expect(b.t, "maps", len(b.stub.CallsTo(workertest.EndpointMap, "lookup")), 2)
		expect(b.t, "body calls", len(b.stub.CallsTo(workertest.EndpointExecute, "lookup")), 0)
		expect(b.t, "step status", b.stepResult(runID, "lookup").Status, events.StatusFailed)
	})
}

func TestAStepCanStartAWhileAfterThePreviousOne(t *testing.T) {
	inBubble(t, func(b *bench) {
		begin := time.Now()
		b.runToRest(planOf(b.t, `{"id":"x","kind":"code","after":"1s"}`), nil)
		expect(b.t, "time taken", time.Since(begin), time.Second)
	})
}

// @obligation AC-1103
func TestAC1103ACleanStopInAnAfterWaitOrARetryWaitLeavesTheRunToResume(t *testing.T) {
	cases := []struct {
		name string
		step string
		path string
	}{
		{"after", `{"id":"x","kind":"code","after":"1s"}`, stepX},
		{"backoff", `{"id":"x","kind":"code","retry":{"tries":2,"backoff":[1]}}`, stepX},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				b.stub.On(tc.path, workertest.Script{
					Execute: alwaysFailsWith(&wire.CallError{Message: busyMessage, Retryable: true}),
				})
				runID := b.start(planOf(b.t, tc.step), nil)
				synctest.Wait()
				b.engine.Close()
				expectLeftRunning(b, runID)
				b.stub.On(tc.path, workertest.Script{})
				again := b.newEngine(engine.ModeFakes)
				defer again.Close()
				if err := again.ResumeLapsed(); err != nil {
					b.t.Fatal(err)
				}
				again.Wait()
				expect(b.t, "status after the next start", b.status(runID), store.RunCompleted)
				expect(b.t, "run.started", len(typed(b.events(runID), events.TypeRunStarted)), 1)
				b.expectValidStream(runID)
			})
		})
	}
}

func TestAFailureFollowsTheStepsOtherwise(t *testing.T) {
	cases := []struct {
		name   string
		step   string
		status string
		next   int
	}{
		{"optional", `{"id":"x","kind":"code","optional":true}`, store.RunCompleted, 1},
		{"otherwise continue", `{"id":"x","kind":"code","otherwise":{"action":"continue"}}`, store.RunCompleted, 1},
		{"otherwise stop", `{"id":"x","kind":"code","otherwise":{"action":"stop"}}`, store.RunStopped, 0},
		{"nothing said", `{"id":"x","kind":"code"}`, store.RunFailed, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				b.stub.On(stepX, alwaysFails())
				runID := b.runToRest(planOf(b.t, tc.step, afterStep), nil)
				expect(b.t, "status", b.status(runID), tc.status)
				expect(b.t, "next step", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), tc.next)
				b.expectValidStream(runID)
			})
		})
	}
}

func TestAnUnwrapOfAMissingFieldFailsTheStep(t *testing.T) {
	cases := []struct {
		name   string
		step   string
		script workertest.Script
	}{
		{"code, output has no field", `{"id":"x","kind":"code","unwrap":"text"}`, outputs(map[string]any{"a": 1.0})},
		{"code, output not an object", `{"id":"x","kind":"code","unwrap":"text"}`, outputs("plain")},
		{
			"ai", `{"id":"x","kind":"ai","step":"a","model":"cheap","unwrap":"text","output":{"type":"object"}}`,
			faked(map[string]any{"a": 1.0}, 0.1, 1),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				b.stub.On(stepX, tc.script)
				runID := b.runToRest(planOf(b.t, tc.step), nil)
				res := b.stepResult(runID, stepX)
				expect(b.t, "status", res.Status, events.StatusFailed)
				expect(b.t, "sentence", strings.Contains(res.Error, "no field text"), true)
			})
		})
	}
}

func TestAnAIStepWhoseFakeFailsOrWhoseSchemaIsUnknownFails(t *testing.T) {
	cases := []struct {
		name   string
		output string
		script workertest.Script
	}{
		{"the fake fails", `{"type":"object"}`, workertest.Script{
			Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
				return wire.FakeResponse{}, &wire.CallError{Message: "no fake"}
			},
		}},
		{"a keyword the checker does not know", `{"contains":{}}`, faked(map[string]any{}, 0.1, 1)},
		{"an output that is not JSON", `{"type":"object"}`, workertest.Script{
			Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
				return wire.FakeResponse{Output: make(chan int)}, nil
			},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				b.stub.On(stepX, tc.script)
				step := `{"id":"x","kind":"ai","step":"a","model":"cheap","output":` + tc.output + `}`
				runID := b.runToRest(planOf(b.t, step), nil)
				expect(b.t, "status", b.stepResult(runID, stepX).Status, events.StatusFailed)
			})
		})
	}
}

func TestUntrustedOutputStaysUntrustedDownTheChain(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("first", workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				return wire.ExecuteResponse{Output: "from outside", Untrusted: true}, nil
			},
		})
		b.stub.On("second", workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Reads: []string{"first.text"}}, nil
			},
		})
		b.stub.On("third", workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Reads: []string{"input"}}, nil
			},
		})
		runID := b.runToRest(planOf(t, codeA, codeB, codeC), nil)
		expect(t, "the step that read outside content", b.stepResult(runID, "second").Untrusted, true)
		expect(t, "the step that did not", b.stepResult(runID, "third").Untrusted, false)
		b.expectValidStream(runID)
	})
}

func TestACostInAnotherCurrencyStaysOutOfTheRunTotal(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("one", faked(map[string]any{}, 1, 1))
		b.stub.On("two", workertest.Script{
			Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
				return wire.FakeResponse{Output: map[string]any{textKey: "hi"}, Cost: &events.Cost{
					Money: &plan.Money{Amount: 2, Currency: "USD"},
				}}, nil
			},
		})
		runID := b.runToRest(planOf(t, aiFirst, aiWrap), nil)
		last := lastEvent(t, b.events(runID))
		expect(t, "run total", last.Cost.Money.Amount, 1.0)
		expect(t, "currency", last.Cost.Money.Currency, fakeEUR)
	})
}

func TestACostWithOnlyTokensCarriesNoMoney(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("one", workertest.Script{
			Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
				return wire.FakeResponse{Output: map[string]any{}, Cost: &events.Cost{TokensIn: 5}}, nil
			},
		})
		runID := b.runToRest(planOf(t, aiFirst), nil)
		last := lastEvent(t, b.events(runID))
		expect(t, "tokens", last.Cost.TokensIn, 5)
		expect(t, "money", last.Cost.Money == nil, true)
		b.expectValidStream(runID)
	})
}

func TestAPlanWithABudgetReportsItWithTheCost(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("one", faked(map[string]any{}, 0.1, 1))
		p := decodePlan(t, `{"plan":1,"agent":"demo","version":"1.0.0","budget":{"run":{"steps":20,"time":"2d"}},`+
			`"steps":[`+aiFirst+`]}`)
		runID := b.runToRest(p, nil)
		updates := named(b.events(runID), events.NameCostUpdated)
		expect(t, "cost.updated events", len(updates), 1)
		expect(t, "budget reported", updates[0].Value["budget"] != nil, true)
		b.expectValidStream(runID)
	})
}

func TestAnAIOutputThatBreaksItsSchemaIsNotEchoedInTheStepError(t *testing.T) {
	const private = "private-value-of-the-output"
	cases := []struct {
		name   string
		schema string
		output any
	}{
		{"a type", `{"type":"number"}`, private},
		{"a pattern", `{"pattern":"^x$"}`, private},
		{"a length", `{"maxLength":1}`, private},
		{"an enum", `{"enum":["a"]}`, private},
		{"a const", `{"const":"a"}`, private},
		{"a field that is not allowed", `{"additionalProperties":false}`, map[string]any{"a": private}},
		{"a repeated item", `{"uniqueItems":true}`, []any{private, private}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				b.stub.On("think", workertest.Script{
					Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
						return wire.FakeResponse{Output: tc.output}, nil
					},
				})
				step := `{"id":"think","kind":"ai","step":"think","model":"cheap","output":` + tc.schema + `}`
				runID := b.runToRest(planOf(t, step), nil)
				res := b.stepResult(runID, "think")
				expect(t, "step status", res.Status, events.StatusFailed)
				if strings.Contains(res.Error, private) {
					t.Errorf("the step error echoes the output: %s", res.Error)
				}
			})
		})
	}
}
