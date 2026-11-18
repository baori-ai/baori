package runlock_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

var start = time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)

func guard(held store.Store, holder string, clock runlock.Clock, spawned *sync.WaitGroup) *runlock.Set {
	return runlock.New(func(work func()) { spawned.Go(work) }).
		Leased(&runlock.Leases{Store: held, Holder: holder, Clock: clock})
}

func TestAC119TwoGuardsNeverDriveOneRunWhileItsLeaseIsLive(t *testing.T) {
	held := memory.New()
	clock := scheduler.NewManualClock(start)
	var spawned sync.WaitGroup
	one, two := guard(held, "a", clock, &spawned), guard(held, "b", clock, &spawned)
	unlock := one.Lock("run_1")
	if two.Free("run_1") {
		t.Error("a leased run is free")
	}
	var second atomic.Bool
	took := make(chan func())
	go func() {
		release := two.Lock("run_1")
		second.Store(true)
		took <- release
	}()
	time.Sleep(150 * time.Millisecond)
	if second.Load() {
		t.Fatal("the second guard drove a run whose lease is live")
	}
	ran := make(chan bool, 1)
	if two.After("run_1", func(later bool) { ran <- later }) {
		t.Error("work on a run another guard drives ran at once")
	}
	unlock()
	release := <-took
	if lease, found, _ := held.HeldLease(store.LeaseRun, "run_1", clock.Now()); !found || lease.Holder != "b" {
		t.Errorf("the second guard does not hold the lease: %+v", lease)
	}
	release()
	spawned.Wait()
	if !<-ran {
		t.Error("the put-off work was not told it ran later")
	}
	if _, found, _ := held.HeldLease(store.LeaseRun, "run_1", clock.Now()); found {
		t.Error("a released lease is still held")
	}
	if !one.Free("run_1") {
		t.Error("a released run is not free")
	}
}

func TestAC119ALapsedLeaseOfADeadGuardIsTakenOverAndTheOldHolderStopsWriting(t *testing.T) {
	held := memory.New()
	clock := scheduler.NewManualClock(start)
	var spawned sync.WaitGroup
	dead := store.Lease{Scope: store.LeaseRun, Key: "run_1", Holder: "dead", Until: clock.Now().Add(runlock.Term)}
	if _, taken, _ := held.TakeLease(dead, clock.Now()); !taken {
		t.Fatal("the dead guard's lease was not taken")
	}
	alive := guard(held, "b", clock, &spawned)
	took := make(chan func())
	go func() { took <- alive.Lock("run_1") }()
	time.Sleep(100 * time.Millisecond)
	clock.Set(start.Add(runlock.Term + time.Second))
	release := <-took
	guarded := alive.Guard(held)
	if err := held.CreateRun(store.Run{ID: "run_1", Status: store.RunRunning}); err != nil {
		t.Fatal(err)
	}
	if err := guarded.SaveStep("run_1", "a", store.StepResult{Status: "done"}); err != nil {
		t.Fatalf("a held run could not save: %v", err)
	}
	clock.Set(start.Add(runlock.Term + runlock.Renew + 2*time.Second))
	time.Sleep(50 * time.Millisecond)
	clock.Set(start.Add(3*runlock.Term + runlock.Renew))
	thief := store.Lease{Scope: store.LeaseRun, Key: "run_1", Holder: "c", Until: clock.Now().Add(runlock.Term)}
	if _, taken, _ := held.TakeLease(thief, clock.Now()); !taken {
		t.Fatal("the lapsed lease was not taken by another guard")
	}
	clock.Set(start.Add(3*runlock.Term + 2*runlock.Renew))
	deadline := time.Now().Add(2 * time.Second)
	for !alive.Lost("run_1") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !alive.Lost("run_1") {
		t.Fatal("the guard did not see its lease lost")
	}
	writes := []error{
		guarded.SaveStep("run_1", "b", store.StepResult{}), guarded.UpdateRun(store.Run{ID: "run_1"}),
	}
	_, appended := guarded.AppendEvent("run_1", store.Event{})
	for _, err := range append(writes, appended) {
		if !errors.Is(err, runlock.ErrLost) {
			t.Errorf("a write after the lease was lost gave %v", err)
		}
	}
	if _, err := guarded.AppendEvent("run_2", store.Event{}); err == nil {
		t.Log("another run is not refused")
	}
	if err := guarded.UpdateRun(store.Run{ID: "run_1x"}); errors.Is(err, runlock.ErrLost) {
		t.Error("another run was refused")
	}
	release()
	if same := runlock.New(nil).Guard(held); same != store.Store(held) {
		t.Error("a set without leases guarded the store")
	}
}
