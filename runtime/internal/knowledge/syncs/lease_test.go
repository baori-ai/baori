package syncs_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

type brokenLeases struct{ *memory.Store }

var errLeases = errors.New("the store is gone")

func (brokenLeases) TakeLease(store.Lease, time.Time) (store.Lease, bool, error) {
	return store.Lease{}, false, errLeases
}

func (brokenLeases) HeldLease(string, string, time.Time) (store.Lease, bool, error) {
	return store.Lease{}, false, errLeases
}

func TestAC120TwoGuardsOnOneStoreNeverSyncOneSetAtOnce(t *testing.T) {
	held := memory.New()
	var logs bytes.Buffer
	serve, wake := service(&logs), service(&logs)
	serve.Leases = &syncs.Leases{Store: held, Holder: "guard_serve"}
	wake.Leases = &syncs.Leases{Store: held, Holder: "guard_wake"}
	now := time.Now()
	lease := store.Lease{Scope: store.LeaseSync, Key: policiesName, Holder: "guard_serve", Until: now.Add(time.Hour)}
	if _, taken, err := held.TakeLease(lease, now); !taken || err != nil {
		t.Fatal(err)
	}
	if !wake.Running(policiesName) || serve.Running(policiesName) {
		t.Fatal("the other guard's sync lease was not read as running")
	}
	if _, err := wake.Scheduled(t.Context(), policiesName, syncs.Payer{}); !errors.Is(err, knowledge.ErrSyncing) {
		t.Fatalf("a sync beside another guard's gave %v", err)
	}
	if _, err := held.FreeLease(store.LeaseSync, policiesName, "guard_serve"); err != nil {
		t.Fatal(err)
	}
	if _, err := wake.Scheduled(t.Context(), policiesName, syncs.Payer{}); err != nil {
		t.Fatalf("a sync of a free set gave %v", err)
	}
	if wake.Running(policiesName) || serve.Running(policiesName) {
		t.Fatal("a finished sync left its lease held")
	}
	other := store.Lease{Scope: store.LeaseSync, Key: "other", Holder: "guard_serve", Until: now.Add(time.Hour)}
	dead := store.Lease{Scope: store.LeaseSync, Key: policiesName, Holder: "guard_dead", Until: now.Add(-time.Second)}
	for _, lease := range []store.Lease{other, dead} {
		if _, _, err := held.TakeLease(lease, now.Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := wake.Scheduled(t.Context(), policiesName, syncs.Payer{}); err != nil {
		t.Fatalf("a sync beside another set's or after a crashed holder's lapsed lease gave %v", err)
	}
	broken := service(&logs)
	broken.Leases = &syncs.Leases{Store: brokenLeases{memory.New()}, Holder: "guard_broken"}
	if _, err := broken.Scheduled(t.Context(), policiesName, syncs.Payer{}); !errors.Is(err, errLeases) {
		t.Fatalf("a lease that cannot be taken gave %v", err)
	}
	if !broken.Running(policiesName) {
		t.Fatal("a lease that cannot be read was not counted as running")
	}
}
