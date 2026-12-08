package memorystep_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

type brokenDriver struct {
	*fake.Driver
	failGet    bool
	failPut    bool
	failDelete bool
	conflict   bool
}

func (d *brokenDriver) Get(ctx context.Context, key wire.Key) (wire.Record, bool, error) {
	if d.failGet {
		return wire.Record{}, false, errDown
	}
	return d.Driver.Get(ctx, key)
}

func (d *brokenDriver) PutIfVersion(ctx context.Context, put wire.Put) (wire.PutResult, error) {
	if d.failPut {
		return wire.PutResult{}, errDown
	}
	if d.conflict {
		return wire.PutResult{Outcome: wire.OutcomeConflict}, nil
	}
	return d.Driver.PutIfVersion(ctx, put)
}

func (d *brokenDriver) Delete(ctx context.Context, key wire.Key) (int, error) {
	if d.failDelete {
		return 0, errDown
	}
	return d.Driver.Delete(ctx, key)
}

func TestMemoryAStoreThatDoesNotAnswerFailsTheLineAsAStoreFailure(t *testing.T) {
	for verb, broken := range map[string]*brokenDriver{
		plan.VerbRecall:   {Driver: fake.New(), failGet: true},
		plan.VerbRemember: {Driver: fake.New(), failPut: true},
		plan.VerbForget:   {Driver: fake.New(), failDelete: true},
		"conflict":        {Driver: fake.New(), conflict: true},
	} {
		given := line(verb, "op-1")
		if verb == "conflict" {
			given = line(plan.VerbRemember, "op-1")
		}
		_, err := memorystep.Run(context.Background(), storeOn(t, broken, false), given)
		if !errors.Is(err, memorystep.ErrStore) {
			t.Fatalf("%s gave %v", verb, err)
		}
	}
	if _, err := memorystep.Run(context.Background(), nil, line(plan.VerbRecall, "")); !errors.Is(err,
		memorystep.ErrNoStore) {
		t.Fatalf("no store gave %v", err)
	}
}

func TestMemoryGuard6ASubjectWithTheMarkerIsNotWritten(t *testing.T) {
	driver := fake.New()
	store := storeOn(t, driver, false)
	subject := wire.Subject{
		Tenant: memory.DefaultTenant, SubjectKind: customer, SubjectDigest: memorytest.Digest(t, store.Key, customer, c42),
	}
	if err := memory.Mark(context.Background(), driver, subject, line("", "").Writer.Now); err != nil {
		t.Fatal(err)
	}
	outcome := run(t, store, line(plan.VerbRemember, "op-1"))
	if outcome.Value["marker"] != true {
		t.Fatalf("got %+v", outcome.Value)
	}
	if n, _ := driver.Count(context.Background(), wire.CountOf{Tenant: memory.DefaultTenant, Memory: notes}); n != 0 {
		t.Fatalf("%d records were written", n)
	}
	broken := &brokenDriver{Driver: fake.New(), failGet: true}
	_, err := memorystep.Run(context.Background(), storeOn(t, broken, false), line(plan.VerbRemember, "op-1"))
	if !errors.Is(err, memorystep.ErrStore) {
		t.Fatalf("an unreadable marker gave %v", err)
	}
}

func TestMemoryAKeyOrShapeTheGuardCannotUseFailsTheLine(t *testing.T) {
	store := storeOn(t, fake.New(), false)
	run(t, store, line(plan.VerbRemember, "op-1"))
	keyless := memorystep.Store{Driver: store.Driver, Name: store.Name, Key: store.Key}
	for _, verb := range []string{plan.VerbRecall, plan.VerbRemember} {
		if _, err := memorystep.Run(context.Background(), &keyless, line(verb, "op-2")); !errors.Is(err, memory.ErrKey) {
			t.Fatalf("%s with no sealer gave %v", verb, err)
		}
	}
	given := line(plan.VerbRecall, "")
	given.Step.Shape = json.RawMessage(`[`)
	if _, err := memorystep.Run(context.Background(), store, given); err == nil {
		t.Fatal("a broken shape ran")
	}
	given = line(plan.VerbRemember, "op-3")
	given.With = map[string]any{email: make(chan int)}
	if _, err := memorystep.Run(context.Background(), storeOn(t, fake.New(), false), given); err == nil {
		t.Fatal("a value that cannot be sealed was stored")
	}
	if shown := memorystep.Shown(step(plan.VerbRecall), "plain"); shown != "plain" {
		t.Fatalf("got %v", shown)
	}
}
