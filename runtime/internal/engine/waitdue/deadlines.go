package waitdue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// Store is what the deadlines read and claim of the store.
type Store interface {
	store.Claims
	Claimer
	Runs(status string) ([]store.Run, error)
}

// Deadlines is the engine as waitFor deadlines and late events reach it. Scheduler arms the wait-deadline wakes and is
// nil on a server whose own loops keep the time, where each is timed in this process instead.
type Deadlines[R Run] struct {
	Store     Store
	Scheduler wakes.Scheduler
	Clock     seams.Clock
	Logger    *slog.Logger
	// Spawn runs work the engine owns, which ends with the engine.
	Spawn func(func(context.Context))
	// Failed logs a failure of work that has no caller to give it to.
	Failed func(runID, what string, err error)
	// Lock takes a run's lock and gives back the release; After runs work once the run's lock is free.
	Lock  func(runID string) func()
	After func(runID string, work func(later bool)) bool
	// Resume drives a run again.
	Resume func(runID string)
	// Deliver gives an event to the run under its lock and says whether a step took it.
	Deliver func(runID string, d earlyevent.Delivery) (bool, error)
	// Open loads a run.
	Open func(runID string) (R, error)
}

// Due ends the parked waitFor step a wait-deadline wake names (wakes.ForWaitDeadline) by its otherwise, once: it reads
// the run, finds the attempt still waiting, and takes the step in one store.ClaimUnique write that an arriving event
// races. A wake for a step that already ended, or a run that is gone, changes nothing. When an arrival holds the claim
// but the step still waits, that arrival has not saved yet, or failed to: the wake is armed again (keyed, so
// idempotent) one run lock term after the deadline, by when a living arrival has saved or its retry has claimed again.
// A step still waiting then was left by an arrival that died, and the deadline ends it; a retry of that event is
// refused as expired. The guard registers it as the keyed handler of wakes.WaitDeadlinePrefix.
func (d Deadlines[R]) Due(name string) error {
	keyed, ok := wakes.WaitDeadlineOf(name)
	if !ok {
		return fmt.Errorf("%w: %q is not a wait-deadline wake name", wakes.ErrKeyedName, name)
	}
	resumed, err := d.dueLocked(keyed)
	if resumed && err == nil {
		d.Resume(keyed.Run)
	}
	return err
}

func (d Deadlines[R]) dueLocked(keyed wakes.Keyed) (bool, error) {
	defer d.Lock(keyed.Run)()
	r, err := d.Open(keyed.Run)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	res, deadline, found := waitingAt(r.Saved(), keyed)
	if !found {
		return false, nil
	}
	if d.Clock.Now().Before(deadline) {
		d.arm(keyed.Run, WakeAt(keyed.Run, res, deadline), false)
		return false, nil
	}
	won, err := d.Store.ClaimUnique(stepplan.WaitClaimTool, claimKey(keyed.Run, res.Path, res.Attempt),
		stepplan.WaitDeadlineHolder)
	if err != nil {
		return false, err
	}
	if !won && d.Clock.Now().Before(deadline.Add(runlock.Term)) {
		d.arm(keyed.Run, WakeAt(keyed.Run, res, deadline.Add(runlock.Term)), true)
		return false, nil
	}
	return r.Expire(res, deadline)
}

// waitingAt finds the parked waitFor attempt a wait-deadline wake names, with its deadline.
func waitingAt(saved []store.StepResult, keyed wakes.Keyed) (store.StepResult, time.Time, bool) {
	for _, res := range saved {
		deadline, ok := DeadlineOf(res)
		if ok && res.Attempt == keyed.Number && wakes.PathKey(res.Path) == keyed.Path {
			return res, deadline, true
		}
	}
	return store.StepResult{}, time.Time{}, false
}

// Arm arms one keyed wait-deadline wake for each parked waitFor attempt of the paused run that keeps a deadline. No
// sweep reads the waiting runs for them.
func (d Deadlines[R]) Arm(runID string, saved []store.StepResult) {
	for _, res := range saved {
		if deadline, ok := DeadlineOf(res); ok {
			d.arm(runID, WakeAt(runID, res, deadline), true)
		}
	}
}

// arm arms a wait-deadline wake through the scheduler. With none, as on a server whose own loops keep the time, it
// times the wake in this process, once: timed says whether an early wake may be timed again, which a wake that fired
// early in this process never is.
func (d Deadlines[R]) arm(runID string, wake wakes.Wake, timed bool) {
	owner := slog.String("runId", runID)
	if wake.Name == "" {
		d.Logger.Error("wake not armed", owner, slog.String("error", "the run id cannot name a wake"))
		return
	}
	if d.Scheduler != nil {
		arming := wakes.Arming{Scheduler: d.Scheduler, Sleep: d.Clock.Sleep, Logger: d.Logger}
		d.Spawn(func(ctx context.Context) { arming.Arm(ctx, owner, wake) })
		return
	}
	if timed {
		d.Spawn(func(ctx context.Context) { go d.sleepTo(ctx, wake) })
	}
}

// sleepTo sleeps to a wait-deadline wake on the clock and runs it, unless the engine closes first.
func (d Deadlines[R]) sleepTo(ctx context.Context, wake wakes.Wake) {
	if d.Clock.Sleep(ctx, wake.At.Sub(d.Clock.Now())) != nil {
		return
	}
	keyed, _ := wakes.WaitDeadlineOf(wake.Name)
	d.Failed(keyed.Run, "a waitFor deadline could not end its step", d.Due(wake.Name))
}

// ArmAll times again, in this process, the deadline of every parked waitFor step, for a guard whose own loops keep
// the time and so lost its timers when it stopped. It reads the waiting runs once, at start; it is no sweep, and a
// guard that arms its wakes outside never calls it.
func (d Deadlines[R]) ArmAll() error {
	runs, err := d.Store.Runs(store.RunWaiting)
	if err != nil {
		return fmt.Errorf("listing the waiting runs: %w", err)
	}
	found := []error{}
	for _, run := range runs {
		r, err := d.Open(run.ID)
		if err != nil {
			found = append(found, err)
			continue
		}
		d.Arm(r.Record().ID, r.Saved())
	}
	return errors.Join(found...)
}

// Cancel cancels the wait-deadline wake of a waitFor attempt an event settled, through the scheduler that armed it; a
// wake left armed finds the step ended and changes nothing.
func (d Deadlines[R]) Cancel(runID string, res store.StepResult) {
	deadline, ok := DeadlineOf(res)
	if !ok || d.Scheduler == nil {
		return
	}
	wake := WakeAt(runID, res, deadline)
	d.Spawn(func(ctx context.Context) {
		d.Failed(runID, "a wait-deadline wake could not be cancelled", d.Scheduler.Cancel(ctx, wake))
	})
}
