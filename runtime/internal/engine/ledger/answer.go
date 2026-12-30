package ledger

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrRaise means a raise was refused: not above the spend so far, or above the highest limit the agent allows.
var ErrRaise = errors.New("the raise was refused")

// Answer is a person's word on a run parked at its budget: a new limit, finish the parked step and end, or stop.
type Answer struct {
	Raise  float64
	Stop   bool
	Finish bool
	By     string
}

// Raise checks a new limit against the spend so far and the park setting's most, and gives the field it changes,
// that field's old limit and the envelope with the new one.
func Raise(limit *plan.Envelope, reached string, spent *events.Cost, most *plan.Envelope, raise float64) (
	string, float64, *plan.Envelope, error,
) {
	field, old, used, top := FieldOf(limit, reached, spent, most)
	if raise <= used || raise > top {
		return "", 0, nil, fmt.Errorf("%w: a new %s limit must be above the %s spent so far and at most %s, the "+
			"highest this agent allows", ErrRaise, field, Trim(used), Trim(top))
	}
	return field, old, WithField(limit, field, raise), nil
}

// ParkedStep finds the step a run parked on at its budget among its saved results: the first by path when several items
// of a loop parked at once, so every answer means the same step.
func ParkedStep(saved map[string]store.StepResult) (string, bool) {
	for _, path := range slices.Sorted(maps.Keys(saved)) {
		if res := saved[path]; res.Status == events.StatusWaiting && res.Parked != "" {
			return path, true
		}
	}
	return "", false
}

// Keep records a raised envelope on a run's raised limits.
func Keep(raised map[string]*plan.Envelope, envelope string, limit *plan.Envelope) map[string]*plan.Envelope {
	if raised == nil {
		raised = map[string]*plan.Envelope{}
	}
	raised[envelope] = limit
	return raised
}
