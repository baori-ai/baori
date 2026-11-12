package engine_test

import (
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	notesName = "customer-notes"
	recallID  = "recall-notes"
	keepID    = "remember-notes"
	notesHead = `{"plan":1,"agent":"demo","version":"1.0.0","input":` + trustInput
)

func notesLine(id, verb string) string {
	return `{"id":"` + id + `","kind":"memory","memory":"` + notesName + `","verb":"` + verb +
		`","subjectKind":"customer","aboutReads":["input.customerId"],` +
		`"shape":{"type":"object","properties":{"lastTopic":{"type":"string"},` +
		`"contacts":{"type":"number","default":0}}},"increment":["contacts"]}`
}

func notesPlan(grants string) string {
	return notesHead + `,"memory":` + grants + `,"steps":[` + notesLine(recallID, "recall") + `,` +
		notesLine(keepID, "remember") + `]}`
}

const bothGrants = `["customer-notes:read","customer-notes:write"]`

const (
	parcelLate    = "my parcel is late"
	bodyRead      = "input.body"
	digitalRefund = "refund for digital goods"
)

// withMemory runs a test on a bench whose engine keeps memory in a session-lived fake store.
func withMemory(t *testing.T, mode string, body func(b *bench, store *memorystep.Store)) {
	t.Helper()
	withMemoryLogged(t, mode, slog.New(slog.DiscardHandler), body)
}

// withMemoryLogged is withMemory with the engine writing its log lines to the logger given.
func withMemoryLogged(t *testing.T, mode string, logger *slog.Logger, body func(b *bench, store *memorystep.Store)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.engine.Close()
		store := &memorystep.Store{Driver: fake.New(), Name: fake.Name, Key: []byte("session key"), Real: false}
		if mode == engine.ModeLive {
			store.Real = true
		}
		b.engine = engine.New(engine.Options{
			Store: b.store, Worker: b.stub, Hub: b.hub, Mode: mode, IDs: b.ids, Logger: logger, Memory: store,
		})
		defer b.engine.Close()
		body(b, store)
	})
}

func aboutReads(b *bench, path, read string) {
	b.stub.On(path, workertest.Script{Map: func(req wire.MapRequest) (wire.MapResponse, error) {
		if req.Part == wire.PartWith {
			return wire.MapResponse{Input: map[string]any{"lastTopic": "delivery"}, Reads: []string{bodyRead}}, nil
		}
		value, _ := json.Marshal(req.Context["input"])
		var input map[string]any
		_ = json.Unmarshal(value, &input)
		return wire.MapResponse{Input: input[strings.TrimPrefix(read, "input.")], Reads: []string{read}}, nil
	}})
}

func TestMemoryGuard8ARunThatRecallsAndRemembersCarriesOnlyTheDigest(t *testing.T) {
	withMemory(t, engine.ModeFakes, func(b *bench, _ *memorystep.Store) {
		aboutReads(b, recallID, "input.customerId")
		aboutReads(b, keepID, "input.customerId")
		runID := b.runToRest(decodePlan(t, notesPlan(bothGrants)), map[string]any{
			customerKey: customerID, freeTextKey: parcelLate,
		})
		expect(t, "the run", b.status(runID), "completed")
		found := b.events(runID)
		for _, event := range found[1:] {
			if data, _ := json.Marshal(event); strings.Contains(string(data), customerID) {
				t.Fatalf("an event after the run input carries the subject id: %s", data)
			}
		}
		recalled := named(found, events.NameMemoryRecalled)
		remembered := named(found, events.NameMemoryRemembered)
		if len(recalled) != 1 || len(remembered) != 1 || !strings.Contains(asText(t, remembered[0]), "hmac-sha256:") {
			t.Fatalf("got %d recalled and %d remembered", len(recalled), len(remembered))
		}
		b.expectValidStream(runID)
	})
}

func TestMemoryGuard7AFakesRunSaysWouldRememberAndTheTopicIsUntrusted(t *testing.T) {
	withMemory(t, engine.ModeFakes, func(b *bench, _ *memorystep.Store) {
		aboutReads(b, recallID, "input.customerId")
		aboutReads(b, keepID, "input.customerId")
		runID := b.runToRest(decodePlan(t, notesPlan(bothGrants)), map[string]any{
			customerKey: customerID, freeTextKey: "refund please",
		})
		text := asText(t, named(b.events(runID), events.NameMemoryRemembered)[0])
		if !strings.Contains(text, `"wouldRemember":true`) || !strings.Contains(text, `"untrusted":["lastTopic"]`) {
			t.Fatalf("memory.remembered carries %s", text)
		}
	})
}

func TestMemoryGuard4ARunWhoseAboutReadsFreeTextIsRefusedWithTheRulingBSentence(t *testing.T) {
	withMemory(t, engine.ModeLive, func(b *bench, _ *memorystep.Store) {
		aboutReads(b, recallID, bodyRead)
		runID := b.runToRest(decodePlan(t, notesPlan(bothGrants)), map[string]any{
			customerKey: customerID, freeTextKey: "c-1",
		})
		expect(t, "the run", b.status(runID), "failed")
		failed := b.stepResult(runID, recallID)
		if !strings.Contains(failed.Error, "reads input.body, which is untrusted, and only a trusted value may name") {
			t.Fatalf("the recall failed with %q", failed.Error)
		}
	})
}

func TestMemoryALineItsPlanDoesNotGrantIsRefused(t *testing.T) {
	withMemory(t, engine.ModeFakes, func(b *bench, _ *memorystep.Store) {
		aboutReads(b, recallID, "input.customerId")
		aboutReads(b, keepID, "input.customerId")
		runID := b.runToRest(decodePlan(t, notesPlan(`["customer-notes:write"]`)), map[string]any{
			customerKey: customerID, freeTextKey: "x",
		})
		failed := b.stepResult(runID, recallID)
		if !strings.Contains(failed.Error, "Add customer-notes:read under memory") {
			t.Fatalf("the recall failed with %q", failed.Error)
		}
	})
}
