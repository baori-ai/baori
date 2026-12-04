package engine_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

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
