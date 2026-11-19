package checkback_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/checkback"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

var errDown = errors.New("the worker is down")

const (
	runOne     = "run_1"
	verifyPath = "verify"
)

type checker struct {
	got  wire.CheckResponse
	err  error
	seen *wire.CheckRequest
}

func (c checker) Check(_ context.Context, req wire.CheckRequest) (wire.CheckResponse, error) {
	*c.seen = req
	return c.got, c.err
}

// shop is the run every reminder here asks for.
func shopOwner() checkback.Owner { return checkback.Owner{Agent: "shop"} }

func now() time.Time { return time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC) }

func parked(awaiting string) store.StepResult {
	marker := map[string]any{"parked": true, "runId": runOne, "deadline": now().Add(time.Hour).Format(time.RFC3339)}
	return store.StepResult{Path: verifyPath, Status: events.StatusWaiting, Attempt: 1, Awaiting: awaiting, Output: marker}
}

func TestAC34AParkedStepKeepsItsFirstReminderAndItsWakeCarriesItsAttempt(t *testing.T) {
	marked := checkback.Mark(parked("ticket:verify#2"), shopOwner(), 5*time.Minute, now())
	at, ok := checkback.At(marked)
	if !ok || !at.Equal(now().Add(5*time.Minute)) {
		t.Fatalf("the first reminder: %v %v", at, ok)
	}
	found := checkback.Wakes(runOne, []store.StepResult{marked, parked("ticket:verify#1")}, time.Second)
	if len(found) != 1 || !found[0].At.Equal(at.Add(time.Second)) {
		t.Errorf("the wakes: %+v", found)
	}
	if due := checkback.Due([]store.StepResult{marked}, at); len(due) != 1 {
		t.Errorf("a reminder at its time is not due: %+v", due)
	}
	if !checkback.Earliest([]store.StepResult{marked, parked("x")}).Equal(at) {
		t.Error("the earliest reminder is not the step's")
	}
}

func TestAStepWithNoCheckBackOrNoDeadlineGetsNoReminder(t *testing.T) {
	for _, res := range []store.StepResult{
		checkback.Mark(parked("ticket:verify#1"), shopOwner(), 0, now()),
		checkback.Mark(store.StepResult{Status: events.StatusDone}, shopOwner(), time.Minute, now()),
		checkback.Mark(parked("ticket:verify#1"), shopOwner(), 2*time.Hour, now()),
	} {
		if _, ok := checkback.At(res); ok {
			t.Errorf("a reminder was kept: %+v", res)
		}
	}
}

func TestAC26AC28AFiredReminderAnswersAReadyJobAndArmsOneNextForOneNotReady(t *testing.T) {
	res := checkback.Mark(parked("ticket:verify#1"), shopOwner(), 5*time.Minute, now())
	answered := []any{}
	seen := wire.CheckRequest{}
	c := checkback.Checking{
		Worker: checker{got: wire.CheckResponse{Ready: true, Output: "ok"}, seen: &seen},
		Answer: func(_ tickets.Ref, payload any) (bool, error) {
			answered = append(answered, payload)
			return false, tickets.ErrAnswered
		},
		Now:  func() time.Time { return now().Add(5 * time.Minute) },
		Mint: func(ref tickets.Ref) string { return "https://door.example/tickets/" + ref.Path },
	}
	next, err := c.Fire(context.Background(), checkback.Reminder{Agent: "a", Result: res, Every: 5 * time.Minute})
	at, _ := checkback.At(next)
	if err != nil || len(answered) != 1 || !at.Equal(now().Add(10*time.Minute)) || seen.Ticket.URL == "" {
		t.Errorf("fired: %v %v next %v ticket %+v", err, answered, at, seen.Ticket)
	}
	c.Worker, c.Mint = checker{err: errDown, seen: &seen}, nil
	_, err = c.Fire(context.Background(), checkback.Reminder{Result: res, Every: time.Minute})
	if !errors.Is(err, errDown) {
		t.Errorf("a check that failed: %v", err)
	}
}
