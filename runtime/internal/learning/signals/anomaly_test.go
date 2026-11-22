package signals_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/signals"
	"github.com/baori-ai/baori/runtime/internal/learning/signals/signalstest"
)

func weekly(week string, cost int64) learning.Numbers {
	return learning.Numbers{Agent: refund, Week: week, Runs: 10, Succeeded: 10, CostMicros: cost}
}

func history(t *testing.T, lessons learning.LessonStore, costs ...int64) {
	t.Helper()
	for i, cost := range costs {
		week := []string{"2026-W44", "2026-W45", "2026-W46", "2026-W47"}[i%4]
		if err := lessons.SaveNumbers(context.Background(), tenant, weekly(week, cost)); err != nil {
			t.Fatal(err)
		}
	}
}

// @obligation AC-54
// TestTwiceTheMedianIsTheBoundary judges weeks of cost 20 and 20.01 against a median of 10 on an injected clock: twice
// the median is not an anomaly and a hair above it is.
func TestTwiceTheMedianIsTheBoundary(t *testing.T) {
	for _, c := range []struct {
		cost    float64
		anomaly bool
	}{{20, false}, {20.01, true}, {10, false}} {
		lessons, runs := learningtest.NewLessons(), signalstest.New()
		history(t, lessons, 10_000_000, 10_000_000, 10_000_000, 10_000_000)
		runs.Add(refund, spec("week", func(s *signalstest.Spec) { s.Cost = c.cost }))
		result, err := scanner(runs, lessons).Scan(context.Background(), options())
		if err != nil {
			t.Fatal(err)
		}
		if got := result.Numbers.Signals[learning.SignalCostAnomaly] == 1; got != c.anomaly {
			t.Errorf("a week of cost %v anomaly is %v, want %v", c.cost, got, c.anomaly)
		}
	}
}

// @obligation AC-54
// TestTheMedianAndTheStrictRuleHoldWithLittleHistory has no anomaly without history or with a median of nothing, and
// takes the mean of the two middle weeks when the history is even.
func TestTheMedianAndTheStrictRuleHoldWithLittleHistory(t *testing.T) {
	odd, even := signals.Median([]float64{3, 1, 2}), signals.Median([]float64{4, 1, 3, 2})
	if signals.Median(nil) != 0 || odd != 2 || even != 2.5 {
		t.Error("the median is wrong")
	}
	if signals.Anomalous(100, nil, 2) || signals.Anomalous(100, []float64{0, 0}, 2) {
		t.Error("a week with no history to compare was anomalous")
	}
	if !signals.Anomalous(5.1, []float64{1, 2, 3, 4}, 2) || signals.Anomalous(5, []float64{1, 2, 3, 4}, 2) {
		t.Error("the strict rule on an even history is wrong")
	}
	if got := signals.Judge([]learning.Numbers{weekly("w1", 10)}, weekly("w2", 21), 2); len(got) != 1 {
		t.Errorf("judging gave %v", got)
	}
}

// @obligation AC-53
// TestASlowRunIsFlaggedAgainstTheMedianOfItsWeek flags a run slower than twice the median of the week's runs.
func TestASlowRunIsFlaggedAgainstTheMedianOfItsWeek(t *testing.T) {
	runs := signalstest.New()
	for i, seconds := range []int{1, 1, 1, 1, 9} {
		runs.Add(refund, spec(string(rune('a'+i)), func(s *signalstest.Spec) {
			s.Created = monday().Add(-time.Hour * time.Duration(i+1))
			s.Finished = s.Created.Add(time.Duration(seconds) * time.Second)
		}))
	}
	result, err := scanner(runs, learningtest.NewLessons()).Scan(context.Background(), options())
	if err != nil || result.Numbers.Signals[learning.SignalSpeedAnomaly] != 1 {
		t.Errorf("the slow run gave %v, %v", result.Numbers.Signals, err)
	}
}
