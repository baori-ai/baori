package memorystep_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestAc70APersonalMemoryWithNoKeyIsRefusedNamingTheKeyAndTheFix(t *testing.T) {
	err := memorystep.Unsealable(&memorystep.Store{NoDriver: "later"}, "notes", step(plan.VerbRecall))
	if err == nil || !strings.Contains(err.Error(), "BAORI_MEMORY_KEY, which is not set; set BAORI_MEMORY_KEY") ||
		!strings.Contains(err.Error(), "step notes uses customer-notes") {
		t.Fatalf("got %v", err)
	}
	if err := memorystep.Unsealable(nil, "notes", step(plan.VerbRecall)); err == nil {
		t.Fatal("a guard with no store took a personal memory")
	}
	if err := memorystep.Unsealable(storeOn(t, fake.New(), false), "notes", step(plan.VerbRecall)); err != nil {
		t.Fatalf("a store with a key was refused: %v", err)
	}
	plain := step(plan.VerbRecall)
	plain.Shape = json.RawMessage(`{"type":"object","properties":{"contacts":{"type":"number","default":0}}}`)
	if err := memorystep.Unsealable(nil, "notes", plain); err != nil {
		t.Fatalf("a memory with no personal field was refused: %v", err)
	}
}

func TestAc70AMemoryWhoseShapeCannotBeReadIsRefusedWithASentence(t *testing.T) {
	broken := step(plan.VerbRecall)
	broken.Shape = json.RawMessage(`{"properties":[1]}`)
	for _, store := range []*memorystep.Store{nil, storeOn(t, fake.New(), false)} {
		err := memorystep.Unsealable(store, "notes", broken)
		if err == nil || !strings.Contains(err.Error(), "step notes uses customer-notes, whose memory shape the guard "+
			"cannot read, so it cannot tell whether the memory keeps personal fields") {
			t.Fatalf("a shape that cannot be read was let through: %v", err)
		}
	}
}

func TestAc70AStoreWithNoDriverFailsTheLineWithItsOwnSentence(t *testing.T) {
	store := &memorystep.Store{NoDriver: "the live store arrives in run 2"}
	_, err := memorystep.Run(context.Background(), store, memorystep.Line{Step: step(plan.VerbRecall), Subject: c42})
	if !errors.Is(err, memorystep.ErrNoStore) || !strings.HasSuffix(err.Error(), "the live store arrives in run 2") {
		t.Fatalf("got %v", err)
	}
	if err := store.Missing(); !errors.Is(err, memorystep.ErrNoStore) {
		t.Fatalf("missing gave %v", err)
	}
	if err := storeOn(t, fake.New(), false).Missing(); err != nil {
		t.Fatalf("a store with a driver is missing: %v", err)
	}
}
