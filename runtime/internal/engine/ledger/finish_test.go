package ledger_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func euros(amount float64) *plan.Envelope {
	return &plan.Envelope{Money: &plan.Money{Amount: amount, Currency: "EUR"}}
}

func parkBudget(run, month, most *plan.Envelope) *plan.Budget {
	return &plan.Budget{Run: run, Month: month, Park: &plan.Park{Most: most}}
}

// @obligation AC-63
func TestAC63AFinishIsHeldAgainstTheMostOfTheRunAndOfTheMonth(t *testing.T) {
	spent := func(run, month float64) map[string]*events.Cost {
		return map[string]*events.Cost{
			ledger.EnvelopeRun: costing(run, "EUR"), ledger.EnvelopeMonth: costing(month, "EUR"),
		}
	}
	cases := map[string]struct {
		budget *plan.Budget
		spent  map[string]*events.Cost
		said   string
	}{
		"room in both":         {parkBudget(euros(2), euros(5), euros(10)), spent(2, 5), ""},
		"no month limit":       {parkBudget(euros(2), nil, euros(10)), spent(2, 50), ""},
		"a month above most":   {parkBudget(euros(2), euros(50), euros(10)), spent(2, 40), ""},
		"too little in run":    {parkBudget(euros(2), nil, euros(10)), spent(9.5, 0), "step judge could cost up to"},
		"nothing left in run":  {parkBudget(euros(2), nil, euros(10)), spent(10, 0), "nothing is left for step judge"},
		"too little in month":  {parkBudget(nil, euros(5), euros(10)), spent(0, 9.5), "the agent's month"},
		"a most with no money": {parkBudget(euros(2), nil, &plan.Envelope{Tokens: 90}), spent(2, 0), "nothing is left"},
	}
	for name, tc := range cases {
		err := ledger.Finishes(tc.budget, "judge", tc.spent, costing(1, "EUR"))
		if tc.said == "" && err != nil {
			t.Errorf("%s: refused with %v", name, err)
		}
		if tc.said != "" && (!errors.Is(err, ledger.ErrFinish) || !strings.Contains(err.Error(), tc.said)) {
			t.Errorf("%s: %v, want a refusal with %q", name, err, tc.said)
		}
	}
}

// @obligation AC-61
func TestAC61AtMostLiftsALimitAndNeverLowersOrChangesTheOneOnRecord(t *testing.T) {
	budget := parkBudget(&plan.Envelope{Tokens: 100}, &plan.Envelope{Tokens: 900}, &plan.Envelope{Tokens: 500})
	lifted := ledger.AtMost(budget)
	if lifted.Run.Tokens != 500 || lifted.Month.Tokens != 900 || budget.Run.Tokens != 100 {
		t.Errorf("lifted to %d and %d with %d on record", lifted.Run.Tokens, lifted.Month.Tokens, budget.Run.Tokens)
	}
	plain := &plan.Budget{Run: euros(2)}
	if ledger.AtMost(plain) != plain || ledger.AtMost(nil) != nil {
		t.Error("a budget that never parks is changed")
	}
}
