package waitdue_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/engine/waitdue"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

// standing is a clock that stands at a time; a sleep returns at once, or fails when told to.
type standing struct {
	at    time.Time
	fails bool
}

func (s standing) Now() time.Time { return s.at }

func (s standing) Sleep(context.Context, time.Duration) error {
	if s.fails {
		return context.Canceled
	}
	return nil
}

// bench is the deadlines of one test, with what they did.
type bench struct {
	held    *memory.Store
	armed   *wakestest.Recorder
	logs    bytes.Buffer
	run     *loaded
	openErr error
	resumed []string
	failed  []error
	given   []earlyevent.Delivery
}

func newBench(saved ...store.StepResult) *bench {
	return &bench{held: memory.New(), armed: &wakestest.Recorder{}, run: runWith(store.RunWaiting, saved...)}
}

func (b *bench) deadlines(now time.Time) waitdue.Deadlines[*loaded] {
	return waitdue.Deadlines[*loaded]{
		Store: b.held, Scheduler: b.armed, Clock: standing{at: now}, Logger: slog.New(slog.NewTextHandler(&b.logs, nil)),
		Spawn:  func(work func(context.Context)) { work(context.Background()) },
		Failed: func(_, _ string, err error) { b.failed = append(b.failed, err) },
		Lock:   func(string) func() { return func() {} },
		After: func(_ string, work func(bool)) bool {
			work(false)
			return true
		},
		Resume: func(runID string) { b.resumed = append(b.resumed, runID) },
		Deliver: func(_ string, d earlyevent.Delivery) (bool, error) {
			b.given = append(b.given, d)
			return true, nil
		},
		Open: func(string) (*loaded, error) { return b.run, b.openErr },
	}
}

func dueName(t *testing.T, at time.Time) string {
	t.Helper()
	wake, err := wakes.ForWaitDeadline(wakes.StepKey{Run: runA, Path: "w", Attempt: 1}, at)
	if err != nil {
		t.Fatal(err)
	}
	return wake.Name
}

func TestAWakeThatIsNotAWaitDeadlineWakeIsRefused(t *testing.T) {
	if err := newBench().deadlines(noon()).Due("deliver-run-a-1"); !errors.Is(err, wakes.ErrKeyedName) {
		t.Errorf("the wake gave %v", err)
	}
}

func TestAWakeForARunThatIsGoneOrAStepThatEndedChangesNothing(t *testing.T) {
	gone := newBench(parked())
	gone.openErr = fmt.Errorf("loading: %w", store.ErrNotFound)
	ended := newBench()
	for name, b := range map[string]*bench{"a gone run": gone, "an ended step": ended} {
		if err := b.deadlines(noon().Add(2 * time.Hour)).Due(dueName(t, noon())); err != nil || len(b.run.expired) != 0 {
			t.Errorf("%s gave %v and expired %d", name, err, len(b.run.expired))
		}
	}
	broken := newBench(parked())
	broken.openErr = errors.New("the store is down")
	if err := broken.deadlines(noon()).Due(dueName(t, noon())); err == nil {
		t.Error("a run that could not be loaded was not reported")
	}
}

func TestAWakeBeforeTheDeadlineArmsItAgainAtTheDeadline(t *testing.T) {
	b := newBench(parked())
	if err := b.deadlines(noon()).Due(dueName(t, noon())); err != nil {
		t.Fatal(err)
	}
	once := b.armed.Of(wakestest.VerbOnce)
	if len(once) != 1 || !once[0].Wake.At.Equal(noon().Add(time.Hour)) || len(b.run.expired) != 0 {
		t.Errorf("armed %+v and expired %d", once, len(b.run.expired))
	}
}

func TestAWakePastTheDeadlineEndsTheStepOnceAndResumesTheRun(t *testing.T) {
	b := newBench(parked())
	b.run.waiting = true
	if err := b.deadlines(noon().Add(time.Hour)).Due(dueName(t, noon())); err != nil {
		t.Fatal(err)
	}
	if len(b.run.expired) != 1 || len(b.resumed) != 1 {
		t.Errorf("expired %d and resumed %v", len(b.run.expired), b.resumed)
	}
}

func TestAnArrivalHoldingTheClaimDefersTheDeadlineOneLockTerm(t *testing.T) {
	b := newBench(parked())
	if _, err := b.held.ClaimUnique(stepplan.WaitClaimTool, []string{runA, "w", "1"}, "event-x"); err != nil {
		t.Fatal(err)
	}
	if err := b.deadlines(noon().Add(time.Hour)).Due(dueName(t, noon())); err != nil {
		t.Fatal(err)
	}
	once := b.armed.Of(wakestest.VerbOnce)
	if len(once) != 1 || !once[0].Wake.At.Equal(noon().Add(time.Hour+runlock.Term)) || len(b.run.expired) != 0 {
		t.Errorf("armed %+v and expired %d", once, len(b.run.expired))
	}
	if err := b.deadlines(noon().Add(time.Hour + runlock.Term)).Due(dueName(t, noon())); err != nil {
		t.Fatal(err)
	}
	if len(b.run.expired) != 1 || len(b.resumed) != 0 {
		t.Errorf("past the term expired %d and resumed %v", len(b.run.expired), b.resumed)
	}
}

// brokenStore refuses every claim and every listing.
type brokenStore struct{ *memory.Store }

func (brokenStore) ClaimUnique(string, []string, string) (bool, error) {
	return false, errors.New("the store is down")
}

func (brokenStore) Runs(string) ([]store.Run, error) { return nil, errors.New("the store is down") }

func TestAClaimTheStoreCannotAnswerFailsTheWake(t *testing.T) {
	b := newBench(parked())
	d := b.deadlines(noon().Add(time.Hour))
	d.Store = brokenStore{b.held}
	if err := d.Due(dueName(t, noon())); err == nil {
		t.Error("a broken claim was not reported")
	}
}

func TestAWakeARunIDCannotNameIsLoggedAndNotArmed(t *testing.T) {
	b := newBench(parked())
	b.deadlines(noon()).Arm("not a run id!", b.run.saved)
	if len(b.armed.Calls()) != 0 || !strings.Contains(b.logs.String(), "wake not armed") {
		t.Errorf("armed %d wakes and logged %q", len(b.armed.Calls()), b.logs.String())
	}
}

func TestWithNoSchedulerTheDeadlineIsTimedHereAndEndsTheStep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(parked())
		d := b.deadlines(noon().Add(time.Hour))
		d.Scheduler = nil
		d.Arm(runA, b.run.saved)
		synctest.Wait()
		if len(b.run.expired) != 1 || len(b.failed) != 1 || b.failed[0] != nil {
			t.Errorf("expired %d and failed %v", len(b.run.expired), b.failed)
		}
	})
}

func TestATimedDeadlineTheEngineClosedBeforeEndsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(parked())
		d := b.deadlines(noon().Add(time.Hour))
		d.Scheduler, d.Clock = nil, standing{at: noon(), fails: true}
		d.Arm(runA, b.run.saved)
		synctest.Wait()
		if len(b.run.expired) != 0 || len(b.failed) != 0 {
			t.Errorf("expired %d and failed %v", len(b.run.expired), b.failed)
		}
	})
}

func TestAnEarlyWakeWithNoSchedulerIsNotTimedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(parked())
		d := b.deadlines(noon())
		d.Scheduler = nil
		if err := d.Due(dueName(t, noon())); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if len(b.failed) != 0 {
			t.Errorf("the early wake was timed again: %v", b.failed)
		}
	})
}

func TestEveryWaitingRunHasItsDeadlinesArmedAgainAtStart(t *testing.T) {
	b := newBench(parked())
	if err := b.held.CreateRun(store.Run{ID: runA, Status: store.RunWaiting}); err != nil {
		t.Fatal(err)
	}
	if err := b.deadlines(noon()).ArmAll(); err != nil || len(b.armed.Of(wakestest.VerbOnce)) != 1 {
		t.Errorf("arming gave %v and armed %d", err, len(b.armed.Of(wakestest.VerbOnce)))
	}
	b.openErr = errors.New("the store is down")
	if err := b.deadlines(noon()).ArmAll(); err == nil {
		t.Error("a run that could not be loaded was not reported")
	}
	d := b.deadlines(noon())
	d.Store = brokenStore{b.held}
	if err := d.ArmAll(); err == nil {
		t.Error("a listing that failed was not reported")
	}
}

func TestASettledStepHasItsDeadlineWakeCancelled(t *testing.T) {
	b := newBench()
	d := b.deadlines(noon())
	d.Cancel(runA, parked())
	settled := parked()
	settled.Output = nil
	d.Cancel(runA, settled)
	d.Scheduler = nil
	d.Cancel(runA, parked())
	if got := b.armed.Of(wakestest.VerbCancel); len(got) != 1 || len(b.failed) != 1 {
		t.Errorf("cancelled %+v and failed %v", got, b.failed)
	}
}
