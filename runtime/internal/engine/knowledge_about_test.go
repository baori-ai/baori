package engine_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func aboutKey() []byte {
	return []byte("session key")
}

func contractOf(t *testing.T, driver *fake.Driver, id, text string) {
	t.Helper()
	_, _, err := driver.StoreDocument(context.Background(), memory.DefaultTenant, kwire.Document{
		Set: "policies", Source: "contracts", Document: id + ".md", Version: "1", SubjectKind: subjectKind,
		SubjectDigest: memorytest.Digest(t, aboutKey(), subjectKind, id),
		Passages: []kwire.Passage{{
			Text: text, Address: id + ".md#1", Document: id + ".md", DataClass: "internal",
			Version: "1",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func aboutPlan(read string) string {
	return notesHead + `,"knowledge":["policies:read"],"steps":[{"id":"` + searchID + `","kind":"knowledge",` +
		`"set":"policies","verb":"search","forReads":["input.body"],"subjectKind":"customer","aboutReads":["` + read +
		`"],"dataClass":"internal","sources":[{"kind":"folder","location":"knowledge/policies"}]}]}`
}

func withAbout(t *testing.T, read string, body func(b *bench, runID string)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.engine.Close()
		driver := fake.New()
		contractOf(t, driver, customerID, "the refund contract of this customer")
		contractOf(t, driver, "c-88", "the refund contract of another customer")
		folder := fstest.MapFS{"knowledge/policies/refunds.md": &fstest.MapFile{
			Data: []byte("# Refund policy\n\nDigital goods get a refund within 14 days.\n"),
		}}
		b.engine = engine.New(engine.Options{
			Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeFakes, IDs: b.ids,
			Logger: slog.New(slog.DiscardHandler), Knowledge: &knowledgestep.Store{
				Driver: driver, Name: fake.Name, Folders: folder, Key: aboutKey(),
			},
		})
		defer b.engine.Close()
		b.stub.On(searchID, workertest.Script{Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			if req.Part == wire.PartAbout {
				return wire.MapResponse{Input: customerID, Reads: []string{read}}, nil
			}
			return wire.MapResponse{Input: "refund contract", Reads: []string{bodyRead}}, nil
		}})
		runID := b.runToRest(decodePlan(t, aboutPlan(read)), map[string]any{
			customerKey: customerID, freeTextKey: "refund contract",
		})
		body(b, runID)
	})
}

func TestKnowledgeDriver8ASearchAboutASubjectFindsOnlyThatSubjectsPassages(t *testing.T) {
	withAbout(t, customerIDRead, func(b *bench, runID string) {
		expect(t, "the run", b.status(runID), "completed")
		data, _ := json.Marshal(b.stepResult(runID, searchID).Output)
		if !strings.Contains(string(data), customerID+".md#1") || strings.Contains(string(data), "c-88") {
			t.Fatalf("the search about %s gave %s", customerID, data)
		}
		searched := asText(t, named(b.events(runID), events.NameKnowledgeSearched)[0])
		if !strings.Contains(searched, memorytest.Digest(t, aboutKey(), "customer", customerID)) {
			t.Fatalf("knowledge.searched carries %s", searched)
		}
		for _, event := range b.events(runID) {
			if strings.Contains(asText(t, event), `"`+customerID+`"`) {
				t.Fatalf("an event carries the subject id: %s", asText(t, event))
			}
		}
		b.expectValidStream(runID)
	})
}

func TestKnowledgeGuardASearchAboutAnUntrustedValueIsRefused(t *testing.T) {
	withAbout(t, bodyRead, func(b *bench, runID string) {
		expect(t, "the run", b.status(runID), "failed")
		if failed := b.stepResult(runID, searchID); !strings.Contains(failed.Error, "only a trusted value may name") {
			t.Fatalf("the search failed with %q", failed.Error)
		}
	})
}

func TestKnowledgeSyncedIsSaidWithCountsWhenASetIsReadIn(t *testing.T) {
	withAbout(t, customerIDRead, func(b *bench, runID string) {
		synced := named(b.events(runID), events.NameKnowledgeSynced)
		if len(synced) != 1 || !strings.Contains(asText(t, synced[0]), `"documents":1`) ||
			strings.Contains(asText(t, synced[0]), "Refund policy") {
			t.Fatalf("knowledge.synced: %v", synced)
		}
	})
}
