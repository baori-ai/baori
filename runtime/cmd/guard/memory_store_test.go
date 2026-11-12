package main

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
)

func envWith(value string) func(string) string {
	return func(string) string { return value }
}

func TestMemoryFakesKeepsMemoryForTheSessionUnderASessionKey(t *testing.T) {
	store, err := memoryOf(serving{options: serveOptions{mode: engine.ModeFakes}, env: envWith("")})
	if err != nil || store == nil || store.Name != fake.Name || store.Real || store.Sealer == nil || len(store.Key) != 32 {
		t.Fatalf("got %+v, %v", store, err)
	}
}

func TestMemoryLiveReadsItsKeyFromTheEnvironmentAndRefusesABadOne(t *testing.T) {
	live := serveOptions{mode: engine.ModeLive}
	for _, value := range []string{"", strings.Repeat("ab", 32)} {
		if store, err := memoryOf(serving{options: live, env: envWith(value)}); store != nil || err != nil {
			t.Fatalf("%q gave %+v, %v", value, store, err)
		}
	}
	if _, err := memoryOf(serving{options: live, env: envWith("short")}); err == nil ||
		!strings.Contains(err.Error(), "BAORI_MEMORY_KEY is not 32 bytes") {
		t.Fatalf("a bad key gave %v", err)
	}
}

func TestKnowledgeFakesSearchesFoldersOfTheProjectAndLiveHasNoDriverYet(t *testing.T) {
	if store := knowledgeOf(serving{options: serveOptions{mode: engine.ModeFakes}}); store == nil ||
		store.Folders == nil || store.Name != "fake" {
		t.Fatalf("got %+v", store)
	}
	if store := knowledgeOf(serving{options: serveOptions{mode: engine.ModeLive}}); store != nil {
		t.Fatalf("live got %+v", store)
	}
}
