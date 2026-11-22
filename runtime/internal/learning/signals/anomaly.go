package signals

import (
	"slices"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Median is the middle of the values, the mean of the two middle ones when there are an even number.
func Median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}

// Anomalous says whether a value is strictly above factor times the median of its history; exactly that much is not.
// With no history, or a median of nothing, nothing is anomalous.
func Anomalous(value float64, history []float64, factor float64) bool {
	median := Median(history)
	return len(history) > 0 && median > 0 && value > factor*median
}

// Judge reads the agent's earlier weekly rows, newest first, and says which measures of the week are anomalous. It
// looks at the rows and at nothing else.
func Judge(history []learning.Numbers, week learning.Numbers, factor float64) []learning.SignalKind {
	costs := make([]float64, 0, len(history))
	for _, row := range history {
		costs = append(costs, float64(row.CostMicros))
	}
	if Anomalous(float64(week.CostMicros), costs, factor) {
		return []learning.SignalKind{learning.SignalCostAnomaly}
	}
	return nil
}
