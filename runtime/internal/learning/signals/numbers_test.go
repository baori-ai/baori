package signals_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/signals/signalstest"
)

// countingStore counts how the weekly rows are read, and wraps the real fake.
type countingStore struct {
	learning.LessonStore
	reads []int
}

func (c *countingStore) Numbers(ctx context.Context, tenant, agent string, weeks int) ([]learning.Numbers, error) {
	c.reads = append(c.reads, weeks)
	return c.LessonStore.Numbers(ctx, tenant, agent, weeks)
}

// @obligation AC-55
// TestTheAnomalyRuleReadsFourRows judges a finished week by reading the agent's weekly rows once and reading no run,
// step or event, and the four rows before the week are the only ones that count.
func TestTheAnomalyRuleReadsFourRows(t *testing.T) {
	inner := learningtest.NewLessons()
	for week, cost := range map[string]int64{
		"2026-W40": 900_000_000, "2026-W41": 900_000_000, "2026-W44": 10_000_000,
		"2026-W45": 10_000_000, "2026-W46": 10_000_000, "2026-W47": 10_000_000,
	} {
		if err := inner.SaveNumbers(context.Background(), tenant, weekly(week, cost)); err != nil {
			t.Fatal(err)
		}
	}
	counted, runs := &countingStore{LessonStore: inner}, signalstest.New()
	week := weekly("2026-W48", 20_010_000)
	kinds, err := scanner(runs, counted).Judge(context.Background(), options(), week)
	if err != nil || len(kinds) != 1 || kinds[0] != learning.SignalCostAnomaly {
		t.Fatalf("judging gave %v, %v", kinds, err)
	}
	if len(counted.reads) != 1 || counted.reads[0] != learning.DefaultWeeks+1 {
		t.Errorf("the weekly rows were read as %v", counted.reads)
	}
	if runs.Counts.Pages != 0 || runs.Counts.Loads != 0 {
		t.Errorf("judging read %d pages and %d runs", runs.Counts.Pages, runs.Counts.Loads)
	}
}
