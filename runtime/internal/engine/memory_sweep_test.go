package engine_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/events"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	mwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func TestTheExpirySweepOfARunningGuardRemovesMemoryRecordsPastTheirKeepDays(t *testing.T) {
	driver := fake.New()
	now := instantClock{}.Now()
	ctx := context.Background()
	for name, expires := range map[string]time.Time{"old": now.Add(-time.Hour), "new": now.Add(time.Hour)} {
		key := memoryrules.KeyOf("customer-notes", subjectKind, name)
		if _, err := driver.PutIfVersion(ctx, mwire.Put{Key: key, Expires: &expires}); err != nil {
			t.Fatal(err)
		}
	}
	e := engine.New(engine.Options{
		Store: memory.New(), Worker: workertest.New(), Hub: events.NewHub(), Mode: engine.ModeFakes,
		Clock: instantClock{}, Logger: discardLogger(), Memory: &memorystep.Store{Driver: driver, Name: fake.Name},
	})
	defer e.Close()
	if err := e.ExpireDue(); err != nil {
		t.Fatal(err)
	}
	if count, _ := driver.Count(ctx, mwire.CountOf{Tenant: memoryrules.DefaultTenant}); count != 1 {
		t.Fatalf("%d records left, want only the one not past its date", count)
	}
	if _, kept, _ := driver.Get(ctx, memoryrules.KeyOf("customer-notes", subjectKind, "new")); !kept {
		t.Fatal("the record not past its date was swept")
	}
}
