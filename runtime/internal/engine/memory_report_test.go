package engine_test

import (
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func reportsTo(t *testing.T, b *bench, path string) []wire.ReportRequest {
	t.Helper()
	var found []wire.ReportRequest
	for _, call := range b.stub.CallsTo(workertest.EndpointReport, path) {
		var report wire.ReportRequest
		if err := json.Unmarshal(call.Raw, &report); err != nil {
			t.Fatalf("a report that is not JSON: %v", err)
		}
		found = append(found, report)
	}
	return found
}

func reportedText(t *testing.T, reports []wire.ReportRequest) string {
	t.Helper()
	data, err := json.Marshal(reports)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAC19AFakesRunReportsWhatItRecalledAndWouldRememberToTheWorker(t *testing.T) {
	withMemory(t, engine.ModeFakes, func(b *bench, _ *memorystep.Store) {
		aboutReads(b, recallID, "input.customerId")
		aboutReads(b, keepID, "input.customerId")
		b.runToRest(decodePlan(t, notesPlan(bothGrants)), map[string]any{
			customerKey: customerID, freeTextKey: parcelLate,
		})
		recalled := reportedText(t, reportsTo(t, b, recallID))
		expect(t, "the recall report", recalled, `[{"agent":"demo","path":"`+recallID+
			`","memory":"customer-notes","verb":"recall","subject":"`+customerID+`","fields":{"contacts":0}}]`)
		remembered := reportedText(t, reportsTo(t, b, keepID))
		expect(t, "the remember report", remembered, `[{"agent":"demo","path":"`+keepID+
			`","memory":"customer-notes","verb":"remember","subject":"`+customerID+`","fields":{"lastTopic":"delivery"}}]`)
	})
}

func TestAC19ALiveRunReportsNothingToTheWorker(t *testing.T) {
	withMemory(t, engine.ModeLive, func(b *bench, _ *memorystep.Store) {
		aboutReads(b, recallID, "input.customerId")
		aboutReads(b, keepID, "input.customerId")
		b.runToRest(decodePlan(t, notesPlan(bothGrants)), map[string]any{
			customerKey: customerID, freeTextKey: parcelLate,
		})
		expect(t, "the reports of a live run", len(b.stub.CallsTo(workertest.EndpointReport, keepID)), 0)
	})
}

const drivePlan = notesHead + `,"knowledge":["policies:read"],"steps":[{"id":"` + searchID + `","kind":"knowledge",` +
	`"set":"policies","verb":"search","forReads":["input.body"],"dataClass":"internal",` +
	`"sources":[{"kind":"connection","location":"Policies","connection":"drive"}]}]}`

func withDriveFake(t *testing.T, asked *int, body func(b *bench)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.engine.Close()
		b.engine = engine.New(engine.Options{
			Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeFakes, IDs: b.ids,
			Logger: slog.New(slog.DiscardHandler), Knowledge: &knowledgestep.Store{
				Driver: fake.New(), Name: fake.Name, Folders: fstest.MapFS{},
			},
		})
		defer b.engine.Close()
		b.stub.On(searchID, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: digitalRefund, Reads: []string{bodyRead}}, nil
			},
			Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
				*asked++
				return wire.FakeResponse{Output: map[string]any{"documents": map[string]any{
					"refunds.md": "# Refund policy\n\nDigital goods get a refund within 14 days.\n",
				}}}, nil
			},
		})
		body(b)
	})
}

func TestKnowledgeTheGuardReadsKnowledgeFakeDocumentsInOnceForAConnectionSource(t *testing.T) {
	asked := 0
	withDriveFake(t, &asked, func(b *bench) {
		input := map[string]any{customerKey: customerID, freeTextKey: digitalRefund}
		first := b.runToRest(decodePlan(t, drivePlan), input)
		time.Sleep(time.Second)
		b.runToRest(decodePlan(t, drivePlan), input)
		passages, _ := b.stepResult(first, searchID).Output.([]any)
		if len(passages) != 1 || !strings.Contains(asText(t, passages[0]), `"name":"drive/Policies"`) {
			t.Fatalf("the search found %v", passages)
		}
		expect(t, "the times the worker was asked for documents", asked, 1)
		expect(t, "the search report", reportedText(t, reportsTo(t, b, searchID)[:1]), `[{"agent":"demo","path":"`+
			searchID+`","set":"policies","verb":"search","question":"refund for digital goods","passages":1}]`)
	})
}

func TestKnowledgeAKnowledgeFakeWhoseDocumentIsNotTextFailsTheSearch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.engine.Close()
		b.engine = engine.New(engine.Options{
			Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeFakes, IDs: b.ids,
			Logger: slog.New(slog.DiscardHandler), Knowledge: &knowledgestep.Store{
				Driver: fake.New(), Name: fake.Name, Folders: fstest.MapFS{},
			},
		})
		defer b.engine.Close()
		b.stub.On(searchID, workertest.Script{Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
			return wire.FakeResponse{Output: map[string]any{"documents": map[string]any{"refunds.md": 3.0}}}, nil
		}})
		runID := b.runToRest(decodePlan(t, drivePlan), map[string]any{customerKey: customerID})
		expect(t, "the run", b.status(runID), "failed")
		if !strings.Contains(b.stepResult(runID, searchID).Error, "needs its text") {
			t.Fatalf("the step failed with %q", b.stepResult(runID, searchID).Error)
		}
	})
}
