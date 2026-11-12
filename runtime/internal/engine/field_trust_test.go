package engine_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
)

func TestMemoryGuard5ATrustedAndAnUntrustedFieldWrittenTogetherStayDistinctInTheNextRun(t *testing.T) {
	withMemory(t, engine.ModeFakes, func(b *bench, _ *memorystep.Store) {
		aboutReads(b, recallID, "input.customerId")
		aboutReads(b, keepID, "input.customerId")
		input := map[string]any{customerKey: customerID, freeTextKey: "my parcel is late"}
		first := b.runToRest(decodePlan(t, notesPlan(bothGrants)), input)
		expect(t, "the first run", b.status(first), "completed")
		readerOf(b, "count", recallID+".contacts")
		readerOf(b, "topic", recallID+".lastTopic")
		readerOf(b, "whole", recallID)
		steps := notesLine(recallID, "recall") + `,{"id":"count","kind":"code","step":"count"},` +
			`{"id":"topic","kind":"code","step":"topic"},{"id":"whole","kind":"code","step":"whole"}`
		second := b.runToRest(decodePlan(t, notesHead+`,"memory":`+bothGrants+`,"steps":[`+steps+`]}`), input)
		expect(t, "the second run", b.status(second), "completed")
		expect(t, "the step reading the counted field", b.stepResult(second, "count").Untrusted, false)
		expect(t, "the step reading the topic from free text", b.stepResult(second, "topic").Untrusted, true)
		expect(t, "the step reading the whole record", b.stepResult(second, "whole").Untrusted, true)
		expect(t, "the recall", len(b.stepResult(second, recallID).UntrustedFields), 1)
		b.expectValidStream(second)
	})
}
