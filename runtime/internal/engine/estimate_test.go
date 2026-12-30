package engine_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func skus(n int) []string {
	return strings.Split(strings.Repeat("s,", n-1)+"s", ",")
}

// @obligation AC-66
func TestAC66ARunParkedInALoopSaysWhatTheItemsLeftWouldCostAndOnHowManyItemsThatRests(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.gathering(skus(100)...)
		text := strings.Replace(parkable("10", gatherStep, judgedLoop+`]}`), `"amount":2,`, `"amount":1.414,`, 1)
		text = strings.Replace(text, `"itemKey":"sku",`, "", 1)
		tokens := make([]int, 10)
		for i := range tokens {
			tokens[i] = 20
		}
		runID, _ := b.parkedInOrder(text, tokens...)
		parked := b.expectParkedFor(runID, events.ParkBudget)
		estimate, _ := parked["estimate"].(map[string]any)
		cost, _ := estimate["cost"].(*events.Cost)
		if cost == nil || *cost.Money != (plan.Money{Amount: 1.8, Currency: fakeEUR}) ||
			estimate["itemsFinished"] != 10 || estimate["itemsLeft"] != 90 {
			t.Errorf("the estimate is %v, unknown for %v", parked["estimate"], parked["estimateUnknown"])
		}
	})
}

// @obligation AC-66
func TestAC66ARunParkedOnTheFirstItemOrOutsideALoopSaysWhatIsKnown(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.gathering(skus(9)...)
		loop := strings.Replace(judgedLoop, `"itemKey":"sku",`, "", 1)
		runID, _ := b.parkedInOrder(parkable("10", aiSingle, gatherStep, loop+`]}`), spentTwo)
		parked := b.expectParkedFor(runID, events.ParkBudget)
		if parked["estimate"] != ledger.EstimateUnknown || parked["estimateUnknown"] != ledger.NothingFinished {
			t.Errorf("with no finished item the estimate is %v for %v", parked["estimate"], parked["estimateUnknown"])
		}
	})
	inBubble(t, func(b *bench) {
		runID, _ := b.parkedOn(parkable("10", aiSingle, aiSecond), spentTwo)
		estimate, _ := b.expectParkedFor(runID, events.ParkBudget)["estimate"].(map[string]any)
		if cost, _ := estimate["cost"].(*events.Cost); cost == nil || cost.Money.Amount <= 0 || len(estimate) != 1 {
			t.Errorf("outside a loop the estimate is %v, want the worst case of the call", estimate)
		}
	})
}
