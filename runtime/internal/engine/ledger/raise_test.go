package ledger_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func envelope(amount float64, tokens int) *plan.Envelope {
	return &plan.Envelope{Money: &plan.Money{Amount: amount, Currency: eur}, Tokens: tokens}
}

func TestARaiseNamesTheFieldTheRunReached(t *testing.T) {
	spent := &events.Cost{Money: &plan.Money{Amount: 0.5, Currency: eur}, TokensIn: 4}
	cases := []struct {
		limit         *plan.Envelope
		reached       string
		spent         *events.Cost
		most          *plan.Envelope
		field         string
		old, used, up float64
	}{
		{envelope(1, 10), "", spent, envelope(5, 50), ledger.FieldMoney, 1, 0.5, 5},
		{envelope(1, 10), ledger.FieldTokens, spent, envelope(5, 50), ledger.FieldTokens, 10, 4, 50},
		{envelope(1, 10), "", nil, nil, ledger.FieldMoney, 1, 0, 0},
		{&plan.Envelope{Tokens: 3}, "", nil, nil, ledger.FieldTokens, 3, 0, 0},
	}
	for _, c := range cases {
		field, old, used, up := ledger.FieldOf(c.limit, c.reached, c.spent, c.most)
		if field != c.field || old != c.old || used != c.used || up != c.up {
			t.Errorf("got %s %v %v %v, want %s %v %v %v", field, old, used, up, c.field, c.old, c.used, c.up)
		}
	}
}

func TestARaiseLaysTheNewLimitOverTheBudget(t *testing.T) {
	limit := envelope(1, 10)
	if got := ledger.WithField(limit, ledger.FieldMoney, 2); got.Money.Amount != 2 || got.Money.Currency != eur {
		t.Errorf("a money raise gave %+v", got.Money)
	}
	if got := ledger.WithField(limit, ledger.FieldTokens, 20); got.Tokens != 20 {
		t.Errorf("a tokens raise gave %d", got.Tokens)
	}
	budget, most := &plan.Budget{Run: limit}, envelope(5, 50)
	if ledger.Raised(budget, nil) != budget {
		t.Error("no raise changed the budget")
	}
	raised := ledger.Raised(budget, map[string]*plan.Envelope{ledger.EnvelopeRun: most, ledger.EnvelopeMonth: most})
	if raised.Run != most || raised.Month != most || budget.Run != limit {
		t.Errorf("the raise laid %+v over %+v", raised, budget)
	}
}
