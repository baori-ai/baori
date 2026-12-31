package atbudget_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/atbudget"
	"github.com/baori-ai/baori/runtime/internal/engine/finishing"
	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	ask    = "ask"
	next   = "next"
	person = "dana"
)

var errDown = errors.New("the store is down")

// held is a run in hand that keeps what it is told.
type held struct {
	run     store.Run
	top     *plan.Plan
	saved   map[string]store.StepResult
	told    []events.Event
	at      []string
	stopped string
	failure error
}

func (h *held) Record() *store.Run { return &h.run }
func (h *held) Top() *plan.Plan    { return h.top }
func (h *held) Result(path string) (store.StepResult, bool) {
	res, ok := h.saved[path]
	return res, ok
}
func (h *held) Save(path string, res store.StepResult) { h.saved[path] = res }
func (h *held) SetStatus(status string)                { h.run.Status = status }
func (h *held) Failed() error                          { return h.failure }
func (h *held) Spent() *events.Cost                    { return euros(2) }
func (h *held) Ref(path string) *events.StepRef        { return &events.StepRef{ID: path, Path: path} }

func (h *held) Tell(path string, event events.Event) {
	h.told, h.at = append(h.told, event), append(h.at, path)
}
func (h *held) StopAt(_, sentence string) { h.stopped = sentence }
func (h *held) names() (names []string) {
	for _, event := range h.told {
		names = append(names, event.Name)
	}
	return names
}

// months is a spend store that knows one total, or none.
type months struct {
	store.Spend
	total float64
	err   error
}

func (m months) Month(string, string) (store.MonthTotal, error) {
	return store.MonthTotal{Cost: euros(m.total)}, m.err
}

func euros(amount float64) *events.Cost {
	return &events.Cost{Money: &plan.Money{Amount: amount, Currency: "EUR"}}
}

func limit(amount float64) *plan.Envelope {
	return &plan.Envelope{Money: &plan.Money{Amount: amount, Currency: "EUR"}}
}

func parkedAt(envelope string, worst float64) (*held, atbudget.Run) {
	h := &held{
		run: store.Run{ID: "run_1", Status: store.RunWaiting, Reason: store.ReasonBudget, ParkedAt: time.Unix(0, 0)},
		top: &plan.Plan{Agent: "desk", Budget: &plan.Budget{
			Run: limit(3), Month: limit(9), Park: &plan.Park{Most: limit(10)},
		}},
		saved: map[string]store.StepResult{ask: {
			Status: events.StatusWaiting, Parked: envelope, ParkedField: ledger.FieldMoney, ParkedWorst: euros(worst),
			Cost: euros(1),
		}},
	}
	h.top.Budget.Park.Wait.Value, h.top.Budget.Park.Wait.Text = time.Hour, "1h"
	now := func() time.Time { return time.Unix(0, 0).Add(time.Hour) }
	return h, atbudget.Run{Held: h, Stated: h.top.Budget, Spend: months{total: 4}, Now: now}
}

func TestARaiseIsKeptAndSetsTheParkedStepToRunAgainWithItsCost(t *testing.T) {
	for _, envelope := range []string{ledger.EnvelopeRun, ledger.EnvelopeMonth} {
		h, run := parkedAt(envelope, 1)
		goesOn, err := run.Answer(h.saved, ledger.Answer{Raise: 5, By: person})
		if !goesOn || err != nil || h.run.Raised[envelope].Money.Amount != 5 {
			t.Fatalf("%s: got %v, %v with %v", envelope, goesOn, err, h.run.Raised)
		}
		if res := h.saved[ask]; res.Status != store.StepRunning || !res.Resumed || res.Cost.Money.Amount != 1 {
			t.Errorf("%s: the parked step is %+v", envelope, res)
		}
	}
}

func TestARaisedRunIsParkedNoLongerAndSaysWhoRaisedIt(t *testing.T) {
	h, run := parkedAt(ledger.EnvelopeRun, 1)
	if _, err := run.Answer(h.saved, ledger.Answer{Raise: 5, By: person}); err != nil {
		t.Fatal(err)
	}
	if h.run.Status != store.RunRunning || h.run.Reason != "" || !h.run.ParkedAt.IsZero() {
		t.Errorf("the run is %+v", h.run)
	}
	if !slices.Equal(h.names(), []string{events.NameBudgetRaised}) || h.told[0].By != person || h.at[0] != ask {
		t.Errorf("told %+v at %v", h.told, h.at)
	}
}

func TestARaiseToWhatIsSpentIsRefused(t *testing.T) {
	for envelope, spent := range map[string]float64{ledger.EnvelopeRun: 2, ledger.EnvelopeMonth: 4} {
		h, run := parkedAt(envelope, 1)
		goesOn, err := run.Answer(h.saved, ledger.Answer{Raise: spent, By: person})
		if goesOn || !errors.Is(err, ledger.ErrRaise) || len(h.told) > 0 {
			t.Errorf("%s: got %v, %v, told %v", envelope, goesOn, err, h.told)
		}
	}
}

// With the month unread nobody can say whether an answer fits it, so the answer is refused with its reason, the run
// stays parked and the same answer works once the month reads again.
//
// @obligation AC-63
func TestAC63AnAnswerIsRefusedWhileTheMonthCannotBeRead(t *testing.T) {
	for want, answer := range map[error]ledger.Answer{
		ledger.ErrRaise: {Raise: 9.5, By: person}, ledger.ErrFinish: {Finish: true, By: person},
	} {
		h, run := parkedAt(ledger.EnvelopeMonth, 1)
		run.Spend = months{total: 4, err: errDown}
		if _, err := run.Answer(h.saved, answer); !errors.Is(err, want) || !errors.Is(err, errDown) {
			t.Fatalf("AC-63 got %v, want %v", err, want)
		}
		if h.run.Status != store.RunWaiting || h.run.Finish != nil || len(h.told) > 0 {
			t.Fatalf("AC-63 the refused answer left %+v and told %v, want the run still parked", h.run, h.told)
		}
		run.Spend = months{total: 4}
		if goesOn, err := run.Answer(h.saved, answer); !goesOn || err != nil {
			t.Fatalf("AC-63 with the month read the answer gave %v, %v", goesOn, err)
		}
	}
}

func TestARaiseOfTheRunsOwnLimitNeedsNoMonth(t *testing.T) {
	h, run := parkedAt(ledger.EnvelopeRun, 1)
	run.Spend = months{err: errDown}
	if goesOn, err := run.Answer(h.saved, ledger.Answer{Raise: 5, By: person}); !goesOn || err != nil {
		t.Fatalf("got %v, %v", goesOn, err)
	}
}

func TestTheFirstAnswerWinsAndALaterOneIsToldTheRunMovedOn(t *testing.T) {
	h, run := parkedAt(ledger.EnvelopeRun, 1)
	if goesOn, err := run.Answer(h.saved, ledger.Answer{Stop: true, By: person}); goesOn || err != nil {
		t.Fatalf("got %v, %v", goesOn, err)
	}
	if h.stopped != "dana stopped the run at its budget" || !slices.Equal(h.names(), []string{events.NameBudgetStopped}) {
		t.Errorf("stopped with %q, told %v", h.stopped, h.names())
	}
	h.run.Status = store.RunStopped
	if _, err := run.Answer(h.saved, ledger.Answer{Raise: 5}); !errors.Is(err, atbudget.ErrMovedOn) {
		t.Errorf("a later answer got %v", err)
	}
}

func TestAStepThatCannotFitTheMostIsNotLetFinish(t *testing.T) {
	h, run := parkedAt(ledger.EnvelopeRun, 100)
	_, err := run.Answer(h.saved, ledger.Answer{Finish: true, By: person})
	if !errors.Is(err, ledger.ErrFinish) || h.run.Finish != nil {
		t.Fatalf("got %v with the promise %+v", err, h.run.Finish)
	}
}

func TestAFinishKeptBeforeTheGuardDiedSetsTheStepToRunAgain(t *testing.T) {
	h, run := parkedAt(ledger.EnvelopeRun, 1)
	h.failure = errDown
	_, err := run.Answer(h.saved, ledger.Answer{Finish: true, By: person})
	if !errors.Is(err, errDown) || len(h.told) > 0 {
		t.Fatalf("a status that could not be written gave %v, told %v", err, h.told)
	}
	run.Rerun(h.saved)
	if h.saved[ask].Status != store.StepRunning {
		t.Fatalf("the step is %+v", h.saved[ask])
	}
	if !run.HeldBack() || !run.Pending(ask) || run.Say(finishing.Seen{Path: next}) != finishing.Waits {
		t.Error("a step beside the one that finishes is not held back")
	}
}

func TestARunEndsAfterTheOneStepAPersonLetFinish(t *testing.T) {
	h, run := parkedAt(ledger.EnvelopeRun, 1)
	if goesOn, err := run.Answer(h.saved, ledger.Answer{Finish: true, By: person}); !goesOn || err != nil {
		t.Fatalf("got %v, %v", goesOn, err)
	}
	h.saved[ask] = store.StepResult{Status: events.StatusDone}
	if run.Say(finishing.Seen{Path: next}) != finishing.Stops || run.Pending(ask) {
		t.Error("a step after the one that finished may start")
	}
	step, sentence := run.End()
	if step.Path != ask || !strings.Contains(sentence, "dana let step ask finish") {
		t.Errorf("ended at %v: %q", step, sentence)
	}
	told := []string{events.NameBudgetFinishAllowed, events.NameBudgetStopped}
	if h.run.Reason != store.ReasonFinished || !slices.Equal(h.names(), told) || h.at[1] != "" {
		t.Errorf("ended for %q, told %v at %v", h.run.Reason, h.names(), h.at)
	}
}

func TestARunNobodyLetFinishRunsEveryStepAndRerunsNone(t *testing.T) {
	h, run := parkedAt(ledger.EnvelopeRun, 1)
	run.Rerun(h.saved)
	held := run.HeldBack() || run.Pending(ask) || run.Say(finishing.Seen{Path: next}) != finishing.Goes
	if held || h.saved[ask].Parked == "" {
		t.Errorf("the run is held with no finish: %+v", h.saved[ask])
	}
}

// A hold took the run off its park, or the guard died after it saved a raise: the parked step asks its budget again.
//
// @obligation AC-31
func TestAC31AStepLeftParkedByARunThatGoesOnRunsAgain(t *testing.T) {
	h, run := parkedAt(ledger.EnvelopeRun, 1)
	h.run.Reason = ""
	run.Rerun(h.saved)
	if res := h.saved[ask]; res.Status != store.StepRunning || !res.Resumed || res.Cost.Money.Amount != 1 {
		t.Errorf("the parked step is %+v", res)
	}
}

func TestARunNobodyRaisedInTimeIsStoppedByTheBudget(t *testing.T) {
	h, run := parkedAt(ledger.EnvelopeRun, 1)
	h.run.ParkedAt = h.run.ParkedAt.Add(time.Second)
	if err := run.StopIfDue(h.saved); err != nil || h.stopped != "" {
		t.Fatalf("stopped early with %q, %v", h.stopped, err)
	}
	h.run.ParkedAt = h.run.ParkedAt.Add(-time.Second)
	if err := run.StopIfDue(h.saved); err != nil ||
		h.stopped != "nobody raised the budget within 1h, so the budget stopped the run" {
		t.Errorf("stopped with %q, %v", h.stopped, err)
	}
}
