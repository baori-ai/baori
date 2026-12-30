package ledger

import (
	"math"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The estimate of a run parked at its budget, as run.parked carries it, and why it is unknown.
const (
	keyEstimate     = "estimate"
	EstimateUnknown = "unknown"
	NoTotal         = "no-total"
	NothingFinished = "nothing-finished"
	NoCost          = "no-cost"
)

// Count is how far a running loop got: its finished items, and the items it has in all, below zero when its source does
// not say.
type Count struct{ Finished, Total int }

// Loop reads what the saved steps under the loop's path cost. A finished model call with no money on it has no known
// cost, and neither has a loop that spent in two currencies.
func (c Count) Loop(path string, saved map[string]store.StepResult, callsModel func(path string) bool) Loop {
	known := Loop{Finished: c.Finished, Left: -1, Priced: true}
	if c.Total >= 0 {
		known.Left = c.Total - c.Finished
	}
	var tally scope.Tally
	for at, res := range saved {
		if !strings.HasPrefix(at, path+"/") {
			continue
		}
		unpriced := res.Status == events.StatusDone && callsModel(at) && (res.Cost == nil || res.Cost.Money == nil)
		known.Priced = tally.Add(res.Cost) && known.Priced && !unpriced
	}
	known.Spent = tally.Total()
	return known
}

// Loop is what is known of a loop as a step of it parks: the items that finished, the items left, below zero when
// the source gave no total, what the loop spent, and whether every finished model call has a known cost.
type Loop struct {
	Finished int
	Left     int
	Spent    *events.Cost
	Priced   bool
}

// Estimate is what the items left would cost: what the loop spent for each finished item, times the items left,
// rounded up. It gives the fields of run.parked, and says unknown with the reason, never zero, when nobody knows.
func (l Loop) Estimate() map[string]any {
	switch {
	case l.Left < 0:
		return unknown(NoTotal)
	case l.Finished <= 0:
		return unknown(NothingFinished)
	case !l.Priced || l.Spent == nil || l.Spent.Money == nil || l.Spent.Money.Amount <= 0:
		return unknown(NoCost)
	}
	each := l.Spent.Money.Amount / float64(l.Finished)
	cost := &events.Cost{Money: &plan.Money{Amount: cents(each * float64(l.Left)), Currency: l.Spent.Money.Currency}}
	return map[string]any{keyEstimate: map[string]any{
		"cost": cost, "itemsFinished": l.Finished, "itemsLeft": l.Left,
	}}
}

// OfCall is the estimate outside a loop: the worst case of the call that was refused.
func OfCall(worst *events.Cost) map[string]any {
	if worst == nil || worst.Money == nil || worst.Money.Amount <= 0 {
		return unknown(NoCost)
	}
	return map[string]any{keyEstimate: map[string]any{"cost": worst}}
}

func unknown(why string) map[string]any {
	return map[string]any{keyEstimate: EstimateUnknown, "estimateUnknown": why}
}

// cents rounds an amount up to two decimals; the nanos take away what binary fractions add, so 1.8 stays 1.8.
func cents(amount float64) float64 {
	return math.Ceil(math.Round(amount*nanos)/nanos*100-1e-7) / 100
}
