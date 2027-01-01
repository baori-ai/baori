package replay

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrUnsent says that a write was held back, as the guard could not record that it goes out.
var ErrUnsent = errors.New("the write did not go out, as the guard could not record it")

// Open lists the writes under a group, or of the whole run for an empty path, that were sent with no answer and whose
// step has no end: a group that ends now would leave them behind with nobody asked.
func Open(unsettled []store.Operation, result func(string) (store.StepResult, bool), group string) []store.Operation {
	open := []store.Operation{}
	for _, op := range unsettled {
		if res, ran := result(op.Path); within(group, op.Path) && (!ran || res.Status == store.StepRunning) {
			open = append(open, op)
		}
	}
	return open
}

// Waits tells whether a write under a group, or of the whole run for an empty path, is parked for a person.
func Waits(saved map[string]store.StepResult, group string) bool {
	return slices.ContainsFunc(slices.Collect(maps.Keys(saved)), func(path string) bool {
		return saved[path].Status == events.StatusParked && within(group, path)
	})
}

func within(group, path string) bool {
	return group == "" || strings.HasPrefix(path, group+".") || strings.HasPrefix(path, group+"/")
}

// Leaves tells, from the store alone, whether a run whose record could not be written would leave a sent write behind
// with nobody asked if it ended now, and gives tell why. A store that cannot say counts as one that would, when the
// plan has a write at all.
func Leaves(s Records, top *plan.Plan, runID string, tell func(runID, what string, err error)) bool {
	left, err := leaves(s, runID)
	if err != nil {
		plan.Walk(top, func(_ string, step *plan.Step) { left = left || step.Access == plan.AccessWrite })
	}
	if left {
		why := errors.Join(errLeft, err)
		tell(runID, "a run is not ended, so its next drive settles its open write or asks a person", why)
	}
	return left
}

var errLeft = errors.New("the store failed while a write of the run may have no answer")

// leaves looks for a write with no answer whose step has no saved end, or is parked.
func leaves(s Records, runID string) (bool, error) {
	open, err := s.Unresolved(runID)
	if err != nil || len(open) == 0 {
		return false, err
	}
	_, steps, err := s.LoadRun(runID)
	if err != nil {
		return false, fmt.Errorf("reading the steps of run %s: %w", runID, err)
	}
	ended := map[string]bool{}
	for _, step := range steps {
		ended[step.Path] = step.Status != store.StepRunning && step.Status != events.StatusParked
	}
	return slices.ContainsFunc(open, func(op store.Operation) bool { return !ended[op.Path] }), nil
}
