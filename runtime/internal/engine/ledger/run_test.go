package ledger_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func timed(most time.Duration) *plan.Budget {
	return &plan.Budget{Run: &plan.Envelope{Time: plan.Duration{Value: most}}}
}

func TestARunLedgerEnforcesItsRunEnvelopeAndTheMonthOnlyWhenThereIsOne(t *testing.T) {
	if ledger.RunLimits(nil) != nil {
		t.Fatal("no budget gave run limits")
	}
	budget := &plan.Budget{Run: envelope(1, 0)}
	if limits := ledger.RunLimits(budget); len(limits) != 1 || limits[0].Name != ledger.EnvelopeRun {
		t.Fatalf("the run limits are %+v", limits)
	}
	if l := ledger.ForRun(nil, budget); l.Reserve("a", "s", money(2), nil) == nil {
		t.Fatal("a run ledger let a call past its run envelope")
	}
	if l := ledger.ForRun(&ledger.Spend{}, nil); l == nil || l.Open() != 0 {
		t.Fatal("a run with a month and no budget has no ledger")
	}
}

func TestTheMonthSentenceSaysWhatTheAgentReachedBeforeAnyStep(t *testing.T) {
	used := ledger.MonthSentence("refund", &ledger.Refusal{Used: "taken 3 of its 3 steps"})
	if !strings.HasSuffix(used, "the agent has taken 3 of its 3 steps") {
		t.Fatalf("the steps sentence is %q", used)
	}
	spent := ledger.MonthSentence("refund", &ledger.Refusal{Limit: envelope(1, 0), Total: money(1)})
	if !strings.Contains(spent, "of refund refuses the run") || !strings.Contains(spent, "spent 1 EUR of its 1 EUR") {
		t.Fatalf("the money sentence is %q", spent)
	}
}

func TestATimeBudgetRefusesACallOncePassedAndCutsALongCallShort(t *testing.T) {
	if ledger.TimeRefused(nil, time.Hour) != nil {
		t.Fatal("no budget refused a call")
	}
	if refusal := ledger.TimeRefused(timed(time.Minute), 2*time.Minute); refusal == nil ||
		refusal.Field != ledger.FieldTime {
		t.Fatalf("a passed time budget gave %+v", refusal)
	}
	if got := ledger.CallLimit(time.Minute, nil, 0); got != time.Minute {
		t.Fatalf("no budget cut the call to %s", got)
	}
	if got := ledger.CallLimit(time.Minute, timed(time.Hour), 59*time.Minute+30*time.Second); got != 30*time.Second {
		t.Fatalf("a budget with half a minute left gave %s", got)
	}
	if got := ledger.CallLimit(0, timed(time.Hour), 0); got != time.Hour {
		t.Fatalf("a call with no limit of its own gave %s", got)
	}
	if got := ledger.CallLimit(time.Minute, timed(time.Hour), 0); got != time.Minute {
		t.Fatalf("a call sooner than the budget gave %s", got)
	}
	if got := ledger.CallLimit(time.Minute, timed(time.Hour), 2*time.Hour); got != time.Nanosecond {
		t.Fatalf("a passed budget gave %s", got)
	}
}

func TestOrNoneGivesAZeroCostForNone(t *testing.T) {
	if cost := ledger.OrNone(nil); cost == nil || cost.Money != nil {
		t.Fatalf("none gave %+v", cost)
	}
	if cost := money(1); ledger.OrNone(cost) != cost {
		t.Fatal("a cost was not kept")
	}
}

func TestARaiseMustBeAboveTheSpendAndAtMostTheHighestAllowed(t *testing.T) {
	limit, most := envelope(1, 0), envelope(5, 0)
	for _, raise := range []float64{0.5, 6} {
		if _, _, _, err := ledger.Raise(limit, "", money(0.5), most, raise); !errors.Is(err, ledger.ErrRaise) {
			t.Errorf("a raise to %v gave %v", raise, err)
		}
	}
	field, old, raised, err := ledger.Raise(limit, "", money(0.5), most, 3)
	if err != nil || field != ledger.FieldMoney || old != 1 || raised.Money.Amount != 3 {
		t.Fatalf("a raise to 3 gave %s %v %+v %v", field, old, raised, err)
	}
}

func TestTheParkedStepIsTheOneWaitingAtItsBudgetAndARaiseIsKept(t *testing.T) {
	saved := map[string]store.StepResult{
		"a": {Status: events.StatusWaiting},
		"b": {Status: events.StatusWaiting, Parked: ledger.EnvelopeRun},
	}
	if path, found := ledger.ParkedStep(saved); !found || path != "b" {
		t.Fatalf("the parked step is %q, %v", path, found)
	}
	if _, found := ledger.ParkedStep(map[string]store.StepResult{"a": saved["a"]}); found {
		t.Fatal("a step waiting on no budget was found parked")
	}
	kept := ledger.Keep(nil, ledger.EnvelopeRun, envelope(2, 0))
	kept = ledger.Keep(kept, ledger.EnvelopeMonth, envelope(3, 0))
	if len(kept) != 2 || kept[ledger.EnvelopeRun].Money.Amount != 2 {
		t.Fatalf("the raises kept are %+v", kept)
	}
}

func TestReachedSaysTokensWhenTheMoneyIsLeftAndNothingBeforeEither(t *testing.T) {
	if got := ledger.Reached(envelope(1, 10), &events.Cost{TokensIn: 10}); got != "used 10 of its 10 token budget" {
		t.Fatalf("the tokens sentence is %q", got)
	}
	if got := ledger.Reached(envelope(1, 10), &events.Cost{TokensIn: 1}); got != "" {
		t.Fatalf("an unreached envelope says %q", got)
	}
}

func TestACallThisLedgerNeverHeldIsSettledInTheMonthAlone(t *testing.T) {
	m := &month{allowed: 1}
	l := ledger.New(m, runOf(10))
	l.Settle("earlier", money(1), false)
	if len(m.settled) != 1 || m.settled[0] != "earlier" || l.Open() != 0 {
		t.Fatalf("the month settled %v, open %d", m.settled, l.Open())
	}
	if l.Reserve("c", "s", money(1), nil) != nil {
		t.Fatal("the call was refused")
	}
	l.Settle("c", nil, false)
	if len(m.settled) != 2 || l.Open() != 0 {
		t.Fatalf("a released call settled %v, open %d", m.settled, l.Open())
	}
}
