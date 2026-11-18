package runlock_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const leasedRun = "run_1"

func guard(held store.Store, holder string, spawned *sync.WaitGroup) *runlock.Set {
	return runlock.New(func(work func()) { spawned.Go(work) }).
		Leased(&runlock.Leases{Store: held, Holder: holder, Clock: scheduler.SystemClock{}})
}

func holderOf(t *testing.T, held store.Store) string {
	t.Helper()
	lease, found, err := held.HeldLease(store.LeaseRun, leasedRun, time.Now())
	if err != nil || !found {
		return ""
	}
	return lease.Holder
}

func TestAC119TwoGuardsNeverDriveOneRunWhileItsLeaseIsLive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		held := memory.New()
		var spawned sync.WaitGroup
		one, two := guard(held, "a", &spawned), guard(held, "b", &spawned)
		unlock := one.Lock(leasedRun)
		ran := make(chan string, 1)
		if two.After(leasedRun, func(later bool) { ran <- map[bool]string{true: holderOf(t, held)}[later] }) {
			t.Error("work on a run another guard drives ran at once")
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(ran) != 0 || two.Free(leasedRun) || holderOf(t, held) != "a" {
			t.Fatal("the second guard drove a run whose lease is live and renewed")
		}
		unlock()
		if holder := <-ran; holder != "b" {
			t.Errorf("the put-off work ran without the lease or not later: %q", holder)
		}
		spawned.Wait()
		if holderOf(t, held) != "" || !one.Free(leasedRun) {
			t.Error("the released lease is still held")
		}
	})
}

func refusedWrites(t *testing.T, guarded store.Store) {
	t.Helper()
	writes := []error{
		guarded.SaveStep(leasedRun, "b", store.StepResult{}), guarded.UpdateRun(store.Run{ID: leasedRun}),
	}
	_, appended := guarded.AppendEvent(leasedRun, store.Event{})
	writes = append(writes, appended, guarded.CreateOperation(store.Operation{ID: "op_2", RunID: leasedRun}),
		guarded.UpdateOperation("op_1", store.Outcome{Status: store.OpDone}))
	for _, err := range writes {
		if !errors.Is(err, runlock.ErrLost) {
			t.Errorf("a write after the lease was lost gave %v", err)
		}
	}
	if err := guarded.UpdateRun(store.Run{ID: "run_other"}); errors.Is(err, runlock.ErrLost) {
		t.Error("another run was refused")
	}
	if err := guarded.UpdateOperation("op_other", store.Outcome{Status: store.OpDone}); errors.Is(err, runlock.ErrLost) {
		t.Error("an operation of no lost run was refused")
	}
}

func recordsAnOperation(t *testing.T, guarded store.Store) {
	t.Helper()
	if err := guarded.CreateOperation(store.Operation{ID: "op_1", RunID: leasedRun, Status: store.OpPending}); err != nil {
		t.Fatalf("a held run could not record an operation: %v", err)
	}
}

func TestAC119ALapsedLeaseOfADeadGuardIsTakenOverAndTheOldHolderStopsWriting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		held := memory.New()
		var spawned sync.WaitGroup
		began := time.Now()
		dead := store.Lease{Scope: store.LeaseRun, Key: leasedRun, Holder: "dead", Until: began.Add(runlock.Term)}
		if _, taken, _ := held.TakeLease(dead, began); !taken {
			t.Fatal("the dead guard's lease was not taken")
		}
		alive := guard(held, "b", &spawned)
		release := alive.Lock(leasedRun)
		if time.Since(began) < runlock.Term || holderOf(t, held) != "b" {
			t.Fatal("the dead guard's lease was taken before it lapsed")
		}
		guarded := alive.Guard(held)
		_ = held.CreateRun(store.Run{ID: leasedRun, Status: store.RunRunning})
		if err := guarded.SaveStep(leasedRun, "a", store.StepResult{Status: store.OpDone}); err != nil {
			t.Fatalf("a held run could not save: %v", err)
		}
		recordsAnOperation(t, guarded)
		thief := store.Lease{Scope: store.LeaseRun, Key: leasedRun, Holder: "c", Until: time.Now().Add(10 * runlock.Term)}
		if _, taken, _ := held.TakeLease(thief, time.Now().Add(2*runlock.Term)); !taken {
			t.Fatal("the lease was not taken by another guard")
		}
		time.Sleep(runlock.Renew + time.Second)
		synctest.Wait()
		if !alive.Lost(leasedRun) {
			t.Fatal("the guard did not see its lease lost")
		}
		refusedWrites(t, guarded)
		release()
		if same := runlock.New(nil).Guard(held); same != store.Store(held) {
			t.Error("a set without leases guarded the store")
		}
	})
}

type brokenRenewal struct {
	*memory.Store
	takes int
}

func (b *brokenRenewal) TakeLease(lease store.Lease, now time.Time) (store.Lease, bool, error) {
	b.takes++
	if b.takes > 1 {
		return store.Lease{}, false, errors.New("the store is gone")
	}
	return b.Store.TakeLease(lease, now)
}

func (b *brokenRenewal) Unresolved(string) ([]store.Operation, error) {
	return nil, errors.New("the store is gone")
}

func TestAC119ARenewalThatCannotReachTheStoreLosesTheLeaseAndEndsTheDrive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		held := &brokenRenewal{Store: memory.New()}
		set := runlock.New(nil).Leased(&runlock.Leases{Store: held, Holder: "a", Clock: scheduler.SystemClock{}})
		ctx, release := set.Hold(t.Context(), leasedRun)
		<-ctx.Done()
		if !set.Lost(leasedRun) {
			t.Error("a renewal that failed did not lose the lease")
		}
		if err := set.Guard(held).UpdateOperation("op_1", store.Outcome{}); !errors.Is(err, runlock.ErrLost) {
			t.Errorf("an operation settle with the store gone gave %v", err)
		}
		release()
	})
}

func TestAC119AnEndedContextGivesAHoldingAlreadyLost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		held := memory.New()
		now := time.Now()
		other := store.Lease{Scope: store.LeaseRun, Key: leasedRun, Holder: "b", Until: now.Add(time.Hour)}
		if _, taken, _ := held.TakeLease(other, now); !taken {
			t.Fatal("the other lease was not taken")
		}
		ended, cancel := context.WithCancel(t.Context())
		leases := &runlock.Leases{Store: held, Holder: "a", Clock: scheduler.SystemClock{}}
		set := runlock.New(nil).Within(ended).Leased(leases)
		cancel()
		release := set.Lock(leasedRun)
		if !set.Lost(leasedRun) {
			t.Error("a lock taken after shutdown was not lost")
		}
		release()
		if holderOf(t, held) != "b" {
			t.Error("the other guard's lease was let go")
		}
	})
}

// AC-24: one guard process at a time holds a claim; a second is told it is taken, and once let go it is free again.
func TestAC24AClaimIsHeldByOneProcessAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		held := memory.New()
		var spawned sync.WaitGroup
		first, second := guard(held, "a", &spawned), guard(held, "b", &spawned)
		release, took := first.Claim(store.LeaseQueue, "start")
		if !took {
			t.Fatal("the first claim was refused")
		}
		if _, again := first.Claim(store.LeaseQueue, "start"); again {
			t.Error("the same process claimed twice")
		}
		if _, other := second.Claim(store.LeaseQueue, "start"); other {
			t.Error("a second process took a claim held by the first")
		}
		release()
		freed, took := second.Claim(store.LeaseQueue, "start")
		if !took {
			t.Fatal("a claim let go stayed taken")
		}
		freed()
		local, took := runlock.New(nil).Claim(store.LeaseQueue, "start")
		if !took {
			t.Fatal("a local claim was refused")
		}
		local()
	})
}

// AC-24: a run whose lock this process holds is busy, and is free again once the lock is let go.
func TestAC24ARunIsBusyOnlyWhileThisProcessHoldsItsLock(t *testing.T) {
	set := runlock.New(nil)
	if set.Busy(leasedRun) {
		t.Fatal("a run no one locked is busy")
	}
	unlock := set.Lock(leasedRun)
	if !set.Busy(leasedRun) {
		t.Error("a locked run is not busy")
	}
	unlock()
	if set.Busy(leasedRun) {
		t.Error("a run let go is still busy")
	}
}
