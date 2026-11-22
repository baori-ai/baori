package health

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

func (m Maker) agent(ctx context.Context, tenant, agent string, settled []Settled, into *Weekly) error {
	weeks := m.Weeks
	if weeks <= 0 {
		weeks = learning.DefaultWeeks
	}
	rows, err := m.Lessons.Numbers(ctx, tenant, agent, weeks+2)
	if err != nil {
		return fmt.Errorf("reading the weekly rows of %s: %w", agent, err)
	}
	week := into.Report.Week
	line := Line{Agent: agent, Moved: []Moved{}}
	var current, before *learning.Numbers
	var history []learning.Numbers
	for i := range rows {
		switch {
		case rows[i].Week == week:
			current = &rows[i]
		case rows[i].Week < week && before == nil:
			before = &rows[i]
			history = append(history, rows[i])
		case rows[i].Week < week:
			history = append(history, rows[i])
		}
	}
	if current != nil {
		line.Works, line.Costs, line.Safe = numbersOf(*current)
		if current.Partial {
			into.PartialAgents = append(into.PartialAgents, agent)
		}
		into.Report.Anomalies = append(into.Report.Anomalies, m.anomalies(agent, *current, history)...)
	}
	countLessons(&line, agent, settled, current, before)
	into.Report.Agents = append(into.Report.Agents, line)
	return nil
}

func numbersOf(n learning.Numbers) (works, costs, safe float64) {
	if n.Runs == 0 {
		return 0, 0, 0
	}
	runs := float64(n.Runs)
	return float64(n.Succeeded) / runs, float64(n.CostMicros) / runs, float64(n.GuardPassed) / runs
}

func countLessons(line *Line, agent string, settled []Settled, current, before *learning.Numbers) {
	moved := []learning.Measure{}
	for _, lesson := range settled {
		if lesson.Agent != agent {
			continue
		}
		if tally(line, lesson.State) && !slices.Contains(moved, lesson.Expects) {
			moved = append(moved, lesson.Expects)
		}
	}
	if current == nil || before == nil {
		return
	}
	sort.Slice(moved, func(i, j int) bool { return moved[i] < moved[j] })
	for _, measure := range moved {
		line.Moved = append(line.Moved, Moved{
			Measure: measure, Before: valueOf(measure, *before), After: valueOf(measure, *current),
		})
	}
}

func tally(line *Line, state learning.State) bool {
	switch state {
	case learning.StateRefused:
		line.Refused++
	case learning.StateNotAnswered:
		line.NotAnswered++
	case learning.StateApproved:
		line.Accepted++
	case learning.StateApplied, learning.StateShipped, learning.StateProven, learning.StateFailed:
		line.Accepted++
		line.Applied++
		return true
	case learning.StateProposed, learning.StateWaiting:
	}
	return false
}

func valueOf(measure learning.Measure, n learning.Numbers) float64 {
	works, costs, safe := numbersOf(n)
	switch measure {
	case learning.MeasureCosts:
		return costs
	case learning.MeasureSafe:
		return safe
	case learning.MeasureWorks, learning.MeasureSuccess:
		return works
	}
	return works
}

func (m Maker) anomalies(agent string, current learning.Numbers, history []learning.Numbers) []Anomaly {
	if len(history) == 0 {
		return nil
	}
	factor := m.Factor
	if factor <= 0 {
		factor = learning.DefaultAnomalyFactor
	}
	_, cost, _ := numbersOf(current)
	costs := make([]float64, 0, len(history))
	runs := make([]float64, 0, len(history))
	for _, row := range history[:min(len(history), m.weeksOrDefault())] {
		_, c, _ := numbersOf(row)
		costs = append(costs, c)
		runs = append(runs, float64(row.Runs))
	}
	found := []Anomaly{}
	if median := medianOf(costs); median > 0 && cost > factor*median {
		found = append(found, Anomaly{Agent: agent, Measure: "cost per run", Value: cost, Median: median})
	}
	if median := medianOf(runs); median > 0 && float64(current.Runs) > factor*median {
		found = append(found, Anomaly{Agent: agent, Measure: "runs", Value: float64(current.Runs), Median: median})
	}
	return found
}

func (m Maker) weeksOrDefault() int {
	if m.Weeks <= 0 {
		return learning.DefaultWeeks
	}
	return m.Weeks
}

func medianOf(values []float64) float64 {
	sorted := append([]float64{}, values...)
	sort.Float64s(sorted)
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}
