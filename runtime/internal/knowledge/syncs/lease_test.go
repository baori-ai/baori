package syncs_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const serveHolder = "guard_serve"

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
	serve.Leases = &syncs.Leases{Store: held, Holder: serveHolder}
	wake.Leases = &syncs.Leases{Store: held, Holder: "guard_wake"}
	now := time.Now()
	lease := store.Lease{Scope: store.LeaseSync, Key: policiesName, Holder: serveHolder, Until: now.Add(time.Hour)}
	if _, taken, err := held.TakeLease(lease, now); !taken || err != nil {
		t.Fatal(err)
	}
	if !wake.Running(policiesName) || serve.Running(policiesName) {
		t.Fatal("the other guard's sync lease was not read as running")
	}
	if _, err := wake.Scheduled(t.Context(), policiesName, syncs.Payer{}); !errors.Is(err, knowledge.ErrSyncing) {
		t.Fatalf("a sync beside another guard's gave %v", err)
	}
	if _, err := held.FreeLease(store.LeaseSync, policiesName, serveHolder); err != nil {
		t.Fatal(err)
	}
	if _, err := wake.Scheduled(t.Context(), policiesName, syncs.Payer{}); err != nil {
		t.Fatalf("a sync of a free set gave %v", err)
	}
	if wake.Running(policiesName) || serve.Running(policiesName) {
		t.Fatal("a finished sync left its lease held")
	}
	lapsedAndOtherSetsAreFree(t, held, wake)
	brokenLeasesCountAsRunning(t, &logs)
}

func lapsedAndOtherSetsAreFree(t *testing.T, held *memory.Store, wake *syncs.Service) {
	t.Helper()
	now := time.Now()
	other := store.Lease{Scope: store.LeaseSync, Key: "other", Holder: serveHolder, Until: now.Add(time.Hour)}
	dead := store.Lease{Scope: store.LeaseSync, Key: policiesName, Holder: "guard_dead", Until: now.Add(-time.Second)}
	for _, lease := range []store.Lease{other, dead} {
		if _, _, err := held.TakeLease(lease, now.Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := wake.Scheduled(t.Context(), policiesName, syncs.Payer{}); err != nil {
		t.Fatalf("a sync beside another set's or after a crashed holder's lapsed lease gave %v", err)
	}
}

func brokenLeasesCountAsRunning(t *testing.T, logs *bytes.Buffer) {
	t.Helper()
	broken := service(logs)
	broken.Leases = &syncs.Leases{Store: brokenLeases{memory.New()}, Holder: "guard_broken"}
	if _, err := broken.Scheduled(t.Context(), policiesName, syncs.Payer{}); !errors.Is(err, errLeases) {
		t.Fatalf("a lease that cannot be taken gave %v", err)
	}
	if !broken.Running(policiesName) {
		t.Fatal("a lease that cannot be read was not counted as running")
	}
}

// slowRead is a source whose read takes past three lease terms, or sees another guard take the lease, and then
// reports who holds the set's lease.
type slowRead struct {
	held  *memory.Store
	steal bool
	seen  *string
}

func (slowRead) Name() string { return "slow" }

func (r slowRead) Read(ctx context.Context, _ *plan.Step) (knowledge.Listing, error) {
	if r.steal {
		now := time.Now()
		thief := store.Lease{Scope: store.LeaseSync, Key: policiesName, Holder: "guard_thief", Until: now.Add(time.Hour)}
		_, _, _ = r.held.TakeLease(thief, now.Add(time.Hour))
	}
	select {
	case <-time.After(3 * runlock.Term):
	case <-ctx.Done():
	}
	lease, _, _ := r.held.HeldLease(store.LeaseSync, policiesName, time.Now())
	*r.seen = lease.Holder
	return knowledge.Listing{}, ctx.Err()
}

func TestAC120ASyncRenewsItsLeaseWhileItRunsAndStopsOnceItIsLost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, steal := range []bool{false, true} {
			held := memory.New()
			var logs bytes.Buffer
			seen := ""
			serve := service(&logs)
			serve.Leases = &syncs.Leases{Store: held, Holder: serveHolder}
			serve.Sources = func(*plan.Step) []knowledge.Reader {
				return []knowledge.Reader{slowRead{held: held, steal: steal, seen: &seen}}
			}
			_, err := serve.Scheduled(t.Context(), policiesName, syncs.Payer{})
			if steal != errors.Is(err, knowledge.ErrSyncing) {
				t.Errorf("a sync that lost its lease (%v) gave %v", steal, err)
			}
			if want := map[bool]string{false: serveHolder, true: "guard_thief"}[steal]; seen != want {
				t.Errorf("past three terms the lease was held by %q, want %q", seen, want)
			}
		}
	})
}
