package signals

import "github.com/baori-ai/baori/runtime/internal/learning"

// Budget is the share of an agent's budget one scan may use, counted in pages of runs: Capacity is how many pages the
// whole budget of the week stands for. The share never goes above learning.MaxBudgetShare. A budget with no capacity
// allows nothing, so a scan with no budget given reads no page.
type Budget struct {
	Share    float64
	Capacity int
}

// Allows says whether one more page may be read after the pages already read.
func (b Budget) Allows(pages int) bool {
	share := min(b.Share, learning.MaxBudgetShare)
	return float64(pages) < share*float64(b.Capacity)
}
