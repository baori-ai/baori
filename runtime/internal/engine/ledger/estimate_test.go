package ledger_test

import (
	"fmt"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func costing(amount float64, currency string) *events.Cost {
	return &events.Cost{Money: &plan.Money{Amount: amount, Currency: currency}}
}

// items gives the saved results of n finished items of the loop "all" that cost this each.
func items(n int, cost *events.Cost) map[string]store.StepResult {
	saved := map[string]store.StepResult{"before": {Status: events.StatusDone, Cost: costing(5, "EUR")}}
	for i := range n {
		saved[fmt.Sprintf("all/%d.judge", i)] = store.StepResult{Status: events.StatusDone, Cost: cost}
	}
	return saved
}

// @obligation AC-66
func TestAC66TenItemsAtTwoCentsWithNinetyLeftIsOneEightyRestingOnTen(t *testing.T) {
	model := func(string) bool { return true }
	got := ledger.Count{Finished: 10, Total: 100}.Loop("all", items(10, costing(0.02, "EUR")), model).Estimate()
	known, _ := got["estimate"].(map[string]any)
	cost, _ := known["cost"].(*events.Cost)
	if cost == nil || *cost.Money != (plan.Money{Amount: 1.8, Currency: "EUR"}) || known["itemsFinished"] != 10 ||
		known["itemsLeft"] != 90 || got["estimateUnknown"] != nil {
		t.Errorf("the estimate is %v", got)
	}
	third := ledger.Count{Finished: 3, Total: 4}.Loop("all", items(1, costing(0.1, "EUR")), model).Estimate()
	if up := third["estimate"].(map[string]any)["cost"].(*events.Cost).Money.Amount; up != 0.04 {
		t.Errorf("a third of ten cents is rounded to %v, want up to 0.04", up)
	}
}

// @obligation AC-66
func TestAC66AnEstimateNobodyKnowsIsTheWordUnknownWithItsReasonAndNeverZero(t *testing.T) {
	model, code := func(string) bool { return true }, func(string) bool { return false }
	two := items(2, costing(0.02, "EUR"))
	two["all/2.judge"] = store.StepResult{Status: events.StatusDone, Cost: costing(1, "USD")}
	known := func(finished, total int, steps map[string]store.StepResult, calls func(string) bool) map[string]any {
		return ledger.Count{Finished: finished, Total: total}.Loop("all", steps, calls).Estimate()
	}
	cases := map[string]struct {
		got  map[string]any
		want string
	}{
		"no total":        {known(10, -1, items(10, costing(1, "EUR")), model), ledger.NoTotal},
		"no item":         {known(0, 9, items(0, nil), model), ledger.NothingFinished},
		"no price":        {known(2, 9, items(2, &events.Cost{TokensIn: 5}), model), ledger.NoCost},
		"a call unbilled": {known(2, 9, items(2, nil), model), ledger.NoCost},
		"nothing spent":   {known(2, 9, items(2, nil), code), ledger.NoCost},
		"two currencies":  {known(3, 9, two, model), ledger.NoCost},
		"a call unpriced": {ledger.OfCall(&events.Cost{TokensIn: 5}), ledger.NoCost},
		"no worst case":   {ledger.OfCall(nil), ledger.NoCost},
	}
	for name, tc := range cases {
		if tc.got["estimate"] != ledger.EstimateUnknown || tc.got["estimateUnknown"] != tc.want {
			t.Errorf("%s gave %v, want unknown for %s", name, tc.got, tc.want)
		}
	}
	worst := costing(0.3, "EUR")
	if got := ledger.OfCall(worst); got["estimate"].(map[string]any)["cost"] != worst {
		t.Errorf("outside a loop the estimate is %v, want the call's worst case", got)
	}
}
