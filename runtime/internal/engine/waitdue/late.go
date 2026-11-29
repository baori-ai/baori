package waitdue

import (
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Run is one loaded run as a deadline or a late event reaches it.
type Run interface {
	// Record is the run's record.
	Record() *store.Run
	// Top is the run's plan.
	Top() *plan.Plan
	// Saved is the run's step results, each with its path.
	Saved() []store.StepResult
	// Expire saves a parked waitFor attempt as expired at its deadline and says whether the run waits, so it is driven
	// again to apply the step's otherwise.
	Expire(res store.StepResult, deadline time.Time) (bool, error)
}

// lateness is what a targeted event that found no step waiting for it meets: nothing settled its step, so it may be
// held early; the step's deadline passed; or another arrival settled it.
type lateness int

const (
	lateNone lateness = iota
	lateExpired
	lateSettled
)

// byPath keys step results by their paths.
func byPath(steps []store.StepResult) map[string]store.StepResult {
	saved := make(map[string]store.StepResult, len(steps))
	for _, res := range steps {
		saved[res.Path] = res
	}
	return saved
}

// Late refuses a targeted event that found no step waiting for it when every waitFor step of the plan for it has
// ended: by its deadline, or by another arrival. A held event given again is never refused.
func Late(r Run, d earlyevent.Delivery) error {
	if d.RunID == "" || d.Took != nil {
		return nil
	}
	switch lateOf(r.Top(), byPath(r.Saved()), d.Event, d.Source) {
	case lateExpired:
		return fmt.Errorf("run %s: %w", r.Record().ID, ErrExpired)
	case lateSettled:
		return fmt.Errorf("run %s: %w", r.Record().ID, ErrSettled)
	case lateNone:
	}
	return nil
}

// lateOf tells what a targeted event no step waits for meets. It answers lateNone unless every waitFor step of the
// plan for that event and sender has ended: a step not reached yet, or one inside a loop, may still take it early.
// Otherwise the last such step in plan order decides: expired by its deadline, or settled by another arrival.
func lateOf(p *plan.Plan, saved map[string]store.StepResult, event, source string) lateness {
	late, open := lateNone, false
	plan.Walk(p, func(path string, s *plan.Step) {
		if s.Kind != plan.KindWaitFor || s.Event != event || s.Source != "" && s.Source != source {
			return
		}
		res, found := saved[path]
		ended := endedAs(res)
		if !found || ended == lateNone {
			open = true
			return
		}
		late = ended
	})
	if open {
		return lateNone
	}
	return late
}

// endedAs tells how a waitFor step's saved result ended: expired by its deadline, settled by an arrival, or neither,
// as one still waiting or failed for another reason.
func endedAs(res store.StepResult) lateness {
	switch {
	case res.Expired && strings.HasPrefix(res.Error, stepplan.CodeWaitExpired+":"):
		return lateExpired
	case res.Status == events.StatusDone:
		return lateSettled
	}
	return lateNone
}
