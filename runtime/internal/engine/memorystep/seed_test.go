package memorystep_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const seeded = "seeded"

func seeds(subject string, fields any) map[string]any {
	return map[string]any{"records": map[string]any{subject: fields}}
}

func seed(t *testing.T, store *memorystep.Store, answer any) error {
	t.Helper()
	return store.Seed(context.Background(), step(plan.VerbRecall), answer, line(plan.VerbRecall, "").Writer)
}

func TestMemoryFakeRecordsAreSeededOnceASessionAndKeepWhatWasRemembered(t *testing.T) {
	store := storeOn(t, fake.New(), false)
	if !store.Seeds(notes) {
		t.Fatal("a fresh session does not wait for its seeds")
	}
	if err := seed(t, store, seeds(c42, map[string]any{topic: seeded})); err != nil {
		t.Fatal(err)
	}
	if store.Seeds(notes) || run(t, store, line(plan.VerbRecall, "")).Output[topic] != seeded {
		t.Fatal("the seed was not written once")
	}
	run(t, store, line(plan.VerbRemember, "op-1"))
	if err := seed(t, store, seeds(c42, map[string]any{topic: "again"})); err != nil {
		t.Fatal(err)
	}
	if got := run(t, store, line(plan.VerbRecall, "")).Output[topic]; got != refund {
		t.Fatalf("a second seed overwrote what was remembered: %v", got)
	}
}

func TestMemoryFakeSeedsLeaveAKeptRecordAndARealStoreAlone(t *testing.T) {
	store := storeOn(t, fake.New(), false)
	run(t, store, line(plan.VerbRemember, "op-1"))
	if err := seed(t, store, seeds(c42, map[string]any{topic: seeded})); err != nil {
		t.Fatal(err)
	}
	if got := run(t, store, line(plan.VerbRecall, "")).Output[topic]; got != refund {
		t.Fatalf("a seed overwrote a kept record: %v", got)
	}
	live := storeOn(t, fake.New(), true)
	if live.Seeds(notes) || seed(t, live, seeds(c42, map[string]any{topic: seeded})) != nil {
		t.Fatal("a real store takes seeds")
	}
	var none *memorystep.Store
	if none.Seeds(notes) {
		t.Fatal("no store waits for seeds")
	}
}

func TestMemoryFakeSeedsThatAreNotFieldsBySubjectAreRefused(t *testing.T) {
	if err := seed(t, storeOn(t, fake.New(), false), seeds(c42, "text")); !errors.Is(err, memorystep.ErrSeed) {
		t.Fatalf("got %v", err)
	}
	down := storeOn(t, &brokenDriver{Driver: fake.New(), failGet: true}, false)
	if err := seed(t, down, seeds(c42, map[string]any{topic: seeded})); !errors.Is(err, errDown) {
		t.Fatalf("a store that cannot be read gave %v", err)
	}
	unnamed := storeOn(t, fake.New(), false)
	if err := seed(t, unnamed, seeds("", map[string]any{topic: seeded})); err == nil {
		t.Fatal("a seed with no subject was written")
	}
}
