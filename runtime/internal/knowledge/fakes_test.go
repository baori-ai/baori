package knowledge_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func driveSet() *plan.Step {
	return &plan.Step{
		ID: policiesSet, Kind: plan.KindKnowledge, Set: policiesSet, DataClass: "internal",
		Sources: []plan.KnowledgeSource{{Kind: plan.SourceFolder, Location: "knowledge/policies"}, {
			Kind: plan.SourceConnection, Connection: driveConnection, Location: "Policies",
		}},
	}
}

func readFakes(set *plan.Step, documents map[string]string) (knowledge.Synced, error) {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	return knowledge.ReadFakes(context.Background(), fake.New(), set, documents, at)
}

func TestKnowledgeFakeDocumentsAreReadInUnderTheConnectionTheyStandFor(t *testing.T) {
	source, ok := knowledge.ConnectionSource(driveSet())
	if !ok || source.Connection != driveConnection {
		t.Fatalf("got %+v %v", source, ok)
	}
	synced, err := readFakes(driveSet(), map[string]string{
		"gift-cards.md": "# Gift cards\n\nGift cards never expire.\n", "repairs.md": "Repairs take a week.\n",
	})
	if err != nil || synced.Documents != 2 || synced.Passages == 0 {
		t.Fatalf("got %+v %v", synced, err)
	}
}

func TestKnowledgeFakeDocumentsNeedAConnectionSourceAndASetAsStrictAsThem(t *testing.T) {
	folderOnly := driveSet()
	folderOnly.Sources = folderOnly.Sources[:1]
	if _, ok := knowledge.ConnectionSource(folderOnly); ok {
		t.Fatal("a folder was taken for a connection")
	}
	if synced, err := readFakes(folderOnly, map[string]string{"a.md": "text"}); err != nil || synced.Documents != 0 {
		t.Fatalf("got %+v %v", synced, err)
	}
	looser := map[string]string{"a.md": "---\ndataClass: public\n---\ntext"}
	if _, err := readFakes(driveSet(), looser); !errors.Is(err, knowledge.ErrLooser) {
		t.Fatalf("got %v", err)
	}
}
