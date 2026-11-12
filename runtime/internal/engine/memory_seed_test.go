package engine_test

import (
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func seededBy(b *bench, topic string, asked *int) {
	b.stub.On(recallID, workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: customerID, Reads: []string{"input.customerId"}}, nil
		},
		Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
			*asked++
			return wire.FakeResponse{Output: map[string]any{"records": map[string]any{
				customerID: map[string]any{"lastTopic": topic, "contacts": 3.0},
			}}}, nil
		},
	})
}

func TestMemoryFakeRecordsSeedTheSessionStoreOnceAndASecondPlayKeepsWhatWasRemembered(t *testing.T) {
	withMemory(t, engine.ModeFakes, func(b *bench, _ *memorystep.Store) {
		asked := 0
		seededBy(b, "delivery", &asked)
		aboutReads(b, keepID, "input.customerId")
		input := map[string]any{customerKey: customerID, freeTextKey: "my parcel is late"}
		first := b.runToRest(decodePlan(t, notesPlan(bothGrants)), input)
		recalled, _ := json.Marshal(b.stepResult(first, recallID).Output)
		expect(t, "the first recall", string(recalled), `{"contacts":3,"lastTopic":"delivery"}`)
		second := b.runToRest(decodePlan(t, notesPlan(bothGrants)), input)
		again, _ := json.Marshal(b.stepResult(second, recallID).Output)
		expect(t, "the second recall", string(again), `{"contacts":4,"lastTopic":"delivery"}`)
		expect(t, "the times the worker was asked for seeds", asked, 1)
	})
}
