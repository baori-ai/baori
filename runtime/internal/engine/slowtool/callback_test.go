package slowtool_test

import (
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

const draftPlan = `{"plan":1,"agent":"a","version":"1.0.0","steps":[{"id":"draft","kind":"ai","model":"m",` +
	`"output":{"type":"object"}},{"id":"verify","kind":"tool","tool":"v","access":"read","slow":true,"deadline":"1h",` +
	`"output":{"type":"object"}}]}`

func waitingRun(t *testing.T) *memory.Store {
	t.Helper()
	held := memory.New()
	if err := held.CreateRun(store.Run{ID: runOne, Status: store.RunWaiting, Plan: []byte(draftPlan)}); err != nil {
		t.Fatal(err)
	}
	return held
}

func TestAModelCallbackAnswersItsAIStepAndATicketNeverDoes(t *testing.T) {
	a := answering(waitingRun(t))
	ref := tickets.Ref{RunID: runOne, Path: "draft", Attempt: 1}
	if _, err := a.Answer(ref, "text"); !errors.Is(err, tickets.ErrGone) {
		t.Fatalf("a ticket answer to an AI step gave %v", err)
	}
	if first, err := a.Callback(ref, "text"); !first || err != nil {
		t.Fatalf("the callback gave %v, %v", first, err)
	}
}

func TestAnAnswerToARunThatIsGoneIsToldSo(t *testing.T) {
	ref := tickets.Ref{RunID: "run_none", Path: verifyPath, Attempt: 1}
	if _, err := answering(memory.New()).Answer(ref, map[string]any{}); !errors.Is(err, tickets.ErrGone) {
		t.Fatalf("an answer to no run gave %v", err)
	}
}

func TestAWholeAnswerTheSchemaRefusesNamesTheRoot(t *testing.T) {
	ref := tickets.Ref{RunID: runOne, Path: verifyPath, Attempt: 1}
	var refused *tickets.Refused
	if _, err := answering(waitingRun(t)).Answer(ref, "not an object"); !errors.As(err, &refused) ||
		refused.Fields[0] != "/" {
		t.Fatalf("an answer of the wrong type gave %v", err)
	}
}

// unseen reads no kept answer, so the save finds the first answer another sender kept in between.
type unseen struct{ *memory.Store }

func (unseen) TicketAnswers(string) ([]store.TicketAnswer, error) { return nil, nil }

func TestAnAnswerThatLosesTheSaveToAnotherIsToldTheFirstWon(t *testing.T) {
	held := waitingRun(t)
	ref := tickets.Ref{RunID: runOne, Path: verifyPath, Attempt: 1}
	if _, err := answering(held).Answer(ref, map[string]any{"ok": true}); err != nil {
		t.Fatal(err)
	}
	if first, err := answering(unseen{held}).Answer(ref, map[string]any{"ok": false}); first ||
		!errors.Is(err, tickets.ErrAnswered) {
		t.Fatalf("the losing answer gave %v, %v", first, err)
	}
}

func TestAHeldEarlyEventIsRedeliveredAsAnEventGivenAgain(t *testing.T) {
	held := waitingRun(t)
	paid := earlyevent.Early{RunID: runOne, Event: "paid", Source: "stripe", At: now()}
	if _, err := earlyevent.Hold(held, paid); err != nil {
		t.Fatal(err)
	}
	var given []earlyevent.Delivery
	a := answering(held)
	a.Early = func(d earlyevent.Delivery) (earlyevent.Delivered, error) {
		given = append(given, d)
		return earlyevent.Delivered{Taken: 1}, nil
	}
	if err := a.Redeliver(runOne); err != nil || len(given) != 1 || given[0].Took == nil || given[0].Event != "paid" {
		t.Fatalf("redelivered %+v, %v", given, err)
	}
}

func TestATicketWithNoAttemptInItsEventExpiresOnTheStepsAttempt(t *testing.T) {
	res := waitingOn(verifyPath, 3, parkedAt())
	res.Awaiting = "ticket:" + verifyPath
	kept := []store.TicketAnswer{{RunID: runOne, Path: verifyPath, Attempt: 3}}
	if due := slowtool.Due([]store.StepResult{res}, kept, parkedAt().Add(time.Hour)); len(due) != 0 {
		t.Fatalf("a kept answer of the step's attempt did not win: %+v", due)
	}
}

func TestExpiredByIsEmptyForAnErrorThatNamesNoDeadline(t *testing.T) {
	if got := slowtool.ExpiredBy(store.StepResult{Expired: true, Error: "ticket_expired"}); got != "" {
		t.Fatalf("got %q", got)
	}
}

type waitingRuns struct {
	runs []store.Run
	err  error
}

func (w waitingRuns) Runs(string) ([]store.Run, error) { return w.runs, w.err }

var errSweep = errors.New("the sweep could not")

func TestTheSweepGivesABudgetParkToBudgetAndADueRunToExpireJoiningWhatFailed(t *testing.T) {
	runs := waitingRuns{runs: []store.Run{
		{ID: "budget", Reason: store.ReasonBudget}, {ID: "due"}, {ID: "later", Deadline: parkedAt().Add(time.Hour)},
	}}
	var budgeted, expired []string
	err := slowtool.SweepWaiting(runs, parkedAt(), true,
		func(runID string) error { budgeted = append(budgeted, runID); return nil },
		func(runID string) error { expired = append(expired, runID); return errSweep })
	if !errors.Is(err, errSweep) || len(budgeted) != 1 || len(expired) != 1 || expired[0] != "due" {
		t.Fatalf("budgeted %v, expired %v, err %v", budgeted, expired, err)
	}
	if err := slowtool.SweepWaiting(waitingRuns{err: errSweep}, parkedAt(), false, nil, nil); !errors.Is(err, errSweep) {
		t.Fatalf("an unreadable list gave %v", err)
	}
}
