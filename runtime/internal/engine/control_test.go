package engine_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

const (
	operatorName = "ops"
	firstTool    = `{"id":"first","kind":"tool","tool":"first","access":"read"}`
	secondTool   = `{"id":"second","kind":"tool","tool":"second","access":"read"}`
	askLead      = `{"id":"ask","kind":"approval","approvers":["lead"],"via":{"email":true}}`
)

// controlled wires an engine to the controls of its store, as guard serve does.
func controlled(b *bench) (*engine.Engine, *controls.Service) {
	b.t.Helper()
	service, err := controls.New(b.store, scheduler.SystemClock{})
	if err != nil {
		b.t.Fatal(err)
	}
	e := engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
		Controls: service,
	})
	service.Effect(e.Effects())
	b.t.Cleanup(e.Close)
	return e, service
}

func applied(b *bench, s *controls.Service, action string) {
	b.t.Helper()
	req := controls.Request{Action: action, Who: operatorName, Reason: "a bad deploy", Revision: -1}
	if _, err := s.Apply(req); err != nil {
		b.t.Fatalf("applying %s: %v", action, err)
	}
}

func counted(b *bench, name string, calls *atomic.Int32, then func()) {
	b.stub.On(name, script(func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		calls.Add(1)
		if then != nil {
			then()
		}
		return wire.ExecuteResponse{Output: map[string]any{}}, nil
	}))
}

// AC-1: a new run under Pause is queued for later and starts once on Unpause.
func TestAC1ANewRunUnderPauseIsQueuedForLaterAndStartsOnceOnUnpause(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, s := controlled(b)
		var calls atomic.Int32
		counted(b, "first", &calls, nil)
		applied(b, s, store.ControlPause)
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)})
		e.Wait()
		if err != nil || b.status(runID) != store.RunQueued || calls.Load() != 0 {
			t.Fatalf("under pause the run is %s (%v) after %d calls", b.status(runID), err, calls.Load())
		}
		applied(b, s, store.ControlUnpause)
		e.Wait()
		if err := e.Effects().Enforce(); err != nil {
			t.Fatal(err)
		}
		e.Wait()
		expect(t, "status after unpause", b.status(runID), store.RunCompleted)
		expect(t, "calls after unpause", calls.Load(), int32(1))
	})
}

// AC-6 AC-11.
func TestAC6AC11ANewRunUnderStopIsRefusedAndUnderEmergencyStopBeforeItsChecks(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, s := controlled(b)
		applied(b, s, store.ControlStop)
		_, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)})
		if !errors.Is(err, control.ErrControlled) || !strings.Contains(err.Error(), "Stop is in force") {
			t.Fatalf("under stop the start gave %v", err)
		}
		applied(b, s, store.ControlEmergencyStop)
		refused := planOf(b.t, `{"id":"odd","kind":"tool","tool":"odd","access":"read"}`)
		refused.Steps[0].Kind = "unknown"
		_, err = e.Start(engine.StartRequest{Plan: refused})
		if !errors.Is(err, control.ErrControlled) || errors.Is(err, engine.ErrRefused) {
			t.Fatalf("under emergency stop a refused plan gave %v", err)
		}
		if runs, _ := b.store.Runs(""); len(runs) != 0 {
			t.Errorf("a refused run was stored: %+v", runs)
		}
	})
}

// AC-7: under Stop a running step finishes once and the run ends stopped at its next checkpoint.
func TestAC7UnderStopAStepRunningFinishesOnceAndTheRunEndsStoppedAtItsNextCheckpoint(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, s := controlled(b)
		var first, second atomic.Int32
		counted(b, "first", &first, func() { applied(b, s, store.ControlStop) })
		counted(b, "second", &second, nil)
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool, secondTool)})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		expect(t, "status", b.status(runID), store.RunStopped)
		expect(t, "first calls", first.Load(), int32(1))
		expect(t, "second calls", second.Load(), int32(0))
		run, _, _ := b.store.LoadRun(runID)
		if run.Reason != "Stop by ops: a bad deploy" || len(named(b.events(runID), events.NameControlApplied)) != 1 {
			t.Errorf("the run's reason is %q", run.Reason)
		}
		b.expectValidStream(runID)
	})
}

// AC-12 AC-30.
func TestAC12AC30UnderEmergencyStopARunningRunIsHeldAndOnReleaseGoesOn(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, s := controlled(b)
		var first, second atomic.Int32
		counted(b, "first", &first, func() { applied(b, s, store.ControlEmergencyStop) })
		counted(b, "second", &second, nil)
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool, secondTool)})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		expect(t, "status under emergency stop", b.status(runID), store.RunHeld)
		expect(t, "second calls while held", second.Load(), int32(0))
		applied(b, s, store.ControlUndoEmergencyStop)
		expect(t, "status after the undo", b.status(runID), store.RunHeld)
		applied(b, s, store.ControlRelease)
		e.Wait()
		expect(t, "status after release", b.status(runID), store.RunCompleted)
		expect(t, "first calls", first.Load(), int32(1))
		expect(t, "second calls", second.Load(), int32(1))
	})
}

// AC-8 AC-13.
func TestAC8AC13ARunParkedOnAnApprovalIsCancelledByStopAndHeldByEmergencyStop(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, s := controlled(b)
		held, err := e.Start(engine.StartRequest{Plan: planOf(b.t, askLead)})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		expect(t, "status before", b.status(held), store.RunWaiting)
		applied(b, s, store.ControlEmergencyStop)
		expect(t, "status under emergency stop", b.status(held), store.RunHeld)
		time.Sleep(30 * 24 * time.Hour)
		if err := e.ExpireDue(); err != nil {
			t.Fatal(err)
		}
		expect(t, "status after the deadlines passed", b.status(held), store.RunHeld)
		pending, _ := b.store.PendingApprovals()
		expect(t, "pending approvals of the held run", len(pending), 1)
		applied(b, s, store.ControlUndoEmergencyStop)
		applied(b, s, store.ControlStop)
		if _, err := s.Apply(controls.Request{Action: store.ControlCancel, Who: operatorName, Revision: -1}); err != nil {
			t.Fatal(err)
		}
		expect(t, "status after cancel", b.status(held), store.RunStopped)
		if got := named(b.events(held), events.NameControlApplied); len(got) != 2 {
			t.Errorf("the run's stream holds %d control events, want the hold and the cancel", len(got))
		}
	})
}

// AC-23: runs queued for later follow the parked runs of the stronger control.
func TestAC23RunsQueuedForLaterFollowTheParkedRunsOfTheStrongerControl(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, s := controlled(b)
		applied(b, s, store.ControlPause)
		stopped, _ := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)})
		applied(b, s, store.ControlStop)
		expect(t, "a queued run under stop", b.status(stopped), store.RunStopped)
		applied(b, s, store.ControlUndoStop)
		applied(b, s, store.ControlPause)
		held, _ := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)})
		applied(b, s, store.ControlEmergencyStop)
		expect(t, "a queued run under emergency stop", b.status(held), store.RunHeld)
		var calls atomic.Int32
		counted(b, "first", &calls, nil)
		applied(b, s, store.ControlUndoEmergencyStop)
		applied(b, s, store.ControlRelease)
		e.Wait()
		expect(t, "a released queued run", b.status(held), store.RunCompleted)
		expect(t, "calls", calls.Load(), int32(1))
	})
}
