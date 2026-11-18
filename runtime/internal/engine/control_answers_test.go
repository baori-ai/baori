package engine_test

import (
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const askWithin = `{"id":"ask","kind":"approval","approvers":["` + approverName + `"],"via":{"email":true},` +
	`"within":"2d","otherwise":{"action":"stop","reason":"no approval"}}`

// waitingOnApproval starts a run that waits on an approval and gives the run and the approval.
func waitingOnApproval(b *bench, e *engine.Engine) (string, store.Approval) {
	b.t.Helper()
	runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, askWithin, firstTool)})
	if err != nil {
		b.t.Fatal(err)
	}
	e.Wait()
	pending, err := b.store.PendingApprovals()
	if err != nil {
		b.t.Fatal(err)
	}
	for _, approval := range pending {
		if approval.RunID == runID {
			return runID, approval
		}
	}
	b.t.Fatalf("run %s has no pending approval", runID)
	return "", store.Approval{}
}

// AC-32: an approval answer under Pause is kept and applied once on Unpause.
func TestAC32AnApprovalAnswerIsKeptUnderPauseAndAppliedOnUnpause(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, s := controlled(b)
		var calls atomic.Int32
		counted(b, "first", &calls, nil)
		runID, approval := waitingOnApproval(b, e)
		applied(b, s, store.ControlPause)
		if _, err := e.Answer(approval.ID, approveWith(nil)); err != nil {
			t.Fatalf("an answer under pause gave %v", err)
		}
		e.Wait()
		expect(t, "status under pause", b.status(runID), store.RunWaiting)
		expect(t, "calls under pause", calls.Load(), int32(0))
		applied(b, s, store.ControlUnpause)
		e.Wait()
		expect(t, "status after unpause", b.status(runID), store.RunCompleted)
		expect(t, "calls after unpause", calls.Load(), int32(1))
	})
}

// AC-32: an approval answer under Stop is refused.
func TestAC32AnApprovalAnswerIsRefusedUnderStop(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, s := controlled(b)
		_, approval := waitingOnApproval(b, e)
		applied(b, s, store.ControlStop)
		if _, err := e.Answer(approval.ID, approveWith(nil)); !errors.Is(err, control.ErrControlled) {
			t.Fatalf("an answer under stop gave %v", err)
		}
	})
}

// AC-32 AC-30.
func TestAC32AC30AnApprovalAnswerIsHeldUntilReleaseAndItsDeadlineContinues(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, s := controlled(b)
		var calls atomic.Int32
		counted(b, "first", &calls, nil)
		runID, approval := waitingOnApproval(b, e)
		time.Sleep(24 * time.Hour)
		applied(b, s, store.ControlEmergencyStop)
		time.Sleep(10 * 24 * time.Hour)
		applied(b, s, store.ControlUndoEmergencyStop)
		applied(b, s, store.ControlRelease)
		e.Wait()
		moved, err := b.store.Approval(approval.ID)
		if err != nil {
			t.Fatal(err)
		}
		expect(t, "deadline moved on by the time held", moved.ExpiresAt.Sub(approval.ExpiresAt), 10*24*time.Hour)
		if err := e.ExpireDue(); err != nil {
			t.Fatal(err)
		}
		expect(t, "status after release, with a day left", b.status(runID), store.RunWaiting)
		applied(b, s, store.ControlEmergencyStop)
		if _, err := e.Answer(approval.ID, approveWith(nil)); err != nil {
			t.Fatalf("an answer under emergency stop gave %v", err)
		}
		e.Wait()
		expect(t, "status with the answer held", b.status(runID), store.RunHeld)
		expect(t, "calls while held", calls.Load(), int32(0))
		applied(b, s, store.ControlUndoEmergencyStop)
		applied(b, s, store.ControlRelease)
		e.Wait()
		expect(t, "status after release", b.status(runID), store.RunCompleted)
		expect(t, "calls after release", calls.Load(), int32(1))
	})
}

// AC-29: a Stop cut short is finished when the guard starts again and recorded once.
func TestAC29AStopCutShortIsFinishedWhenTheGuardStartsAgainAndRecordedOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, _ := controlled(b)
		first, _ := waitingOnApproval(b, e)
		second, _ := waitingOnApproval(b, e)
		state := store.ControlState{Action: store.ControlStop, Revision: 1, Who: operatorName, At: time.Now()}
		record := store.ControlRecord{
			Action: store.ControlStop, Outcome: store.ControlApplied, Who: operatorName, At: state.At,
		}
		if _, err := b.store.SetControl(state, record); err != nil {
			t.Fatal(err)
		}
		expect(t, "a run the cut-short stop did not reach", b.status(first), store.RunWaiting)
		again, _ := controlled(b)
		if err := again.ExpireDue(); err != nil {
			t.Fatal(err)
		}
		expect(t, "first run after the start", b.status(first), store.RunStopped)
		expect(t, "second run after the start", b.status(second), store.RunStopped)
		records, _ := b.store.ControlRecords(10)
		expect(t, "records of the stop", len(records), 1)
	})
}

// AC-31: after Undo stop new runs start and runs cancelled by the Stop stay stopped.
func TestAC31AfterUndoStopNewRunsStartAndStoppedRunsStayStopped(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, s := controlled(b)
		waiting, _ := waitingOnApproval(b, e)
		applied(b, s, store.ControlStop)
		applied(b, s, store.ControlUndoStop)
		var calls atomic.Int32
		counted(b, "first", &calls, nil)
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)})
		if err != nil {
			t.Fatalf("a new run after undo stop gave %v", err)
		}
		e.Wait()
		expect(t, "new run", b.status(runID), store.RunCompleted)
		expect(t, "run stopped by the stop", b.status(waiting), store.RunStopped)
	})
}

// leased is a second guard process on the bench's store: its own engine, run leases and controls.
func leased(b *bench, holder string) (*engine.Engine, *controls.Service) {
	b.t.Helper()
	service, err := controls.New(b.store, scheduler.SystemClock{})
	if err != nil {
		b.t.Fatal(err)
	}
	e := engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
		Controls: service, Leases: &runlock.Leases{Store: b.store, Holder: holder, Clock: scheduler.SystemClock{}},
	})
	service.Effect(e.Effects())
	b.t.Cleanup(e.Close)
	return e, service
}

// AC-24: each queued run starts exactly once across two processes, in arrival order.
func TestAC24TwoProcessesActOnUnpauseAndEachQueuedRunStartsOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		order := startOrder(b)
		serve, s := leased(b, "serve")
		wake, _ := leased(b, "wake")
		var calls atomic.Int32
		counted(b, "first", &calls, nil)
		applied(b, s, store.ControlPause)
		runs := []string{}
		for range 3 {
			runID, err := serve.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)})
			if err != nil {
				t.Fatal(err)
			}
			runs = append(runs, runID)
		}
		applied(b, s, store.ControlUnpause)
		var both sync.WaitGroup
		for _, e := range []*engine.Engine{serve, wake} {
			both.Go(func() {
				if err := e.Effects().Enforce(); err != nil {
					t.Error(err)
				}
			})
		}
		both.Wait()
		serve.Wait()
		wake.Wait()
		for _, runID := range runs {
			expect(t, "status of "+runID, b.status(runID), store.RunCompleted)
		}
		expect(t, "calls", calls.Load(), int32(3))
		expect(t, "start order", strings.Join(order.started(), ","), strings.Join(runs, ","))
	})
}
