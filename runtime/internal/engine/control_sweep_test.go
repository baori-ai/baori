package engine_test

import (
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// started records the order runs first move to running in, which is the order they started.
type started struct {
	store.Store
	mu    sync.Mutex
	order []string
}

func (s *started) UpdateRun(run store.Run) error {
	s.mu.Lock()
	if run.Status == store.RunRunning && !slices.Contains(s.order, run.ID) {
		s.order = append(s.order, run.ID)
	}
	s.mu.Unlock()
	return s.Store.UpdateRun(run)
}

func (s *started) started() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.order)
}

// startOrder makes the bench's store record the order runs start in; engines built after it use it.
func startOrder(b *bench) *started {
	recorded := &started{Store: b.store}
	b.store = recorded
	return recorded
}

// unsettled wires an engine to controls that never bring runs in line on their own, as a guard whose Unpause pass
// was cut short by a crash before it reached any queued run.
func unsettled(b *bench) (*engine.Engine, *controls.Service) {
	b.t.Helper()
	service, err := controls.New(b.store, scheduler.SystemClock{})
	if err != nil {
		b.t.Fatal(err)
	}
	e := engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
		Controls: service,
	})
	b.t.Cleanup(e.Close)
	return e, service
}

func queuedRuns(b *bench, e *engine.Engine, count int) []string {
	b.t.Helper()
	runs := []string{}
	for range count {
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)})
		if err != nil {
			b.t.Fatal(err)
		}
		runs = append(runs, runID)
	}
	e.Wait()
	return runs
}

// AC-24 and AC-1: a queued run the Unpause pass never reached starts from the sweep, once and in arrival order.
func TestAC24AC1TheSweepStartsQueuedRunsAnUnpauseLeft(t *testing.T) {
	inBubble(t, func(b *bench) {
		order := startOrder(b)
		e, s := unsettled(b)
		var calls atomic.Int32
		counted(b, "first", &calls, nil)
		applied(b, s, store.ControlPause)
		runs := queuedRuns(b, e, 3)
		applied(b, s, store.ControlUnpause)
		e.Wait()
		expect(t, "status before the sweep", b.status(runs[0]), store.RunQueued)
		for range 2 {
			if err := e.ExpireDue(); err != nil {
				t.Fatal(err)
			}
			e.Wait()
		}
		for _, runID := range runs {
			expect(t, "status of "+runID, b.status(runID), store.RunCompleted)
		}
		expect(t, "calls", calls.Load(), int32(3))
		expect(t, "start order", strings.Join(order.started(), ","), strings.Join(runs, ","))
	})
}

// AC-24: a guard that starts again after an Unpause cut short starts the queued runs in arrival order, and a sweep
// under Pause starts none.
// Proves AC-24.
func TestAC24ARestartStartsQueuedRunsAndPauseKeepsThem(t *testing.T) {
	inBubble(t, func(b *bench) {
		order := startOrder(b)
		e, s := unsettled(b)
		var calls atomic.Int32
		counted(b, "first", &calls, nil)
		applied(b, s, store.ControlPause)
		runs := queuedRuns(b, e, 2)
		if err := errorsOf(e.ExpireDue(), e.ResumeLapsed()); err != nil {
			t.Fatal(err)
		}
		e.Wait()
		expect(t, "calls under pause", calls.Load(), int32(0))
		applied(b, s, store.ControlUnpause)
		again, _ := unsettled(b)
		if err := again.ResumeLapsed(); err != nil {
			t.Fatal(err)
		}
		again.Wait()
		for _, runID := range runs {
			expect(t, "status of "+runID, b.status(runID), store.RunCompleted)
		}
		expect(t, "start order", strings.Join(order.started(), ","), strings.Join(runs, ","))
	})
}

func errorsOf(found ...error) error {
	for _, err := range found {
		if err != nil {
			return err
		}
	}
	return nil
}

const remindedNoDeadline = `{"id":"approval","kind":"approval","approvers":["` + leadSlot + `"],"via":{"email":true},` +
	`"remindAfter":"4h","escalateAfter":"1d","escalateTo":["support-manager"]}`

// AC-8: Stop closes an approval with no deadline, so it leaves the pending list and no reminder or escalation of it
// is told after.
// Proves AC-8.
func TestAC8StopClosesAnApprovalWithNoDeadlineAndItsRemindersStop(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, s := controlled(b)
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, remindedNoDeadline)})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		expect(t, "status before", b.status(runID), store.RunWaiting)
		applied(b, s, store.ControlStop)
		expect(t, "status after stop", b.status(runID), store.RunStopped)
		pending, err := b.store.PendingApprovals()
		if err != nil || len(pending) != 0 {
			t.Fatalf("pending approvals after stop: %v (%v)", pending, err)
		}
		pass(2 * oneDay)
		if err := e.ExpireDue(); err != nil {
			t.Fatal(err)
		}
		e.Wait()
		expectNudges(b, runID, 0, 0)
	})
}

// AC-8: the sweep tells no reminder of an approval whose run ended while it stayed pending, and still acts on the
// approvals of a run it cannot read.
// Proves AC-8.
func TestAC8TheSweepTellsNoReminderOfAnEndedRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		ended := store.Run{ID: "run_ended", Status: store.RunStopped}
		if err := b.store.CreateRun(ended); err != nil {
			t.Fatal(err)
		}
		pending := []store.Approval{{ID: "ap_ended", RunID: ended.ID}, {ID: "ap_unknown", RunID: "run_unknown"}}
		now := time.Now()
		dues := control.Dues(b.store, pending, now)
		if len(dues) != 2 || !dues[0].NudgeAt.IsZero() || !dues[1].NudgeAt.Equal(now) {
			t.Errorf("the dues are %+v", dues)
		}
	})
}
