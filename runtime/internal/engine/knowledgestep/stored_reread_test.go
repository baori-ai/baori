package knowledgestep_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

// unreadPlans is a store whose planned re-reads cannot be read.
type unreadPlans struct{ *sqlstore.Knowledge }

func (unreadPlans) ReReadOf(context.Context, string, string) (store.ReRead, bool, error) {
	return store.ReRead{}, false, errDown
}

func storedSet(t *testing.T) *sqlstore.Knowledge {
	t.Helper()
	s, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	k := s.Knowledge(embedded.Name)
	passage := wire.Passage{Text: question, Address: "Refunds", Document: "refunds.md", Untrusted: true}
	document := wire.Document{
		Set: setName, Source: folder, Document: "refunds.md", Version: "v1", Model: oldModel,
		Passages: []wire.Passage{passage}, Vectors: [][]float64{{1, 0, 0}},
	}
	if _, _, err := k.StoreDocument(context.Background(), knowledge.Tenant, document); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYAC48TheOldVectorsAnswerWhileTheStoreKeepsAReReadPlanned(t *testing.T) {
	ctx := context.Background()
	k := storedSet(t)
	set := policies()
	set.Embedding = newModel
	line := knowledgestep.Line{Step: set, Question: question}
	_, err := knowledgestep.Run(ctx, &knowledgestep.Store{Driver: k}, line)
	if !errors.Is(err, knowledgestep.ErrEmbedding) {
		t.Fatalf("a changed model with no planned re-read gave %v", err)
	}
	planned := store.ReRead{Set: setName, From: oldModel, To: newModel, Copy: store.ReReadCopy(setName, newModel)}
	if err := k.PlanReRead(ctx, knowledge.Tenant, planned); err != nil {
		t.Fatal(err)
	}
	outcome := asked(t, &knowledgestep.Store{Driver: k}, set)
	if outcome.Value["embedding"] != oldModel {
		t.Fatalf("during the re-read the search ran under %v", outcome.Value["embedding"])
	}
	set.Embedding = "mistral:mistral-embed"
	if _, err := knowledgestep.Run(ctx, &knowledgestep.Store{Driver: k}, line); err == nil {
		t.Fatalf("a model the planned re-read is not to gave %v", err)
	}
	broken := &knowledgestep.Store{Driver: unreadPlans{k}}
	if _, err := knowledgestep.Run(ctx, broken, line); !errors.Is(err, knowledgestep.ErrStore) {
		t.Fatalf("a store whose plans cannot be read gave %v", err)
	}
}
