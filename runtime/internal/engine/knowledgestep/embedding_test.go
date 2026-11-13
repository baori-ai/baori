package knowledgestep_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

// heldBroken is a store that keeps the model of its sets but cannot say it now.
type heldBroken struct{ wire.Driver }

func (heldBroken) HeldModel(context.Context, string, string) (string, error) {
	return "", errDown
}

func embeddedHolding(t *testing.T, model string) *knowledgestep.Store {
	t.Helper()
	s, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	driver := s.Knowledge(embedded.Name)
	passage := wire.Passage{
		Text: "Digital goods get a refund within 14 days.", Address: "Refund policy", Document: refunds,
		Source: wire.PassageSource{Name: folder}, DataClass: "internal", Date: time.Unix(0, 0).UTC(), Version: "v1",
		Untrusted: true,
	}
	document := wire.Document{
		Set: setName, Source: folder, Document: refunds, Version: "v1", Passages: []wire.Passage{passage},
		Vectors: [][]float64{{1, 0, 0}}, Model: model,
	}
	if _, _, err := driver.StoreDocument(context.Background(), knowledge.Tenant, document); err != nil {
		t.Fatalf("storing: %v", err)
	}
	return &knowledgestep.Store{Driver: driver, Name: embedded.Name}
}

func TestAC31ASearchOfASetPinnedToAnotherModelThanItsStoredVectorsIsRefused(t *testing.T) {
	store := embeddedHolding(t, oldModel)
	set := policies()
	set.Embedding = newModel
	_, err := knowledgestep.Run(context.Background(), store, knowledgestep.Line{Step: set, Question: question})
	if !errors.Is(err, knowledgestep.ErrEmbedding) {
		t.Fatalf("a search under a changed model on the embedded store gave %v", err)
	}
}

func TestAC31ASearchOfASetPinnedToTheModelItsVectorsWereMadeWithRuns(t *testing.T) {
	store := embeddedHolding(t, oldModel)
	set := policies()
	set.Embedding = oldModel
	if outcome := asked(t, store, set); len(outcome.Output) != 1 {
		t.Fatalf("the search gave %v", outcome.Output)
	}
}

func TestAStoreThatCannotSayItsSetsModelFailsTheSearch(t *testing.T) {
	store := &knowledgestep.Store{Driver: heldBroken{Driver: fake.New()}, Name: fake.Name}
	set := policies()
	set.Embedding = newModel
	_, err := knowledgestep.Run(context.Background(), store, knowledgestep.Line{Step: set, Question: question})
	if !errors.Is(err, knowledgestep.ErrStore) || !errors.Is(err, errDown) {
		t.Fatalf("a store that could not say its model gave %v", err)
	}
}
