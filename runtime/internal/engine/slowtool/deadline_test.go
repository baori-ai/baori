package slowtool_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// parkedAt is when the tickets of these tests close.
func parkedAt() time.Time {
	return time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
}

func waitingOn(path string, attempt int, deadline time.Time) store.StepResult {
	return store.StepResult{
		Path: path, Status: events.StatusWaiting, Attempt: attempt, Awaiting: slowtool.Event(path, attempt),
		Output: slowtool.Marker("run_1", path, deadline), Untrusted: true,
	}
}

func TestAC12TheEarliestOfTwoTicketsIsTheRunDeadlineAndOnlyItIsDue(t *testing.T) {
	early, late := waitingOn(verifyPath, 1, parkedAt().Add(time.Hour)), waitingOn("check", 1, parkedAt().Add(5*time.Hour))
	approval := store.StepResult{Path: "ask", Status: events.StatusWaiting, Awaiting: "approval:apr_1"}
	saved := []store.StepResult{late, approval, early}
	if got := slowtool.Earliest(saved); !got.Equal(parkedAt().Add(time.Hour)) {
		t.Errorf("got the earliest deadline %v", got)
	}
	if got := slowtool.Earliest([]store.StepResult{approval}); !got.IsZero() {
		t.Errorf("a run waiting on no ticket got the deadline %v", got)
	}
	if due := slowtool.Due(saved, nil, parkedAt().Add(time.Hour+slowtool.Grace-time.Second)); len(due) != 0 {
		t.Errorf("inside the grace %+v is due", due)
	}
	due := slowtool.Due(saved, nil, parkedAt().Add(3*time.Hour))
	if len(due) != 1 || due[0].Path != verifyPath {
		t.Errorf("got %+v due, want only the earlier ticket", due)
	}
}

func TestAC13AKeptAnswerOfTheAttemptWinsOverItsPassedDeadline(t *testing.T) {
	saved := []store.StepResult{waitingOn(verifyPath, 2, parkedAt())}
	older := []store.TicketAnswer{{RunID: "run_1", Path: verifyPath, Attempt: 1}}
	if due := slowtool.Due(saved, older, parkedAt().Add(time.Minute)); len(due) != 1 {
		t.Errorf("an answer of an earlier attempt kept the step from expiring: %+v", due)
	}
	kept := slices.Concat(older, []store.TicketAnswer{{RunID: "run_1", Path: verifyPath, Attempt: 2}})
	if due := slowtool.Due(saved, kept, parkedAt().Add(time.Minute)); len(due) != 0 {
		t.Errorf("a kept answer did not win: %+v", due)
	}
}

func TestAC19AnExpiredStepFailsWithTheCodeItsDeadlineAndNoMarker(t *testing.T) {
	step := &plan.Step{ID: verifyPath, Deadline: plan.Duration{Value: 2 * time.Hour, Text: "2h"}}
	expired := slowtool.Expire(step, waitingOn(verifyPath, 1, parkedAt()))
	want := "ticket_expired: no answer within 2h, by 2026-11-18T09:00:00Z"
	if expired.Status != events.StatusFailed || !expired.Expired || expired.Error != want || expired.Attempt != 1 ||
		expired.Awaiting != "" || expired.Output != nil {
		t.Errorf("got %+v", expired)
	}
	if by := slowtool.ExpiredBy(expired); by != "2026-11-18T09:00:00Z" {
		t.Errorf("the expired step was due by %q", by)
	}
	if by := slowtool.ExpiredBy(waitingOn(verifyPath, 1, parkedAt())); by != "" {
		t.Errorf("a waiting step was due by %q", by)
	}
	if got := slowtool.Expire(nil, waitingOn(verifyPath, 1, parkedAt())).Error; !strings.Contains(got, "within 1h,") {
		t.Errorf("a step with no deadline named %q", got)
	}
}

func TestAC10EachTicketWaitGivesAOneTimeSweepWakeAtItsDeadline(t *testing.T) {
	saved := []store.StepResult{
		waitingOn(verifyPath, 1, parkedAt()),
		{Path: "done", Status: events.StatusDone},
		{Path: "odd", Status: events.StatusWaiting, Awaiting: "ticket:odd#1", Output: map[string]any{"deadline": 1}},
	}
	found := slowtool.TicketWakes("run_1", saved)
	if len(found) != 1 || !found[0].At.Equal(parkedAt().Add(slowtool.Grace)) ||
		!strings.HasPrefix(found[0].Name, "deadline-") {
		t.Errorf("got %+v", found)
	}
	if _, ok := slowtool.DeadlineOf(saved[2]); ok {
		t.Error("a marker with no readable deadline gave one")
	}
}

func TestPassedHoldsOnlyForASetDeadlinePassedByTheGrace(t *testing.T) {
	graced := parkedAt().Add(slowtool.Grace)
	if slowtool.Passed(store.Run{}, graced) || slowtool.Passed(store.Run{Deadline: parkedAt()}, graced.Add(-1)) ||
		!slowtool.Passed(store.Run{Deadline: parkedAt()}, graced) {
		t.Error("Passed is wrong")
	}
}

func TestTheFirstSweepIsFirstOnceUntilASweepAsksAgain(t *testing.T) {
	sweeps := &slowtool.Sweeps{}
	if !sweeps.First() || sweeps.First() {
		t.Fatal("only the first sweep is first")
	}
	sweeps.Again()
	if !sweeps.First() {
		t.Fatal("a sweep asked again is first")
	}
}

func TestAC18AC28TheSweepTakesARunPastItsDeadlineOrWithNoneOnItsFirstSweepButNotOneAtItsBudget(t *testing.T) {
	now := parkedAt()
	cases := []struct {
		name  string
		run   store.Run
		first bool
		want  bool
	}{
		{"past its deadline by the grace", store.Run{Deadline: now.Add(-slowtool.Grace)}, false, true},
		{"inside the grace", store.Run{Deadline: now}, false, false},
		{"no deadline on the first sweep", store.Run{}, true, true},
		{"no deadline on a later sweep", store.Run{}, false, false},
		{"parked at its budget", store.Run{Deadline: now, Reason: store.ReasonBudget}, true, false},
	}
	for _, each := range cases {
		if got := slowtool.DueRun(each.run, now, each.first); got != each.want {
			t.Errorf("%s: got %v", each.name, got)
		}
	}
}

func TestAC15OnlyAnExpiredSlowStepWithTriesLeftIsRetriedAndOnlyItGivesTheRunCode(t *testing.T) {
	slow := &plan.Step{Slow: true}
	expired := store.StepResult{Status: events.StatusFailed, Attempt: 1, Expired: true}
	quick := &plan.Step{}
	if !slowtool.Retries(slow, expired, 2) || slowtool.Retries(slow, expired, 1) || slowtool.Retries(quick, expired, 2) {
		t.Fatal("only a slow step that expired with tries left is retried")
	}
	if slowtool.RunCode(expired) != slowtool.CodeExpired || slowtool.RunCode(store.StepResult{}) != "" {
		t.Fatal("only an expired step gives the run code ticket_expired")
	}
	failed := slowtool.Expire(slow, waitingOn("check", 1, parkedAt()))
	group := store.StepResult{Status: events.StatusFailed, Error: failed.Error}
	if slowtool.RunCode(group) != slowtool.CodeExpired {
		t.Fatal("a group failed by an expired step gives the run code ticket_expired")
	}
}

// AC-30: a released run's ticket deadline continues from the time it had left; a step that waits on no ticket is left.
func TestAC30FR23AReleasedTicketDeadlineMovesOnByTheTimeHeld(t *testing.T) {
	waiting := waitingOn(verifyPath, 1, parkedAt())
	moved, waits := slowtool.Shifted(waiting, time.Hour)
	if got, ok := slowtool.DeadlineOf(moved); !waits || !ok || !got.Equal(parkedAt().Add(time.Hour)) {
		t.Errorf("the ticket deadline moved to %v (%v)", got, waits)
	}
	if kept, _ := slowtool.DeadlineOf(waiting); !kept.Equal(parkedAt()) {
		t.Errorf("the saved step was changed in place to %v", kept)
	}
	approval := store.StepResult{Path: "ask", Status: events.StatusWaiting, Awaiting: "approval:apr_1"}
	if same, waits := slowtool.Shifted(approval, time.Hour); waits || same.Awaiting != approval.Awaiting {
		t.Errorf("a step waiting on no ticket was moved: %+v", same)
	}
}
