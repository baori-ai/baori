package sqlstore_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

const (
	smallModel = "openai:text-embedding-3-small"
	otherModel = "mistral:mistral-embed"
	pinFolder  = "folder"
)

func embeddedDocument(name, model string) wire.Document {
	passage := wire.Passage{
		Text: "money back within 14 days", Address: name, Document: name, Source: wire.PassageSource{Name: pinFolder},
		DataClass: "internal", Date: time.Unix(0, 0).UTC(), Version: "v1", Untrusted: true,
	}
	return wire.Document{
		Set: markerSet, Source: pinFolder, Document: name, Version: "v1", Passages: []wire.Passage{passage},
		Vectors: [][]float64{{1, 0, 0}}, Model: model,
	}
}

func pinnedKnowledge(t *testing.T) *sqlstore.Knowledge {
	t.Helper()
	s := open(t)
	t.Cleanup(func() { _ = s.Close() })
	k := s.Knowledge(embedded.Name)
	if _, _, err := k.StoreDocument(context.Background(), "t1", embeddedDocument("returns.md", smallModel)); err != nil {
		t.Fatalf("storing the first embedded document: %v", err)
	}
	return k
}

func TestAC31AStoreRefusesADocumentEmbeddedWithAnotherModelThanItsSetHolds(t *testing.T) {
	k := pinnedKnowledge(t)
	_, _, err := k.StoreDocument(context.Background(), "t1", embeddedDocument("delivery.md", otherModel))
	if !errors.Is(err, sqlstore.ErrMixedVectors) {
		t.Fatalf("vectors of another model of the same dimension were not refused: %v", err)
	}
	if _, _, err := k.StoreDocument(context.Background(), "t1", embeddedDocument("sizes.md", "")); err == nil {
		t.Fatalf("vectors with no named model went into a set that holds a model")
	}
}

func TestAC31AStoreSaysWhichModelASetsVectorsWereMadeWith(t *testing.T) {
	k := pinnedKnowledge(t)
	ctx := context.Background()
	held, err := k.HeldModel(ctx, "t1", markerSet)
	if err != nil || held != smallModel {
		t.Fatalf("the held model is %q (%v)", held, err)
	}
	if other, err := k.HeldModel(ctx, "t2", markerSet); err != nil || other != "" {
		t.Fatalf("another tenant's set holds %q (%v)", other, err)
	}
	if _, _, err := k.StoreDocument(ctx, "t1", embeddedDocument("delivery.md", smallModel)); err != nil {
		t.Fatalf("vectors of the set's own model were refused: %v", err)
	}
}

func TestAC31ASetWhoseEveryDocumentIsReEmbeddedTakesTheNewModel(t *testing.T) {
	k := pinnedKnowledge(t)
	ctx := context.Background()
	if _, _, err := k.StoreDocument(ctx, "t1", embeddedDocument("returns.md", otherModel)); err != nil {
		t.Fatalf("re-embedding the only document of a set was refused: %v", err)
	}
	if held, err := k.HeldModel(ctx, "t1", markerSet); err != nil || held != otherModel {
		t.Fatalf("after the re-read the set holds %q (%v)", held, err)
	}
}

func TestAC31ASetWithNoDocumentLeftHoldsNoModel(t *testing.T) {
	k := pinnedKnowledge(t)
	ctx := context.Background()
	if _, err := k.DeleteDocument(ctx, wire.Scope{Tenant: "t1", Set: markerSet}, "returns.md"); err != nil {
		t.Fatal(err)
	}
	if held, err := k.HeldModel(ctx, "t1", markerSet); err != nil || held != "" {
		t.Fatalf("an empty set holds %q (%v)", held, err)
	}
}
