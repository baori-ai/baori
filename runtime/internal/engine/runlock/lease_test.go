package runlock_test

import (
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
	for _, err := range append(writes, appended) {
		if !errors.Is(err, runlock.ErrLost) {
			t.Errorf("a write after the lease was lost gave %v", err)
		}
	}
	if err := guarded.UpdateRun(store.Run{ID: "run_other"}); errors.Is(err, runlock.ErrLost) {
		t.Error("another run was refused")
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
		if err := guarded.SaveStep(leasedRun, "a", store.StepResult{Status: "done"}); err != nil {
			t.Fatalf("a held run could not save: %v", err)
		}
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
