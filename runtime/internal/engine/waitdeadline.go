package engine

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// ErrWaitExpired refuses a targeted event whose waitFor step stopped waiting because its deadline passed. It changes
// nothing, and the event is not held for later.
var ErrWaitExpired = errors.New("the step this event was for stopped waiting when its deadline passed; " +
	"start a new run to send it again")

// ErrWaitSettled refuses a targeted event whose waitFor step another event already settled. It changes nothing, and
// the event is not held for later.
var ErrWaitSettled = errors.New("another event already settled the step this event was for; " +
	"there is nothing to send it to")

// notAwaited is a delivery no step of the run waits for: refused when it came after its waitFor step ended, and
// otherwise held early.
func (e *Engine) notAwaited(seen *runner, d Delivery) error {
	if err := seen.late(d); err != nil {
		return err
	}
	return e.holdEarly(seen.run.ID, d)
}

// notLate drops the refusal of a late event, which a queued delivery has no caller to give to and changes nothing.
func notLate(err error) error {
	if IsLate(err) {
		return nil
	}
	return err
}

// IsLate tells whether an error refuses a targeted event that came after its waitFor step ended.
func IsLate(err error) bool {
	return errors.Is(err, ErrWaitExpired) || errors.Is(err, ErrWaitSettled)
}

// WaitDue ends the parked waitFor step a wait-deadline wake names (wakes.ForWaitDeadline) by its otherwise, once: it
// reads the run, finds the attempt still waiting, and takes the step in one store.ClaimUnique write that an arriving
// event races. A wake for a step that already ended, or a run that is gone, changes nothing. When an arrival holds
// the claim but the step still waits, that arrival has not saved yet, or failed to: the wake is armed again (keyed,
// so idempotent) one run lock term after the deadline, by when a living arrival has saved or its retry has claimed
// again. A step still waiting then was left by an arrival that died, and the deadline ends it; a retry of that event
// is refused as expired. The guard registers it as the keyed handler of wakes.WaitDeadlinePrefix.
func (e *Engine) WaitDue(_ context.Context, name string) error {
	keyed, ok := wakes.WaitDeadlineOf(name)
	if !ok {
		return fmt.Errorf("%w: %q is not a wait-deadline wake name", wakes.ErrKeyedName, name)
	}
	resumed, err := e.waitDueLocked(keyed)
	if resumed && err == nil {
		e.resume(keyed.Run)
	}
	return err
}

func (e *Engine) waitDueLocked(keyed wakes.Keyed) (bool, error) {
	defer e.runs.Lock(keyed.Run)()
	r, err := e.load(keyed.Run)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	res, deadline, found := r.waitingAt(keyed)
	if !found {
		return false, nil
	}
	if e.options.Clock.Now().Before(deadline) {
		e.armWaitDeadline(r.run.ID, wakeAt(r.run.ID, res, deadline), false)
		return false, nil
	}
	won, err := e.options.Store.ClaimUnique(stepplan.WaitClaimTool,
		waitClaimKey(r.run.ID, res.Path, res.Attempt), stepplan.WaitDeadlineHolder)
	if err != nil {
		return false, err
	}
	if !won && e.options.Clock.Now().Before(deadline.Add(runlock.Term)) {
		e.armWaitDeadline(r.run.ID, wakeAt(r.run.ID, res, deadline.Add(runlock.Term)), true)
		return false, nil
	}
	r.expireWait(r.atPath(res.Path, res), res, deadline)
	return r.run.Status == store.RunWaiting, r.failed()
}

// expireWait saves a parked waitFor step as expired, telling the team first when its otherwise hands the run over.
// The drive that resumes the run then applies the otherwise: stop, continue or hand over.
func (r *runner) expireWait(a at, res store.StepResult, deadline time.Time) {
	r.custom(a, events.NameWaitEnded, map[string]any{
		keyStep: refAt(a, res.Attempt), keyEvent: a.step.Event,
	})
	expired := waitExpired(a.step, res, deadline)
	if action := a.step.Otherwise; action != nil && action.Action == plan.ActionHandOver && action.To != "" {
		r.tellTeam(a, action, fmt.Sprintf("Run %s of %s is handed to %s: the step %s got no event %s by %s.",
			r.run.ID, r.top.Agent, action.To, titleOf(a), a.step.Event, deadline.UTC().Format(time.RFC3339)))
	}
	r.complete(a, expired)
}

// waitingAt finds the parked waitFor attempt a wait-deadline wake names, with its deadline.
func (r *runner) waitingAt(keyed wakes.Keyed) (store.StepResult, time.Time, bool) {
	for _, res := range r.savedSteps() {
		deadline, ok := waitDeadlineOf(res)
		if ok && res.Attempt == keyed.Number && wakes.PathKey(res.Path) == keyed.Path {
			return res, deadline, true
		}
	}
	return store.StepResult{}, time.Time{}, false
}

// late refuses a targeted event that found no step waiting for it when every waitFor step of the plan for it has
// ended: by its deadline, or by another arrival. A held event given again is never refused.
func (r *runner) late(d Delivery) error {
	if d.RunID == "" || d.Took != nil {
		return nil
	}
	switch lateOf(r.top, r.saved, d.Event, d.Source) {
	case lateExpired:
		return fmt.Errorf("run %s: %w", r.run.ID, ErrWaitExpired)
	case lateSettled:
		return fmt.Errorf("run %s: %w", r.run.ID, ErrWaitSettled)
	case lateNone:
	}
	return nil
}

// lateForEnded refuses a targeted event addressed to a run that already ended, when the waitFor steps it was for
// ended by their deadline or by another arrival. A run still going is left to the delivery itself.
func (e *Engine) lateForEnded(d Delivery) error {
	if d.RunID == "" || d.Took != nil {
		return nil
	}
	r, err := e.load(d.RunID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !finalStatus(r.run.Status) {
		return nil
	}
	return r.late(d)
}

// armWaitDeadlines arms one keyed wait-deadline wake for each parked waitFor attempt of the paused run that keeps a
// deadline. No sweep reads the waiting runs for them.
func (r *runner) armWaitDeadlines() {
	for _, res := range r.savedSteps() {
		if deadline, ok := waitDeadlineOf(res); ok {
			r.e.armWaitDeadline(r.run.ID, wakeAt(r.run.ID, res, deadline), true)
		}
	}
}

// wakeAt is the wait-deadline wake of a parked attempt; a run id that cannot name one gives a wake with no name,
// which arming logs and skips.
func wakeAt(runID string, res store.StepResult, deadline time.Time) wakes.Wake {
	wake, err := wakes.ForWaitDeadline(wakes.StepKey{Run: runID, Path: res.Path, Attempt: res.Attempt}, deadline)
	if err != nil {
		return wakes.Wake{At: deadline}
	}
	return wake
}

// armWaitDeadline arms a wait-deadline wake through WaitDeadlines, else through Wakes. With neither, as on a server
// whose own loops keep the time, it times the wake in this process, once: timed says whether an early wake may be
// timed again, which a wake that fired early in this process never is.
func (e *Engine) armWaitDeadline(runID string, wake wakes.Wake, timed bool) {
	owner := slog.String("runId", runID)
	if wake.Name == "" {
		e.options.Logger.Error("wake not armed", owner, slog.String("error", "the run id cannot name a wake"))
		return
	}
	if scheduler := cmp.Or(e.options.WaitDeadlines, e.options.Wakes); scheduler != nil {
		arming := wakes.Arming{Scheduler: scheduler, Sleep: e.options.Clock.Sleep, Logger: e.options.Logger}
		e.spawn(func(ctx context.Context) { arming.Arm(ctx, owner, wake) })
		return
	}
	if timed {
		e.spawn(func(ctx context.Context) { go e.timeWaitDeadline(ctx, wake) })
	}
}

// timeWaitDeadline sleeps to a wait-deadline wake on the engine's clock and runs it, unless the engine closes first.
func (e *Engine) timeWaitDeadline(ctx context.Context, wake wakes.Wake) {
	if e.options.Clock.Sleep(ctx, wake.At.Sub(e.options.Clock.Now())) != nil {
		return
	}
	keyed, _ := wakes.WaitDeadlineOf(wake.Name)
	e.failedLater(keyed.Run, "a waitFor deadline could not end its step", e.WaitDue(ctx, wake.Name))
}

// ArmWaitDeadlines times again, in this process, the deadline of every parked waitFor step, for a guard whose own
// loops keep the time and so lost its timers when it stopped. It reads the waiting runs once, at start; it is no
// sweep, and a guard that arms its wakes outside never calls it.
func (e *Engine) ArmWaitDeadlines() error {
	runs, err := e.options.Store.Runs(store.RunWaiting)
	if err != nil {
		return fmt.Errorf("listing the waiting runs: %w", err)
	}
	found := []error{}
	for _, run := range runs {
		r, err := e.load(run.ID)
		if err != nil {
			found = append(found, err)
			continue
		}
		r.armWaitDeadlines()
	}
	return errors.Join(found...)
}

// holdEarly keeps an event no step waits for yet, and gives it at once to a step that parked for it as it was held.
func (e *Engine) holdEarly(runID string, d Delivery) error {
	early := earlyevent.Early{
		RunID: d.RunID, Event: d.Event, Source: d.Source, Payload: d.Payload, At: e.options.Clock.Now(),
		Again: d.Took != nil,
	}
	if held, err := earlyevent.Hold(e.options.Store, early); !held || !e.parkedFor(runID, d) {
		return err
	}
	e.runs.After(runID, func(bool) {
		e.failedLater(runID, "a held early event could not be given to its run", e.giveHeld(early))
	})
	return nil
}

// parkedFor reads the run again, after an early event was held, and says whether a step parked for it meanwhile.
func (e *Engine) parkedFor(runID string, d Delivery) bool {
	now, err := e.load(runID)
	return err == nil && len(earlyevent.Awaiting(now.saved, d.Event)) > 0
}

// giveHeld gives an early event just held to the step that parked as it was held, under the run's lock, so it never
// waits for the next start or wake; the drive then goes on.
func (e *Engine) giveHeld(early earlyevent.Early) error {
	return earlyevent.GiveHeld(e.options.Store, early, func(took *store.Took, payload any) error {
		d := Delivery{Event: early.Event, Source: early.Source, RunID: early.RunID, Payload: payload, Took: took}
		given, err := e.deliverLocked(early.RunID, d)
		if given && err == nil {
			e.resume(early.RunID)
		}
		return err
	})
}

// lateness is what a targeted event that found no step waiting for it meets: nothing settled its step, so it may be
// held early; the step's deadline passed; or another arrival settled it.
type lateness int

const (
	lateNone lateness = iota
	lateExpired
	lateSettled
)

// waitParked is the result of a waitFor step that parks for its event. A step whose plan states a within keeps its
// deadline, now plus within, in its output marker: an additive field a step parked before keeps empty, so it never
// expires.
func waitParked(step *plan.Step, now time.Time) store.StepResult {
	parked := store.StepResult{Status: events.StatusWaiting, Attempt: 1, Awaiting: step.Event}
	if step.Within.Value > 0 {
		parked.Output = map[string]any{stepplan.WaitDeadlineKey: now.Add(step.Within.Value).UTC().Format(time.RFC3339)}
	}
	return parked
}

// waitDeadlineOf gives the deadline a parked waitFor step keeps; false for any other step, a slow step's ticket, and
// a waitFor step parked with no deadline.
func waitDeadlineOf(res store.StepResult) (time.Time, bool) {
	if res.Status != events.StatusWaiting || res.Awaiting == "" ||
		strings.HasPrefix(res.Awaiting, earlyevent.TicketPrefix) {
		return time.Time{}, false
	}
	marker, isMap := res.Output.(map[string]any)
	text, isText := marker[stepplan.WaitDeadlineKey].(string)
	if !isMap || !isText {
		return time.Time{}, false
	}
	deadline, err := time.Parse(time.RFC3339, text)
	return deadline, err == nil
}

// waitExpired is the result of a waitFor step whose deadline passed with no event: failed and marked expired, so its
// otherwise decides what happens next, with an error naming the code, the event, the within and the deadline.
func waitExpired(step *plan.Step, res store.StepResult, deadline time.Time) store.StepResult {
	expired := res
	expired.Status = events.StatusFailed
	expired.Awaiting, expired.Output, expired.Expired = "", nil, true
	expired.Error = stepplan.CodeWaitExpired + ": no event " + step.Event + " within " + step.Within.Text + ", by " +
		deadline.UTC().Format(time.RFC3339)
	return expired
}

// lateOf tells what a targeted event no step waits for meets. It answers lateNone unless every waitFor step of the
// plan for that event and sender has ended: a step not reached yet, or one inside a loop, may still take it early.
// Otherwise the last such step in plan order decides: expired by its deadline, or settled by another arrival.
func lateOf(p *plan.Plan, saved map[string]store.StepResult, event, source string) lateness {
	late, open := lateNone, false
	plan.Walk(p, func(path string, s *plan.Step) {
		if s.Kind != plan.KindWaitFor || s.Event != event || s.Source != "" && s.Source != source {
			return
		}
		res, found := saved[path]
		ended := endedAs(res)
		if !found || ended == lateNone {
			open = true
			return
		}
		late = ended
	})
	if open {
		return lateNone
	}
	return late
}

// endedAs tells how a waitFor step's saved result ended: expired by its deadline, settled by an arrival, or neither,
// as one still waiting or failed for another reason.
func endedAs(res store.StepResult) lateness {
	switch {
	case res.Expired && strings.HasPrefix(res.Error, stepplan.CodeWaitExpired+":"):
		return lateExpired
	case res.Status == events.StatusDone:
		return lateSettled
	}
	return lateNone
}
