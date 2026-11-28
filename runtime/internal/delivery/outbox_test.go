package delivery_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

// @obligation AC-20
func TestAC20EveryFinalStatusArmsTheFirstWakeAndWritesPendingInTheSameUpdate(t *testing.T) {
	for i, status := range []string{store.RunCompleted, store.RunFailed, store.RunStopped, store.RunFailed} {
		b := newBench(t, status200())
		runID := "run" + strings.Repeat("a", 26) + string(rune('0'+i))
		b.ended(runID, status)
		once := b.recorder.Of(wakestest.VerbOnce)
		if len(once) != 1 || once[0].Wake.Name != wakes.DeliveryWake(runID, 1, b.clock.Now()).Name ||
			!once[0].Wake.At.Equal(b.clock.Now()) {
			t.Fatalf("%s: armed %+v, want deliver-%s-1 at run end", status, once, runID)
		}
		got := b.delivery(runID)
		if got.State != store.DeliveryPending || got.Attempts != 1 || got.ID != store.DeliveryID(runID, "orders") {
			t.Errorf("%s: the run holds %+v, want pending attempt 1 with the stable id", status, got)
		}
		run, _, _ := b.store.LoadRun(runID)
		if run.Status != status {
			t.Errorf("the run is %s, want %s written in the same update", run.Status, status)
		}
	}
}

// @obligation AC-20
func TestAC20ALateWriteOfAnEndedRunKeepsTheStoredDeliveryAndArmsNothingAgain(t *testing.T) {
	b := newBench(t, status(http.StatusInternalServerError))
	run := b.ended("run-late-write-00000000000000", store.RunCompleted)
	b.fire("deliver-run-late-write-00000000000000-1")
	if err := b.wired.Store.UpdateRun(run); err != nil {
		t.Fatal(err)
	}
	if got := b.delivery(run.ID); got.Attempts != 2 || len(b.recorder.Of(wakestest.VerbOnce)) != 2 {
		t.Errorf("a late write left %+v after %d wakes, want attempt 2 and two wakes", got,
			len(b.recorder.Of(wakestest.VerbOnce)))
	}
}

// @obligation AC-22
func TestAC22ADuplicateMissingSettledOrStaleWakeSendsNothingExtraAndAdvancesOnce(t *testing.T) {
	b := newBench(t, status(http.StatusInternalServerError))
	runID := "run-duplicate-wake-0000000000"
	b.ended(runID, store.RunCompleted)
	first := "deliver-" + runID + "-1"
	b.fire(first)
	b.fire(first)
	b.fire("deliver-" + runID + "-3")
	b.fire("deliver-run-nobody-knows-00000000000-1")
	if got := b.delivery(runID); got.Attempts != 2 || b.recv.hits() != 1 {
		t.Errorf("got %+v after %d sends, want attempt 2 after one send", got, b.recv.hits())
	}
	settled := newBench(t, status200())
	settled.ended(runID, store.RunCompleted)
	settled.fire(first)
	settled.fire(first)
	settled.fire("deliver-" + runID + "-2")
	if got := settled.delivery(runID); got.State != store.DeliverySent || settled.recv.hits() != 1 {
		t.Errorf("got %+v after %d sends, want sent once", got, settled.recv.hits())
	}
	none := newBench(t, status200())
	plain := store.Run{ID: "run-no-delivery-0000000000000", Status: store.RunRunning}
	_ = none.store.CreateRun(plain)
	plain.Status = store.RunCompleted
	_ = none.wired.Store.UpdateRun(plain)
	none.fire("deliver-run-no-delivery-0000000000000-1")
	if none.recv.hits() != 0 || len(none.recorder.Calls()) != 0 {
		t.Error("a run with no delivery sent or armed something")
	}
}

// @obligation AC-25
func TestAC25ARunWithoutADeliveryEndsArmingNothingAndItsJSONIsAsBefore(t *testing.T) {
	b := newBench(t, status200())
	run := store.Run{ID: "run-scheduled-0000000000000000", Status: store.RunRunning, Entry: "schedule nightly"}
	if err := b.store.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	run.Status = store.RunCompleted
	if err := b.wired.Store.UpdateRun(run); err != nil {
		t.Fatal(err)
	}
	stored, _, _ := b.store.LoadRun(run.ID)
	data, _ := json.Marshal(stored)
	if len(b.recorder.Calls()) != 0 || stored.Delivery != nil || strings.Contains(string(data), "delivery") {
		t.Errorf("a run with no delivery armed %v and reads %s", b.recorder.Calls(), data)
	}
}

// @obligation AC-20
func TestAC20AFirstWakeTheSchedulerNeverArmsWritesTheDeliveryFailedNotPending(t *testing.T) {
	recorder := &wakestest.Recorder{}
	recorder.FailWith(func(wakestest.Call) error { return errors.New("scheduler down") })
	b := newBenchOn(t, status200(), recorder, recorder, newClock())
	runID := "run-scheduler-down-00000000000"
	b.ended(runID, store.RunCompleted)
	if tries := len(b.recorder.Of(wakestest.VerbOnce)); tries != wakes.ArmAttempts {
		t.Errorf("the outbox tried %d times, want %d", tries, wakes.ArmAttempts)
	}
	got := b.delivery(runID)
	want := delivery.Sentence("orders", delivery.Outcome{Class: delivery.ClassSchedule})
	if got.State != store.DeliveryFailed || got.Attempts != 1 || got.LastFailure != want || !got.NextAt.IsZero() {
		t.Errorf("the run holds %+v, want failed at attempt 1 with %q", got, want)
	}
	if run, _, _ := b.store.LoadRun(runID); run.Status != store.RunCompleted {
		t.Errorf("the run is %s, want completed", run.Status)
	}
	if !strings.Contains(b.logs.String(), "delivery not scheduled") || b.recv.hits() != 0 {
		t.Errorf("logs %q after %d sends, want one not-scheduled line and no send", b.logs.String(), b.recv.hits())
	}
}

func status200() http.HandlerFunc { return status(http.StatusOK) }
