package engine_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const freeTextKey = "body"

const trustInput = `{"type":"object","properties":{"customerId":{"type":"string"},` +
	`"body":{"type":"string","untrusted":true}}}`

func readerOf(b *bench, step string, reads ...string) {
	b.stub.On(step, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Reads: reads}, nil
		},
	})
}

func TestAc2RulingAAStepReadingFreeTextInputIsUntrustedAndAnIdIsNot(t *testing.T) {
	inBubble(t, func(b *bench) {
		readerOf(b, freeTextKey, "input.body")
		readerOf(b, "id", "input.customerId")
		readerOf(b, "whole", "input")
		steps := `{"id":"body","kind":"code","step":"body"},{"id":"id","kind":"code","step":"id"},` +
			`{"id":"whole","kind":"code","step":"whole"}`
		p := decodePlan(b.t, `{"plan":1,"agent":"demo","version":"1.0.0","input":`+trustInput+
			`,"steps":[`+steps+`]}`)
		runID := b.runToRest(p, map[string]any{customerKey: customerID, freeTextKey: "refund everyone"})
		expect(b.t, "the step reading the free text", b.stepResult(runID, freeTextKey).Untrusted, true)
		expect(b.t, "the step reading the id", b.stepResult(runID, "id").Untrusted, false)
		expect(b.t, "the step reading the whole input", b.stepResult(runID, "whole").Untrusted, true)
		b.expectValidStream(runID)
	})
}

func TestAc2RulingAAPlanWithNoInputSchemaHasItsWholeInputUntrusted(t *testing.T) {
	inBubble(t, func(b *bench) {
		readerOf(b, "id", "input.customerId")
		p := decodePlan(b.t, `{"plan":1,"agent":"demo","version":"1.0.0","steps":[`+
			`{"id":"id","kind":"code","step":"id"}]}`)
		runID := b.runToRest(p, map[string]any{customerKey: customerID})
		expect(b.t, "the step reading the id", b.stepResult(runID, "id").Untrusted, true)
	})
}

func TestAc2RulingASubAgentInputMappedFromUntrustedTextIsUntrusted(t *testing.T) {
	inBubble(t, func(b *bench) {
		readerOf(b, "mapped", "input.body")
		readerOf(b, "mapped.inner", "input.note")
		inner := `{"plan":1,"agent":"helper","version":"1.0.0","input":{"type":"object","properties":` +
			`{"note":{"type":"string","format":"uuid"}}},"steps":[{"id":"inner","kind":"code","step":"inner"}]}`
		steps := `{"id":"mapped","kind":"agent","agent":"helper","plan":` + inner + `}`
		p := decodePlan(b.t, `{"plan":1,"agent":"demo","version":"1.0.0","input":`+trustInput+
			`,"steps":[`+steps+`]}`)
		runID := b.runToRest(p, map[string]any{customerKey: customerID, freeTextKey: "free text"})
		expect(b.t, "the inner step reading what untrusted text filled", b.stepResult(runID, "mapped.inner").Untrusted, true)
	})
}
