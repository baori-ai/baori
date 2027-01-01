package scope

import (
	"math"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const nanosPerUnit = 1e9

// Tally sums a run's cost. Money is summed in whole nano-units, so 0.0004 and 0.0031 add up to exactly 0.0035.
type Tally struct {
	nanos      int64
	currency   string
	tokensIn   int
	tokensOut  int
	cacheWrite int
	cacheRead  int
	used       bool
}

// Add counts a cost and tells whether its money fitted the run total's currency.
func (t *Tally) Add(cost *events.Cost) bool {
	if cost == nil {
		return true
	}
	t.used = true
	t.tokensIn += cost.TokensIn
	t.tokensOut += cost.TokensOut
	t.cacheWrite += cost.CacheWriteTokens
	t.cacheRead += cost.CacheReadTokens
	if cost.Money == nil {
		return true
	}
	if t.currency != "" && t.currency != cost.Money.Currency {
		return false
	}
	t.currency = cost.Money.Currency
	t.nanos += int64(math.Round(cost.Money.Amount * nanosPerUnit))
	return true
}

// Total gives the run total, or nil when nothing was counted.
func (t *Tally) Total() *events.Cost {
	if !t.used {
		return nil
	}
	total := &events.Cost{
		TokensIn: t.tokensIn, TokensOut: t.tokensOut, CacheWriteTokens: t.cacheWrite, CacheReadTokens: t.cacheRead,
	}
	if t.currency != "" {
		total.Money = &plan.Money{Amount: float64(t.nanos) / nanosPerUnit, Currency: t.currency}
	}
	return total
}

// Sum adds two costs, nil when both are.
func Sum(one, other *events.Cost) *events.Cost {
	var tally Tally
	tally.Add(one)
	tally.Add(other)
	return tally.Total()
}
