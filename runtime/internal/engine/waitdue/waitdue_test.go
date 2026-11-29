package waitdue_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/engine/waitdue"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// The run and the event of every test.
const (
	runA = "run-a"
	paid = "paid"
)

// noon is the time every test stands at.
func noon() time.Time { return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC) }

// waitStep is a waitFor step for the event paid, with a deadline an hour after it parks.
func waitStep() *plan.Step {
	return &plan.Step{ID: "w", Kind: plan.KindWaitFor, Event: paid, Within: plan.Duration{Value: time.Hour, Text: "1h"}}
}

// parked is the result of waitStep parked at noon(), with its path.
func parked() store.StepResult {
	res := waitdue.Parked(waitStep(), noon())
	res.Path = "w"
	return res
}

// brokenClaims refuses every claim.
type brokenClaims struct{}

func (brokenClaims) ClaimUnique(string, []string, string) (bool, error) {
	return false, errors.New("the store is down")
}

func TestAParkedStepWithAWithinKeepsItsDeadlineAndOneWithoutKeepsNone(t *testing.T) {
	deadline, ok := waitdue.DeadlineOf(parked())
	if !ok || !deadline.Equal(noon().Add(time.Hour)) {
		t.Errorf("the deadline is %v %v, want an hour after noon()", deadline, ok)
	}
	plain := waitdue.Parked(&plan.Step{Event: paid}, noon())
	if _, ok := waitdue.DeadlineOf(plain); ok || plain.Output != nil {
		t.Errorf("a step with no within keeps %+v", plain)
	}
}

func TestOnlyAWaitingStepWithAReadableDeadlineHasOne(t *testing.T) {
	ticket := parked()
	ticket.Awaiting = earlyevent.TicketPrefix + "t"
	done := parked()
	done.Status = events.StatusDone
	unreadable := parked()
	unreadable.Output = map[string]any{stepplan.WaitDeadlineKey: "soon"}
	notText := parked()
	notText.Output = map[string]any{stepplan.WaitDeadlineKey: 3}
	for name, res := range map[string]store.StepResult{
		"a ticket": ticket, "a done step": done, "an unreadable deadline": unreadable, "a deadline not text": notText,
	} {
		if _, ok := waitdue.DeadlineOf(res); ok {
			t.Errorf("%s has a deadline", name)
		}
	}
}

func TestAnExpiredStepFailsNamingTheEventTheWithinAndTheDeadline(t *testing.T) {
	expired := waitdue.Expired(waitStep(), parked(), noon().Add(time.Hour))
	want := "wait_expired: no event paid within 1h, by 2026-11-29T13:00:00Z"
	if expired.Status != events.StatusFailed || !expired.Expired || expired.Awaiting != "" || expired.Error != want {
		t.Errorf("the expired step is %+v", expired)
	}
}

func TestTheTeamIsToldOnlyWhenTheOtherwiseHandsTheRunOver(t *testing.T) {
	step := waitStep()
	if _, ok := waitdue.HandOverText(step, runA, "demo", "Wait", noon()); ok {
		t.Error("a step with no otherwise tells the team")
	}
	step.Otherwise = &plan.FailureAction{Action: plan.ActionHandOver, To: "ops"}
	text, ok := waitdue.HandOverText(step, runA, "demo", "Wait", noon())
	if !ok || text != "Run run-a of demo is handed to ops: the step Wait got no event paid by 2026-11-29T12:00:00Z." {
		t.Errorf("the team is told %q %v", text, ok)
	}
}

func TestARunIDThatCannotNameAWakeGivesAWakeWithNoName(t *testing.T) {
	if wake := waitdue.WakeAt("not a run id!", parked(), noon()); wake.Name != "" || !wake.At.Equal(noon()) {
		t.Errorf("the wake is %+v", wake)
	}
	if wake := waitdue.WakeAt(runA, parked(), noon()); !strings.HasPrefix(wake.Name, wakes.WaitDeadlinePrefix) {
		t.Errorf("the wake is %+v", wake)
	}
}

func TestOnlyALateRefusalIsDroppedForAQueuedDelivery(t *testing.T) {
	other := errors.New("the store is down")
	if waitdue.NotLate(fmt.Errorf("run a: %w", waitdue.ErrSettled)) != nil || !errors.Is(waitdue.NotLate(other), other) {
		t.Error("NotLate drops the wrong refusal")
	}
	if !waitdue.IsLate(waitdue.ErrExpired) || waitdue.IsLate(other) {
		t.Error("IsLate tells the wrong refusal")
	}
}

func TestAStepThatIsNotAWaitForStepClaimsNothing(t *testing.T) {
	key := wakes.StepKey{Run: runA, Path: "w", Attempt: 1}
	if err := waitdue.Claim(brokenClaims{}, key, &plan.Step{Kind: plan.KindWait}, earlyevent.Delivery{}); err != nil {
		t.Errorf("a wait step claimed: %v", err)
	}
}

func TestTheFirstArrivalWinsAndARetryOfItWinsAgain(t *testing.T) {
	held := memory.New()
	key := wakes.StepKey{Run: runA, Path: "w", Attempt: 1}
	d := earlyevent.Delivery{Event: paid, Payload: map[string]any{"n": 1}, Took: &store.Took{Path: "x", Attempt: 2}}
	for range 2 {
		if err := waitdue.Claim(held, key, waitStep(), d); err != nil {
			t.Fatalf("the arrival was refused: %v", err)
		}
	}
	other := d
	other.Payload = map[string]any{"n": 2}
	if err := waitdue.Claim(held, key, waitStep(), other); !errors.Is(err, waitdue.ErrSettled) {
		t.Errorf("a second arrival gave %v, want it refused as settled", err)
	}
}

func TestAnArrivalAfterTheDeadlineClaimedIsRefusedAsExpired(t *testing.T) {
	held := memory.New()
	key := wakes.StepKey{Run: runA, Path: "w", Attempt: 1}
	claimed := []string{runA, "w", "1"}
	if _, err := held.ClaimUnique(stepplan.WaitClaimTool, claimed, stepplan.WaitDeadlineHolder); err != nil {
		t.Fatal(err)
	}
	if err := waitdue.Claim(held, key, waitStep(), earlyevent.Delivery{Event: paid}); !errors.Is(err, waitdue.ErrExpired) {
		t.Errorf("the arrival gave %v, want it refused as expired", err)
	}
}

// failingSecond wins no claim and fails the second claim it is asked for.
type failingSecond struct{ asked int }

func (f *failingSecond) ClaimUnique(string, []string, string) (bool, error) {
	f.asked++
	if f.asked == 2 {
		return false, errors.New("the store is down")
	}
	return false, nil
}

func TestAClaimTheStoreCannotAnswerFailsTheArrival(t *testing.T) {
	key := wakes.StepKey{Run: runA, Path: "w", Attempt: 1}
	if err := waitdue.Claim(brokenClaims{}, key, waitStep(), earlyevent.Delivery{}); err == nil {
		t.Error("a broken first claim was not reported")
	}
	if err := waitdue.Claim(&failingSecond{}, key, waitStep(), earlyevent.Delivery{}); err == nil {
		t.Error("a broken second claim was not reported")
	}
}

// loaded is a run as the deadlines reach it, recording each step it expires.
type loaded struct {
	run     store.Run
	top     *plan.Plan
	saved   []store.StepResult
	expired []store.StepResult
	waiting bool
}

func (l *loaded) Record() *store.Run        { return &l.run }
func (l *loaded) Top() *plan.Plan           { return l.top }
func (l *loaded) Saved() []store.StepResult { return l.saved }

func (l *loaded) Expire(res store.StepResult, _ time.Time) (bool, error) {
	l.expired = append(l.expired, res)
	return l.waiting, nil
}

// runWith is run-a of a plan holding waitStep, with the given results saved.
func runWith(status string, saved ...store.StepResult) *loaded {
	return &loaded{
		run: store.Run{ID: runA, Status: status}, top: &plan.Plan{Steps: []plan.Step{*waitStep()}}, saved: saved,
	}
}

func TestAnEventForAStepNotEndedIsNotLate(t *testing.T) {
	cases := map[string]earlyevent.Delivery{
		"a broadcast": {Event: paid}, "a held event": {Event: paid, RunID: runA, Took: &store.Took{}},
		"a step not reached": {Event: paid, RunID: runA},
	}
	for name, d := range cases {
		if err := waitdue.Late(runWith(store.RunRunning), d); err != nil {
			t.Errorf("%s is late: %v", name, err)
		}
	}
	failed := parked()
	failed.Status = events.StatusFailed
	if err := waitdue.Late(runWith(store.RunRunning, failed), earlyevent.Delivery{Event: paid, RunID: runA}); err != nil {
		t.Errorf("an event for a step failed another way is late: %v", err)
	}
}

func TestAnEventForAStepThatEndedIsRefusedAsItEnded(t *testing.T) {
	expired := waitdue.Expired(waitStep(), parked(), noon())
	expired.Path = "w"
	settled := parked()
	settled.Status = events.StatusDone
	d := earlyevent.Delivery{Event: paid, RunID: runA}
	if err := waitdue.Late(runWith(store.RunRunning, expired), d); !errors.Is(err, waitdue.ErrExpired) {
		t.Errorf("an event for an expired step gave %v", err)
	}
	if err := waitdue.Late(runWith(store.RunRunning, settled), d); !errors.Is(err, waitdue.ErrSettled) {
		t.Errorf("an event for a settled step gave %v", err)
	}
}
