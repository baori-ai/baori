package engine_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/engine/waitdue"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

const (
	waitContinues = `{"id":"reply","kind":"waitFor","event":"customer-replied","within":"2d",` +
		`"otherwise":{"action":"continue"}}`
	waitHandsOver = `{"id":"reply","kind":"waitFor","event":"customer-replied","within":"2d",` +
		`"otherwise":{"action":"handover","to":"support"}}`
	waitWithin = 48 * time.Hour
	lateBy     = 50 * time.Second
	tolerance  = time.Minute
	replyPath  = "reply"
)

// armedOutside swaps the bench's engine for one that arms its wakes outside, as a guard on Lambda does, and gives
// what it armed.
func (b *bench) armedOutside() *wakestest.Recorder {
	armed := &wakestest.Recorder{}
	b.engine = engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler), Wakes: armed,
	})
	b.t.Cleanup(b.engine.Close)
	return armed
}

// deadlineWakes lists the wait-deadline wakes armed.
func deadlineWakes(armed *wakestest.Recorder) []wakes.Wake {
	found := []wakes.Wake{}
	for _, call := range armed.Of(wakestest.VerbOnce) {
		if strings.HasPrefix(call.Wake.Name, wakes.WaitDeadlinePrefix) {
			found = append(found, call.Wake)
		}
	}
	return found
}

// fire runs a wait-deadline wake as the guard's keyed handler does and waits for the drive it resumes.
func (b *bench) fire(wake wakes.Wake) {
	b.t.Helper()
	if err := b.engine.WaitDue(context.Background(), wake.Name); err != nil {
		b.t.Fatalf("running the wait-deadline wake: %v", err)
	}
	b.engine.Wait()
}

// waitEndings counts the wait.ended events of the waitFor step.
func (b *bench) waitEndings(runID string) int {
	count := 0
	for _, event := range b.events(runID) {
		if event.Name == events.NameWaitEnded {
			count++
		}
	}
	return count
}

// @obligation SV-61
// @obligation AC-35
// @obligation LW-10
// Replaces TestAC30AWaitForStepParksWithNoDeadlineAndNoSweepEndsIt (OQ12 open, no deadline) under ruling OQ-B.
func TestAC35AParkedWaitForKeepsItsDeadlineAndArmsOneKeyedWakeAndNoSweepEndsIt(t *testing.T) {
	inBubble(t, func(b *bench) {
		armed := b.armedOutside()
		parkedAt := time.Now()
		runID := b.runToRest(planOf(b.t, waitFor, afterStep), nil)
		marker, _ := b.stepResult(runID, replyPath).Output.(map[string]any)
		text, _ := marker[stepplan.WaitDeadlineKey].(string)
		deadline, err := time.Parse(time.RFC3339, text)
		expect(t, "the step keeps its deadline", err == nil && deadline.Equal(parkedAt.Add(waitWithin)), true)
		found := deadlineWakes(armed)
		if len(found) != 1 || !found[0].At.Equal(deadline) {
			t.Fatalf("got wakes %+v, want one wait-deadline wake at %v", found, deadline)
		}
		keyed, _ := wakes.WaitDeadlineOf(found[0].Name)
		expect(t, "the wake names the run", keyed.Run, runID)
		expect(t, "the run keeps no sweep deadline", b.run(runID).Deadline.IsZero(), true)
		pass(waitWithin + time.Hour)
		expireNow(b.t, b.engine)
		expect(t, "status after the deadline and a sweep", b.status(runID), store.RunWaiting)
		b.fire(found[0])
		expect(t, "status once the wake ran", b.status(runID), store.RunStopped)
	})
}

// @obligation SV-61
// @obligation AC-35
func TestAC35AWaitForParkedBeforeDeadlinesKeepsNoneAndNeverExpires(t *testing.T) {
	inBubble(t, func(b *bench) {
		armed := b.armedOutside()
		runID := b.runToRest(planOf(b.t, waitFor, afterStep), nil)
		old := b.stepResult(runID, replyPath)
		old.Output = nil
		if err := b.store.SaveStep(runID, replyPath, old); err != nil {
			t.Fatalf("saving the step as one parked before deadlines: %v", err)
		}
		pass(30 * 24 * time.Hour)
		b.fire(deadlineWakes(armed)[0])
		expect(t, "status a month on", b.status(runID), store.RunWaiting)
		delivered, err := b.engine.Deliver(engine.Delivery{Event: eventNam, RunID: runID})
		b.engine.Wait()
		if err != nil || delivered.Taken != 1 {
			t.Fatalf("got %+v, %v, want the event taken", delivered, err)
		}
		expect(t, "status after the event", b.status(runID), store.RunCompleted)
	})
}

type otherwiseRow struct {
	name   string
	step   string
	status string
	after  bool
	told   bool
}

func otherwiseRows() []otherwiseRow {
	return []otherwiseRow{
		{name: "stop", step: waitFor, status: store.RunStopped},
		{name: "continue", step: waitContinues, status: store.RunCompleted, after: true},
		{name: "hand over", step: waitHandsOver, status: store.RunStopped, told: true},
	}
}

func (b *bench) expectEndedBy(runID string, row otherwiseRow) {
	b.t.Helper()
	expect(b.t, "run status", b.status(runID), row.status)
	reply := b.stepResult(runID, replyPath)
	expect(b.t, "the step expired", reply.Expired && reply.Status == events.StatusFailed, true)
	expect(b.t, "wait.ended events", b.waitEndings(runID), 1)
	_, steps, _ := b.store.LoadRun(runID)
	ran := len(steps) == 2
	expect(b.t, "the next step ran", ran, row.after)
	messages, _ := b.store.Outbox()
	told := len(messages) == 1 && messages[0].RunID == runID && strings.Contains(messages[0].Text, "support")
	expect(b.t, "the team was told", told, row.told)
}

// @obligation SV-62
// @obligation AC-36
func TestAC36AtTheDeadlineALambdaWaitForEndsByItsOtherwiseOnce(t *testing.T) {
	for _, row := range otherwiseRows() {
		t.Run(row.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				armed := b.armedOutside()
				runID := b.runToRest(planOf(b.t, row.step, afterStep), nil)
				wake := deadlineWakes(armed)[0]
				pass(waitWithin + time.Second)
				b.fire(wake)
				b.fire(wake)
				b.expectEndedBy(runID, row)
			})
		})
	}
}

// @obligation SV-62
// @obligation AC-36
func TestAC36AtTheDeadlineAServerWaitForEndsByItsOtherwiseOnce(t *testing.T) {
	for _, row := range otherwiseRows() {
		t.Run(row.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				runID := b.runToRest(planOf(b.t, row.step, afterStep), nil)
				pass(waitWithin + time.Second)
				b.engine.Wait()
				b.expectEndedBy(runID, row)
			})
		})
	}
}

// @obligation SV-62
// @obligation AC-37
func TestAC37ADeadlineWakeThatFiresLateEndsTheStepWithinTheTolerance(t *testing.T) {
	inBubble(t, func(b *bench) {
		armed := b.armedOutside()
		runID := b.runToRest(planOf(b.t, waitFor, afterStep), nil)
		wake := deadlineWakes(armed)[0]
		pass(time.Until(wake.At) + lateBy)
		b.fire(wake)
		var ended time.Time
		for _, event := range b.events(runID) {
			if event.Name == events.NameWaitEnded {
				ended = event.Timestamp.Time
			}
		}
		if ended.Before(wake.At) || ended.After(wake.At.Add(tolerance)) {
			t.Errorf("the step ended at %v, want within %v after its deadline %v", ended, tolerance, wake.At)
		}
		expect(t, "run status", b.status(runID), store.RunStopped)
	})
}

// @obligation SV-62
func TestAWaitDeadlineWakeThatFiresEarlyIsArmedAgainAndEndsNothing(t *testing.T) {
	inBubble(t, func(b *bench) {
		armed := b.armedOutside()
		runID := b.runToRest(planOf(b.t, waitFor, afterStep), nil)
		wake := deadlineWakes(armed)[0]
		b.fire(wake)
		expect(t, "status after an early wake", b.status(runID), store.RunWaiting)
		expect(t, "wakes armed", len(deadlineWakes(armed)), 2)
	})
}

func TestAWaitDeadlineWakeWithABadNameOrForARunThatIsGoneIsHandled(t *testing.T) {
	inBubble(t, func(b *bench) {
		if err := b.engine.WaitDue(context.Background(), "waitdue-nothing"); !errors.Is(err, wakes.ErrKeyedName) {
			t.Errorf("got %v, want the name refused", err)
		}
		gone, _ := wakes.ForWaitDeadline(wakes.StepKey{Run: "run_never_parked", Path: replyPath, Attempt: 1}, time.Now())
		if err := b.engine.WaitDue(context.Background(), gone.Name); err != nil {
			t.Errorf("got %v, want a wake for a missing run to change nothing", err)
		}
	})
}

// @obligation SV-63
// @obligation AC-38
func TestAC38ALateTargetedEventIsRefusedAndNeverHeld(t *testing.T) {
	inBubble(t, func(b *bench) {
		armed := b.armedOutside()
		expired := b.runToRest(planOf(b.t, waitFor, afterStep), nil)
		settled := b.runToRest(planOf(b.t, waitFor, afterStep), nil)
		if _, err := b.engine.Deliver(engine.Delivery{Event: eventNam, RunID: settled}); err != nil {
			t.Fatalf("settling: %v", err)
		}
		b.engine.Wait()
		pass(waitWithin + time.Second)
		b.fire(deadlineWakes(armed)[0])
		_, err := b.engine.Deliver(engine.Delivery{Event: eventNam, RunID: expired})
		expect(t, "a late event for an expired step is refused", errors.Is(err, waitdue.ErrExpired), true)
		_, err = b.engine.Deliver(engine.Delivery{Event: eventNam, RunID: settled})
		expect(t, "a late event for a settled step is refused", errors.Is(err, waitdue.ErrSettled), true)
		for _, runID := range []string{expired, settled} {
			held, _ := b.store.TicketAnswers(runID)
			expect(t, "events held", len(held), 0)
		}
		delivered, err := b.engine.Deliver(engine.Delivery{Event: eventNam})
		if err != nil || delivered.Taken != 0 {
			t.Errorf("got %+v, %v, want a broadcast taken by none", delivered, err)
		}
	})
}

// @obligation SV-62
// @obligation AC-36
func TestAServerThatRestartsTimesItsParkedDeadlinesAgainAndEndsTheStepOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := b.runToRest(planOf(b.t, waitFor, afterStep), nil)
		b.engine.Close()
		b.engine = b.newEngine(engine.ModeFakes)
		b.t.Cleanup(b.engine.Close)
		if err := b.engine.ArmWaitDeadlines(); err != nil {
			t.Fatalf("timing the deadlines again: %v", err)
		}
		pass(waitWithin + time.Second)
		b.engine.Wait()
		expect(t, "run status", b.status(runID), store.RunStopped)
		expect(t, "wait.ended events", b.waitEndings(runID), 1)
	})
}
