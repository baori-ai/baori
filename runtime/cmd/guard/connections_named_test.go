package main

import (
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/models"
)

func TestEachConnectionTheModelTableUsesIsNamedOnceInOrder(t *testing.T) {
	const shared = "main"
	table := &models.Table{
		Models:     map[string][]models.Entry{"default": {{Connection: shared}, {Connection: "spare"}, {Connection: shared}}},
		Embeddings: map[string]models.Embedding{"small": {Connection: "vectors"}, "large": {Connection: shared}},
	}
	if got := connectionsOf(table); !slices.Equal(got, []string{shared, "spare", "vectors"}) {
		t.Errorf("the table uses the connections %v", got)
	}
}

func TestTheGuardKeepsTheOneLicenceClockItWasHanded(t *testing.T) {
	handed := licence.NewClock(time.Now, t.TempDir())
	if got := licenceClockOf(serving{licenceClock: handed}, func(string) string { return "" }); got != handed {
		t.Error("the guard made a second licence clock")
	}
}
