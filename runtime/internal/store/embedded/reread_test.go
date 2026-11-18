package embedded_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

// beforeReRead is the schema version before the knowledge re-read plans.
const beforeReRead = 6

func TestAC47TheEmbeddedReReadVersionStepsDownSoThePreviousReleaseOpensTheStoreAndForgetsThePlan(t *testing.T) {
	ctx := context.Background()
	path := pathIn(t)
	s := open(t, path)
	k := s.Knowledge(embedded.Name)
	document := wire.Document{
		Set: "policies", Source: "folder", Document: "returns.md", Version: "v1", Model: "small",
		Passages: []wire.Passage{{Text: "back in 30 days", Address: "Returns", Document: "returns.md"}},
		Vectors:  [][]float64{{1, 0, 0}},
	}
	if _, _, err := k.StoreDocument(ctx, "t", document); err != nil {
		t.Fatal(err)
	}
	planned := store.ReRead{Set: "policies", From: "small", To: "large", Copy: store.ReReadCopy("policies", "large")}
	if err := k.PlanReRead(ctx, "t", planned); err != nil {
		t.Fatal(err)
	}
	current := s.Current()
	for range current - beforeReRead {
		if err := s.StepDown(ctx); err != nil {
			t.Fatalf("stepping down: %v", err)
		}
	}
	_ = s.Close()
	older, err := embedded.OpenAt(ctx, path, beforeReRead)
	if err != nil {
		t.Fatalf("the previous release could not open the stepped down store: %v", err)
	}
	counted, err := older.Knowledge(embedded.Name).Count(ctx, wire.Scope{Tenant: "t"})
	_ = older.Close()
	if counted.Documents != 1 {
		t.Fatalf("the previous release reads %+v (%v)", counted, err)
	}
	again := open(t, path)
	defer func() { _ = again.Close() }()
	if found, _ := again.Version(ctx); found != current {
		t.Fatalf("migrating forward again gave version %d", found)
	}
	if _, found, err := again.Knowledge(embedded.Name).ReReadOf(ctx, "t", "policies"); found {
		t.Fatalf("a re-read pending before the rollback came back (%v)", err)
	}
}
