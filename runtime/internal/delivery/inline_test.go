package delivery_test

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/engine/split"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

// inlineBench is a bench with inline first sends on, over the store given, ending its invocation at the time given
// (zero for a server).
func inlineBench(t *testing.T, answer http.HandlerFunc, over func(store.Store) store.Store, end time.Time) *bench {
	t.Helper()
	b := newBench(t, answer)
	b.wired = delivery.New(delivery.Options{
		Store: over(b.store), Scheduler: b.recorder, Table: b.read, Secrets: secrets, Fence: b.recv.fence(&dials{}),
		Now: b.clock.Now, Sleep: b.clock.Sleep, Logger: slog.New(slog.NewTextHandler(b.logs, nil)), Inline: true,
		InvocationEnd: end,
	})
	return b
}

func asIs(s store.Store) store.Store { return s }

// firstWake is the deliver-<run>-1 wake the outbox armed.
func (b *bench) firstWake() wakestest.Call {
	b.t.Helper()
	once := b.recorder.Of(wakestest.VerbOnce)
	if len(once) == 0 {
		b.t.Fatal("no wake was armed")
	}
	return once[0]
}

// @obligation SV-33
// @obligation AC-23
func TestAC23TheGuardEndingTheRunSendsAttempt1AtOnceAndTheArmedWakeSendsNothing(t *testing.T) {
	b := inlineBench(t, status200(), asIs, time.Time{})
	runID := "run-inline-first-send-00000000"
	b.ended(runID, store.RunCompleted)
	if got := b.delivery(runID); got.State != store.DeliverySent || got.Attempts != 1 || b.recv.hits() != 1 {
		t.Fatalf("the run holds %+v after %d sends, want sent by the guard that ended it", got, b.recv.hits())
	}
	if wake := b.firstWake().Wake; wake.Name != wakeName(runID, 1) || !wake.At.Equal(b.clock.Now().Add(time.Minute)) {
		t.Errorf("armed %+v, want deliver-%s-1 one lease later", wake, runID)
	}
	b.clock.move(time.Minute)
	b.fire(wakeName(runID, 1))
	if b.recv.hits() != 1 {
		t.Errorf("the armed wake sent again: %d sends, want 1", b.recv.hits())
	}
}

// @obligation SV-33
// @obligation AC-23
func TestAC23AnInvocationWithLowTimeAtOrAboveSendsInlineAndBelowLeavesAttempt1ToTheWake(t *testing.T) {
	rows := []struct {
		name   string
		left   time.Duration
		inline bool
	}{
		{"exactly low time left", split.LowTime, true},
		{"one second under low time", split.LowTime - time.Second, false},
	}
	for _, row := range rows {
		b := inlineBench(t, status200(), asIs, newClock().Now().Add(row.left))
		runID := "run-inline-low-time-0000000000"
		b.ended(runID, store.RunCompleted)
		if sent := b.recv.hits() == 1; sent != row.inline {
			t.Errorf("%s: sent inline %v, want %v", row.name, sent, row.inline)
		}
		if row.inline {
			continue
		}
		if wake := b.firstWake().Wake; !wake.At.Equal(b.clock.Now()) {
			t.Errorf("%s: armed at %s, want at run end", row.name, wake.At)
		}
		b.fire(wakeName(runID, 1))
		if got := b.delivery(runID); got.State != store.DeliverySent || b.recv.hits() != 1 {
			t.Errorf("%s: the wake left %+v after %d sends, want attempt 1 sent by the wake", row.name, got, b.recv.hits())
		}
	}
}

// @obligation SV-34
// @obligation AC-24
func TestAC24AFailedInlineSendLeavesAttempt1ToTheArmedWake(t *testing.T) {
	code := &atomic.Int64{}
	code.Store(http.StatusInternalServerError)
	b := inlineBench(t, switchable(code), asIs, time.Time{})
	runID := "run-inline-failed-000000000000"
	b.ended(runID, store.RunCompleted)
	if got := b.delivery(runID); got.State != store.DeliveryPending || got.Attempts != 1 || b.recv.hits() != 1 {
		t.Fatalf("the run holds %+v after %d sends, want pending at attempt 1", got, b.recv.hits())
	}
	code.Store(http.StatusOK)
	b.clock.move(time.Minute)
	b.fire(wakeName(runID, 1))
	if got := b.delivery(runID); got.State != store.DeliverySent || got.Attempts != 1 || b.recv.hits() != 2 {
		t.Errorf("the wake left %+v after %d sends, want attempt 1 sent by the wake", got, b.recv.hits())
	}
}

// @obligation SV-34
// @obligation AC-24
func TestAC24AnInterruptedInlineSendLeavesAttempt1ToTheArmedWake(t *testing.T) {
	b := inlineBench(t, status200(), asIs, newClock().Now().Add(time.Second))
	runID := "run-inline-interrupted-0000000"
	b.ended(runID, store.RunCompleted)
	interrupted, cancel := context.WithCancel(context.Background())
	cancel()
	b.wired.Handler.Inline(interrupted, runID, b.clock.Now().Add(time.Minute))
	if got := b.delivery(runID); got.State != store.DeliveryPending || got.Attempts != 1 || b.recv.hits() != 0 {
		t.Fatalf("the run holds %+v after %d sends, want pending at attempt 1 and nothing sent", got, b.recv.hits())
	}
	b.clock.move(time.Minute)
	b.fire(wakeName(runID, 1))
	if got := b.delivery(runID); got.State != store.DeliverySent || b.recv.hits() != 1 {
		t.Errorf("the wake left %+v after %d sends, want attempt 1 sent", got, b.recv.hits())
	}
}

// forgetful is a store that loses the first write recording a delivery sent, the guard stopping after the receiver
// took attempt 1 and before the write.
type forgetful struct {
	store.Store
	lost atomic.Bool
}

func (s *forgetful) UpdateRun(run store.Run) error {
	if run.Delivery != nil && run.Delivery.State == store.DeliverySent && s.lost.CompareAndSwap(false, true) {
		return errBroken
	}
	return s.Store.UpdateRun(run)
}

// @obligation SV-34
// @obligation AC-24
func TestAC24AStopAfterTheReceiverTookAttempt1MaySendAttempt1AgainUnderTheSameDeliveryID(t *testing.T) {
	b := inlineBench(t, status200(), func(s store.Store) store.Store { return &forgetful{Store: s} }, time.Time{})
	runID := "run-inline-not-recorded-000000"
	b.ended(runID, store.RunCompleted)
	if got := b.delivery(runID); got.State != store.DeliveryPending || b.recv.hits() != 1 {
		t.Fatalf("the run holds %+v after %d sends, want pending after one unrecorded send", got, b.recv.hits())
	}
	b.clock.move(time.Minute)
	b.fire(wakeName(runID, 1))
	first, second := b.recv.got[0].Header, b.recv.got[1].Header
	if b.recv.hits() != 2 || first.Get(signing.DeliveryIDHeader) != second.Get(signing.DeliveryIDHeader) ||
		b.delivery(runID).State != store.DeliverySent {
		t.Errorf("got %d sends with ids %q and %q, want attempt 1 twice under one id, at least once",
			b.recv.hits(), first.Get(signing.DeliveryIDHeader), second.Get(signing.DeliveryIDHeader))
	}
}

// inFlight is a receiver answer that counts requests in flight, keeps the most seen at once, says when the first
// arrived and holds every request until released.
type inFlight struct {
	now, most atomic.Int64
	entered   chan struct{}
	release   chan struct{}
	once      sync.Once
}

func (f *inFlight) answer(w http.ResponseWriter, _ *http.Request) {
	current := f.now.Add(1)
	seen := f.most.Load()
	for current > seen && !f.most.CompareAndSwap(seen, current) {
		seen = f.most.Load()
	}
	f.once.Do(func() { close(f.entered) })
	<-f.release
	f.now.Add(-1)
	w.WriteHeader(http.StatusOK)
}

// @obligation SV-34
// @obligation AC-24
func TestAC24TheInlineSendAndTheArmedWakeNeverSendAttempt1AtOnce(t *testing.T) {
	flight := &inFlight{entered: make(chan struct{}), release: make(chan struct{})}
	b := inlineBench(t, flight.answer, asIs, time.Time{})
	runID := "run-inline-two-owners-00000000"
	var ending sync.WaitGroup
	ending.Go(func() { b.ended(runID, store.RunCompleted) })
	<-flight.entered
	if err := b.handle(wakeName(runID, 1)); err != nil {
		t.Errorf("the wake failed while the inline send held the lease: %v", err)
	}
	close(flight.release)
	ending.Wait()
	if flight.most.Load() != 1 || b.recv.hits() != 1 || b.delivery(runID).State != store.DeliverySent {
		t.Errorf("%d sends, at most %d at once, want one owner sending attempt 1", b.recv.hits(), flight.most.Load())
	}
}

func TestAnInlineSendWhoseLeaseRunOrEntriesCannotBeReadSendsNothingAndLeavesTheWake(t *testing.T) {
	b := inlineBench(t, status200(), asIs, newClock().Now())
	runID := "run-inline-edges-0000000000000"
	b.ended(runID, store.RunCompleted)
	until := b.clock.Now().Add(time.Minute)
	broken := &brokenStore{Store: b.store, loads: true}
	for _, over := range []store.Store{leaseBroken{b.store}, broken} {
		b.rewire(over, b.read, secrets)
		b.wired.Handler.Inline(context.Background(), runID, until)
	}
	b.rewire(b.store, func() (*entries.Table, error) { return nil, errBroken }, secrets)
	b.wired.Handler.Inline(context.Background(), runID, until)
	b.wired.Handler.Inline(context.Background(), "run-nobody-knows-000000000000", until)
	if got := b.delivery(runID); got.State != store.DeliveryPending || b.recv.hits() != 0 {
		t.Errorf("the run holds %+v after %d sends, want pending and nothing sent", got, b.recv.hits())
	}
}

func TestAnInlineRunEndTheStoreCannotWriteSendsNothing(t *testing.T) {
	broken := &brokenStore{}
	b := inlineBench(t, status200(), func(s store.Store) store.Store { broken.Store = s; return broken }, time.Time{})
	runID := "run-inline-write-fails-0000000"
	run := store.Run{ID: runID, Status: store.RunRunning, Delivery: store.NewDelivery(runID, "orders")}
	if err := b.store.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	broken.updates = true
	run.Status = store.RunCompleted
	if err := b.wired.Store.UpdateRun(run); err == nil || b.recv.hits() != 0 {
		t.Errorf("a run end the store refused gave %v after %d sends, want the error and nothing sent", err, b.recv.hits())
	}
}
