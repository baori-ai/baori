package engine_test

import (
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
)

// expectParkedFor checks that the run's one run.parked event carries the closed code and a sentence beside it, and
// that its whole stream passes the contract's own check.
func (b *bench) expectParkedFor(runID, code string) map[string]any {
	b.t.Helper()
	parked := customOf(b.events(runID), events.NameRunParked)
	if len(parked) != 1 {
		b.t.Fatalf("run.parked %v, want one", parked)
	}
	expect(b.t, "reason", parked[0]["reason"], any(code))
	if said, _ := parked[0]["sentence"].(string); said == "" || said == code {
		b.t.Errorf("the sentence is %q, want words a person reads", said)
	}
	b.expectValidStream(runID)
	return parked[0]
}

// parkPlace is one place that parks a run: how a test gets a run there, and the closed code its event carries.
type parkPlace struct {
	code string
	park func(*bench) string
}

// parkPlaces is every place of the engine that says run.parked, held against the engine's source by
// TestAC67EveryPlaceThatParksARunCarriesAClosedCodeBesideItsSentence.
func parkPlaces() map[string]parkPlace {
	return map[string]parkPlace{
		"a budget reached": {events.ParkBudget, func(b *bench) string {
			runID, _ := parkedRun(b)
			return runID
		}},
		"a write with no answer": {events.ParkUnknownWrite, func(b *bench) string {
			executeScript(b, "1042", noAnswer)
			return b.runToRest(planOf(b.t, refundNoIdempotency, afterStep), nil)
		}},
		"a done write whose answer was not kept": {events.ParkUnknownWrite, func(b *bench) string {
			executeScript(b, "1042", refunded(false, nil))
			runID, _ := b.doneUnanswered(typedWrite, afterStep)
			b.comesBack(nil).Close()
			return runID
		}},
		"a run whose version is gone": {events.ParkVersionUnavailable, func(b *bench) string {
			runID := b.runToRest(planOf(b.t, askLead, firstTool), nil)
			if err := b.engine.ParkUnavailable(runID, "The version it started on is gone."); err != nil {
				b.t.Fatal(err)
			}
			return runID
		}},
	}
}

// @obligation AC-53
func TestAC53EachPlaceThatParksARunPassesTheContractCheck(t *testing.T) {
	for name, tc := range parkPlaces() {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(b *bench) { b.expectParkedFor(tc.park(b), tc.code) })
		})
	}
}

// @obligation AC-53
func TestAC53TheGuardRefusesAParkWithNoCodeItKnowsOrNoSentence(t *testing.T) {
	compiled := eventSchema(t)
	verdict := func(value string) bool {
		var event any
		text := `{"type":"CUSTOM","timestamp":1,"runId":"r","seq":1,"name":"run.parked","value":` + value + `}`
		if err := json.Unmarshal([]byte(text), &event); err != nil {
			t.Fatal(err)
		}
		return len(compiled.Validate(event)) == 0
	}
	step := `{"step":{"id":"a","path":"a","kind":"tool"},"operationId":"op_1"`
	cases := map[string]bool{
		step + `,"reason":"unknown-write","sentence":"nobody knows"}`:        true,
		step + `,"reason":"bored","sentence":"nobody knows"}`:                false,
		step + `,"reason":"unknown-write"}`:                                  false,
		step + `,"reason":"nobody knows whether it ran","sentence":"words"}`: false,
		step + `,"sentence":"nobody knows"}`:                                 false,
	}
	for value, want := range cases {
		expect(t, value, verdict(value), want)
	}
}
