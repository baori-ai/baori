package signals_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/signals"
	"github.com/baori-ai/baori/runtime/internal/learning/signals/signalstest"
)

func expectStopped(t *testing.T, lessons learning.LessonStore, runs *signalstest.Runs, result signals.Result,
	err error,
) {
	t.Helper()
	if err != nil || !result.Partial || result.Pages != 2 || runs.Counts.Pages != 2 {
		t.Fatalf("the share was above its cap: %+v, %d pages, %v", result.Numbers, runs.Counts.Pages, err)
	}
	rows, _ := lessons.Numbers(context.Background(), tenant, refund, 1)
	cursor, _, _ := lessons.Cursor(context.Background(), tenant, refund)
	if len(rows) != 1 || !rows[0].Partial || rows[0].Runs != 200 || cursor != "200" {
		t.Errorf("the partial row was %+v with cursor %q", rows, cursor)
	}
}

// @obligation AC-57
// TestTheBudgetShareIsAHardStop runs out of budget between pages: the scan stops before the next page, keeps a partial
// weekly row and its cursor, and never goes above the cap of the budget share.
func TestTheBudgetShareIsAHardStop(t *testing.T) {
	runs, lessons := manyRuns(450), learningtest.NewLessons()
	o := options()
	o.Budget = signals.Budget{Share: 0.5, Capacity: 20}
	result, err := scanner(runs, lessons).Scan(context.Background(), o)
	expectStopped(t, lessons, runs, result, err)
}

// @obligation AC-57
// TestNoBudgetReadsNoPageAndTheShareIsCapped reads nothing with no budget and holds the share to its cap.
func TestNoBudgetReadsNoPageAndTheShareIsCapped(t *testing.T) {
	none := options()
	none.Budget = signals.Budget{}
	stopped, err := scanner(manyRuns(10), learningtest.NewLessons()).Scan(context.Background(), none)
	if err != nil || !stopped.Partial || stopped.Pages != 0 {
		t.Errorf("a scan with no budget read %d pages, %v", stopped.Pages, err)
	}
	capped := signals.Budget{Share: 1, Capacity: 100}
	if capped.Allows(10) || !capped.Allows(9) {
		t.Errorf("the share was not held to %v", learning.MaxBudgetShare)
	}
}
