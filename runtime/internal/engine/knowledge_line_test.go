package engine_test

import (
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const searchID = "policies"

func searchPlan(grants string) string {
	return notesHead + `,"knowledge":` + grants + `,"steps":[{"id":"` + searchID + `","kind":"knowledge",` +
		`"set":"policies","verb":"search","forReads":["input.body"],"dataClass":"internal",` +
		`"sources":[{"kind":"folder","location":"knowledge/policies"}]}]}`
}

// withKnowledge runs a test on a bench whose engine searches a fake store that reads a shop folder in.
func withKnowledge(t *testing.T, body func(b *bench)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.engine.Close()
		folder := fstest.MapFS{"knowledge/policies/refunds.md": &fstest.MapFile{
			Data: []byte("# Refund policy\n\nDigital goods get a refund within 14 days.\n"),
		}}
		b.engine = engine.New(engine.Options{
			Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeFakes, IDs: b.ids,
			Logger: slog.New(slog.DiscardHandler), Knowledge: &knowledgestep.Store{
				Driver: fake.New(), Name: fake.Name, Folders: folder,
			},
		})
		defer b.engine.Close()
		b.stub.On(searchID, workertest.Script{Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			if req.Part != wire.PartFor {
				t.Errorf("the search asked for part %q", req.Part)
			}
			return wire.MapResponse{Input: "refund for digital goods", Reads: []string{"input.body"}}, nil
		}})
		body(b)
	})
}

func TestKnowledgeGuard4ASearchInARunGivesUntrustedPassagesAndAValidStream(t *testing.T) {
	withKnowledge(t, func(b *bench) {
		runID := b.runToRest(decodePlan(t, searchPlan(`["policies:read"]`)), map[string]any{
			customerKey: customerID, freeTextKey: "refund for digital goods",
		})
		expect(t, "the run", b.status(runID), "completed")
		result := b.stepResult(runID, searchID)
		passages, _ := result.Output.([]any)
		if !result.Untrusted || len(passages) != 1 {
			t.Fatalf("the search gave %+v", result)
		}
		searched := named(b.events(runID), events.NameKnowledgeSearched)
		if len(searched) != 1 || strings.Contains(asText(t, searched[0]), "within 14 days") {
			t.Fatalf("knowledge.searched: %v", searched)
		}
		b.expectValidStream(runID)
	})
}

func TestKnowledgeGuard13ARunWithoutTheReadGrantIsRefused(t *testing.T) {
	withKnowledge(t, func(b *bench) {
		runID := b.runToRest(decodePlan(t, searchPlan(`[]`)), map[string]any{
			customerKey: customerID, freeTextKey: "a late parcel",
		})
		expect(t, "the run", b.status(runID), "failed")
		if failed := b.stepResult(runID, searchID); !strings.Contains(failed.Error, "Add policies:read under knowledge") {
			t.Fatalf("the search failed with %q", failed.Error)
		}
	})
}
