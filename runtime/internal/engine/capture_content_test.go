package engine_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
)

func TestAC16RunStartedKeepsTheInputOnlyWhenTheAgentCapturesContent(t *testing.T) {
	withMemoryLogged(t, engine.ModeFakes, slog.New(slog.DiscardHandler), func(b *bench, store *memorystep.Store) {
		aboutReads(b, recallID, "input.customerId")
		aboutReads(b, keepID, "input.customerId")
		input := map[string]any{customerKey: customerID, freeTextKey: parcelLate}
		off := b.runToRest(decodePlan(t, notesPlan(bothGrants)), input)
		if started := b.events(off)[0]; started.Input != nil {
			t.Fatalf("run.started kept the input with captureContent off: %v", started.Input)
		}
		captured := decodePlan(t, notesPlan(bothGrants))
		captured.CaptureContent = true
		on := b.runToRest(captured, input)
		started := asText(t, b.events(on)[0])
		digest := memorytest.Digest(t, store.Key, "customer", customerID)
		if !strings.Contains(started, digest) || !strings.Contains(started, parcelLate) ||
			strings.Contains(started, customerID) {
			t.Fatalf("run.started with captureContent on must keep the input with the subject hidden: %s", started)
		}
	})
}
