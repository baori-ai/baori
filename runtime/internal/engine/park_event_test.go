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

// @obligation AC-53
func TestAC53EachPlaceThatParksARunPassesTheContractCheck(t *testing.T) {
	cases := map[string]struct {
		code string
		park func(*bench) string
	}{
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
	}
	for name, tc := range cases {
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
