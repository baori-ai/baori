package engine_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func failingWith(b *bench, path string) {
	b.stub.On(path, workertest.Script{Map: func(req wire.MapRequest) (wire.MapResponse, error) {
		if req.Part == wire.PartWith {
			return wire.MapResponse{}, errors.New("no topic for " + customerID)
		}
		return wire.MapResponse{Input: customerID, Reads: []string{"input." + customerKey}}, nil
	}})
}

func TestAc20MemoryGuard8NoEventOrLogLineOfAFakesRunCarriesTheSubjectId(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	withMemoryLogged(t, engine.ModeFakes, logger, func(b *bench, store *memorystep.Store) {
		aboutReads(b, recallID, "input.customerId")
		aboutReads(b, keepID, "input.customerId")
		input := map[string]any{customerKey: customerID, freeTextKey: parcelLate}
		done := b.runToRest(decodePlan(t, notesPlan(bothGrants)), input)
		expect(t, "the first run", b.status(done), "completed")
		failingWith(b, keepID)
		failed := b.runToRest(decodePlan(t, notesPlan(bothGrants)), input)
		expect(t, "the second run", b.status(failed), "failed")
		digest := memorytest.Digest(t, store.Key, "customer", customerID)
		for _, runID := range []string{done, failed} {
			assertDigestOnly(t, b.events(runID), digest)
		}
		if logs.Len() == 0 || strings.Contains(logs.String(), customerID) {
			t.Fatalf("the log lines carry the subject id or are empty: %s", logs.String())
		}
		if input[customerKey] != customerID {
			t.Fatalf("hiding changed the run input itself: %v", input)
		}
	})
}

func TestMemoryRule13TheGuardTagsARunWithTheSubjectItTouched(t *testing.T) {
	withMemory(t, engine.ModeFakes, func(b *bench, store *memorystep.Store) {
		aboutReads(b, recallID, "input.customerId")
		aboutReads(b, keepID, "input.customerId")
		runID := b.runToRest(decodePlan(t, notesPlan(bothGrants)), map[string]any{customerKey: customerID})
		tagged, err := b.store.RunsAbout("customer:" + memorytest.Digest(t, store.Key, "customer", customerID))
		if err != nil || len(tagged) != 1 || tagged[0].ID != runID {
			t.Fatalf("got %v %v", tagged, err)
		}
	})
}

func assertDigestOnly(t *testing.T, found []events.Event, digest string) {
	t.Helper()
	for _, event := range found {
		if data, _ := json.Marshal(event); strings.Contains(string(data), customerID) {
			t.Fatalf("an event carries the subject id: %s", data)
		}
	}
	if found[0].Input != nil && !strings.Contains(asText(t, found[0]), digest) {
		t.Fatalf("the run input shows %s, want the digest in place of the id", asText(t, found[0]))
	}
}
