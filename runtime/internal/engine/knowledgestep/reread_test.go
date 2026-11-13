package knowledgestep_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	oldModel = "openai:text-embedding-3-small"
	newModel = "openai:text-embedding-3-large"
)

// pinnedTo declares that the stored vectors were made with one model, as a store holding the old copy does.
type pinnedTo struct{ wire.Driver }

func (p pinnedTo) Declare() wire.Declaration {
	declared := p.Driver.Declare()
	declared.Embedding = &wire.Embedding{Model: oldModel, Dimensions: 3}
	return declared
}

func firstText(t *testing.T, outcome knowledgestep.Outcome) string {
	t.Helper()
	first, _ := outcome.Output[0].(map[string]any)
	text, _ := first["text"].(string)
	return text
}

func asked(t *testing.T, store *knowledgestep.Store, set *plan.Step) knowledgestep.Outcome {
	t.Helper()
	outcome, err := knowledgestep.Run(context.Background(), store, knowledgestep.Line{Step: set, Question: question})
	if err != nil || len(outcome.Output) == 0 {
		t.Fatalf("searching gave %v (%v)", outcome.Output, err)
	}
	return outcome
}

func TestAC30APlannedReReadAnswersFromTheOldCopyThenSwitchesInOneStep(t *testing.T) {
	store := &knowledgestep.Store{Driver: pinnedTo{Driver: fake.New()}, Name: fake.Name, Folders: shop()}
	set := policies()
	set.Embedding = newModel
	line := knowledgestep.Line{Step: set, Question: question}
	if _, err := knowledgestep.Run(context.Background(), store, line); !errors.Is(err, knowledgestep.ErrEmbedding) {
		t.Fatalf("a changed model with no planned re-read gave %v", err)
	}
	store.PlanReRead(knowledgestep.ReRead{Set: setName, From: oldModel, To: newModel})
	newer := shop()
	newer[refunds] = &fstest.MapFile{Data: []byte("# Refund policy\n\n## Digital goods\n\nDigital goods get a refund " +
		"within 30 days, the new rule.\n")}
	copyStep, err := store.ReReadStep(set)
	if err != nil {
		t.Fatal(err)
	}
	reader := &knowledgestep.Store{Driver: store.Driver, Folders: newer}
	if _, err := reader.ReadIn(context.Background(), copyStep); err != nil {
		t.Fatal(err)
	}
	before := asked(t, store, set)
	if strings.Contains(firstText(t, before), "30 days") || before.Value["embedding"] != oldModel {
		t.Fatalf("before the re-read completed the search gave %q under %v", firstText(t, before), before.Value["embedding"])
	}
	if err := store.CompleteReRead(setName); err != nil {
		t.Fatal(err)
	}
	after := asked(t, store, set)
	if !strings.Contains(firstText(t, after), "30 days") || after.Value["embedding"] != newModel {
		t.Fatalf("after the re-read the search gave %q under %v", firstText(t, after), after.Value["embedding"])
	}
}

func TestAC30AReReadThatWasNeverPlannedCannotBeReadOrCompleted(t *testing.T) {
	store := &knowledgestep.Store{Driver: fake.New()}
	if _, err := store.ReReadStep(policies()); !errors.Is(err, knowledgestep.ErrNoReRead) {
		t.Fatalf("reading an unplanned re-read gave %v", err)
	}
	if err := store.CompleteReRead(setName); !errors.Is(err, knowledgestep.ErrNoReRead) {
		t.Fatalf("completing an unplanned re-read gave %v", err)
	}
	store.PlanReRead(knowledgestep.ReRead{Set: setName, From: oldModel, To: newModel})
	if step, err := store.ReReadStep(policies()); err != nil || step.Set != knowledgestep.CopyName(setName, newModel) ||
		step.Embedding != newModel {
		t.Fatalf("the re-read step is %+v (%v)", step, err)
	}
}
