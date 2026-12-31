package ledger_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestTheItemsLeftAreThoseOfTheInnermostLoopAroundTheStep(t *testing.T) {
	var counts ledger.Counts
	counts.Left("unknown", 4)
	counts.Start("all", 0)
	counts.Start("all/1.each", 1)
	counts.Left("all/1.each", -1)
	counts.Left("all/1.each", 3)
	counts.Finished("all/1.each")
	saved := map[string]store.StepResult{"all/1.each/a.ask": {Status: events.StatusDone, Cost: costing(1, "EUR")}}
	asks := func(string) bool { return true }
	estimate, _ := counts.Estimate("all/1.each/b.ask", costing(9, "EUR"), saved, asks)["estimate"].(map[string]any)
	if estimate["itemsFinished"] != 2 || estimate["itemsLeft"] != 2 {
		t.Errorf("got %v, want two finished and two left", estimate)
	}
	outside, _ := counts.Estimate("ask", costing(9, "EUR"), saved, asks)["estimate"].(map[string]any)
	if cost, _ := outside["cost"].(*events.Cost); cost == nil || cost.Money.Amount != 9 {
		t.Errorf("outside a loop got %v, want the worst case of the call", outside)
	}
}
