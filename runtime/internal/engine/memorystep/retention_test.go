package memorystep_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func keptFor(verb string, days int, at time.Time, op string) memorystep.Line {
	given := line(verb, op)
	given.Step.KeepDays = days
	given.Writer.Now = at
	return given
}

func TestARecordPastItsKeepDaysIsRecalledAsAbsentAndARememberStartsItAfresh(t *testing.T) {
	store := storeOn(t, fake.New(), false)
	written := time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)
	run(t, store, keptFor(plan.VerbRemember, 30, written, "op-1"))
	atDate := run(t, store, keptFor(plan.VerbRecall, 30, written.AddDate(0, 0, 30), ""))
	if atDate.Output[contacts] != 1.0 || atDate.Value["defaults"] != nil {
		t.Fatalf("a record exactly at its date was not recalled: %v", atDate.Output)
	}
	later := written.AddDate(0, 0, 31)
	expired := run(t, store, keptFor(plan.VerbRecall, 30, later, ""))
	if expired.Value["defaults"] != true || !reflect.DeepEqual(expired.Output, map[string]any{contacts: 0.0}) {
		t.Fatalf("an expired record was recalled: %v, %v", expired.Output, expired.Value)
	}
	run(t, store, keptFor(plan.VerbRemember, 30, later, "op-2"))
	again := run(t, store, keptFor(plan.VerbRecall, 30, later, ""))
	if again.Output[contacts] != 1.0 || again.Value["defaults"] != nil {
		t.Fatalf("a remember after expiry did not start afresh: %v", again.Output)
	}
}

func TestTheSweepRemovesTheRecordsPastTheirDateAndAStoreWithNoDriverHasNoneToSweep(t *testing.T) {
	driver := fake.New()
	store := storeOn(t, driver, false)
	written := time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)
	run(t, store, keptFor(plan.VerbRemember, 1, written, "op-1"))
	ctx := context.Background()
	if err := store.Sweep(ctx, written.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	if count, _ := driver.Count(ctx, wire.CountOf{Tenant: memory.DefaultTenant}); count != 1 {
		t.Fatalf("a record at its date was swept: %d left", count)
	}
	if err := store.Sweep(ctx, written.AddDate(0, 0, 2)); err != nil {
		t.Fatal(err)
	}
	if count, _ := driver.Count(ctx, wire.CountOf{Tenant: memory.DefaultTenant}); count != 0 {
		t.Fatalf("%d records past their date were kept", count)
	}
	var none *memorystep.Store
	if err := none.Sweep(ctx, written); err != nil {
		t.Fatal(err)
	}
}

func TestTheSweepScansTheStoreAtMostOnceEachSweepEvery(t *testing.T) {
	driver := fake.New()
	store := storeOn(t, driver, false)
	written := time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)
	ctx := context.Background()
	first := written.AddDate(0, 0, 3)
	if err := store.Sweep(ctx, first); err != nil {
		t.Fatal(err)
	}
	run(t, store, keptFor(plan.VerbRemember, 1, written, "op-1"))
	if err := store.Sweep(ctx, first.Add(memory.SweepEvery-time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if count, _ := driver.Count(ctx, wire.CountOf{Tenant: memory.DefaultTenant}); count != 1 {
		t.Fatalf("a sweep inside SweepEvery scanned the store: %d left", count)
	}
	if err := store.Sweep(ctx, first.Add(memory.SweepEvery)); err != nil {
		t.Fatal(err)
	}
	if count, _ := driver.Count(ctx, wire.CountOf{Tenant: memory.DefaultTenant}); count != 0 {
		t.Fatalf("a sweep after SweepEvery kept %d records past their date", count)
	}
}

func TestFR16ADurableStoreIsScannedAtMostOnceEachDurableSweepEvery(t *testing.T) {
	driver := fake.New()
	store := storeOn(t, driver, false)
	store.Durable = true
	written := time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)
	ctx := context.Background()
	first := written.AddDate(0, 0, 3)
	if err := store.Sweep(ctx, first); err != nil {
		t.Fatal(err)
	}
	run(t, store, keptFor(plan.VerbRemember, 1, written, "op-1"))
	if err := store.Sweep(ctx, first.Add(memory.SweepEvery)); err != nil {
		t.Fatal(err)
	}
	if count, _ := driver.Count(ctx, wire.CountOf{Tenant: memory.DefaultTenant}); count != 1 {
		t.Fatalf("a durable store was scanned inside DurableSweepEvery: %d left", count)
	}
	if err := store.Sweep(ctx, first.Add(memory.DurableSweepEvery)); err != nil {
		t.Fatal(err)
	}
	if count, _ := driver.Count(ctx, wire.CountOf{Tenant: memory.DefaultTenant}); count != 0 {
		t.Fatalf("a sweep after DurableSweepEvery kept %d records past their date", count)
	}
}
