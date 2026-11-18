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
	if due := slowtool.Due(saved, nil, parkedAt().Add(time.Hour-time.Second)); len(due) != 0 {
		t.Errorf("before the deadline %+v is due", due)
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
	if len(found) != 1 || !found[0].At.Equal(parkedAt()) || !strings.HasPrefix(found[0].Name, "deadline-") {
		t.Errorf("got %+v", found)
	}
	if _, ok := slowtool.DeadlineOf(saved[2]); ok {
		t.Error("a marker with no readable deadline gave one")
	}
}

func TestPassedHoldsOnlyForASetDeadlineThatHasCome(t *testing.T) {
	if slowtool.Passed(store.Run{}, parkedAt()) || slowtool.Passed(store.Run{Deadline: parkedAt()}, parkedAt().Add(-1)) ||
		!slowtool.Passed(store.Run{Deadline: parkedAt()}, parkedAt()) {
		t.Error("Passed is wrong")
	}
}
