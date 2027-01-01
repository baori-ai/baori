package restore

import (
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// neverRan is what a step that has no error of its own says for itself: the group around it failed first.
const neverRan = "it did not run"

// Failed lists what has failed in a run so far, at any depth, in plan order. It reads only the saved results, so a
// resume finds the same steps, including inside a failed group, whose children are not replayed.
func Failed(result Result, steps []plan.Step) []store.FailedStep {
	return failedAmong(result, steps, "", false)
}

func failedAmong(result Result, steps []plan.Step, path string, cutOff bool) []store.FailedStep {
	found := []store.FailedStep{}
	for i := range steps {
		found = append(found, failedAt(result, &steps[i], plan.Join(path, steps[i].ID), cutOff)...)
	}
	return found
}

// failedAt lists what has failed at a step and under it. A skipped step has nothing under it. A step whose fallback
// answered has not failed, though a child that failed inside it has. cutOff says a group around this step failed, so a
// step with no result never got to run; elsewhere no result only means its turn has not come.
func failedAt(result Result, s *plan.Step, path string, cutOff bool) []store.FailedStep {
	res, ran := result(path)
	if ran && res.Status == events.StatusSkipped {
		return nil
	}
	found := []store.FailedStep{}
	missed := !ran && cutOff
	fell := ran && failed(res.Status) && !fallbackAnswered(result, s, path)
	if missed {
		found = append(found, store.FailedStep{Path: path, Error: neverRan})
	}
	if fell {
		found = append(found, store.FailedStep{Path: path, Error: res.Error})
	}
	found = append(found, failedAmong(result, childrenOf(s), path, missed || fell)...)
	if s.OrUse != nil {
		found = append(found, failedAt(result, s.OrUse, plan.Join(path, s.OrUse.ID), false)...)
	}
	return found
}

func childrenOf(s *plan.Step) []plan.Step {
	if s.Plan != nil {
		return s.Plan.Steps
	}
	return s.Steps
}

// fallbackAnswered tells whether a step's fallback ran to an answer. One that was skipped, failed or is still running
// has answered nothing.
func fallbackAnswered(result Result, s *plan.Step, path string) bool {
	if s.OrUse == nil {
		return false
	}
	res, ran := result(plan.Join(path, s.OrUse.ID))
	return ran && res.Status == events.StatusDone
}

// GateNeverReached tells whether a group that failed left a gate behind. Nothing can say that gate would have passed,
// so the run fails as it does for a gate that gave no answer, and no optional, continue or fallback carries past it.
func GateNeverReached(result Result, group *plan.Step, path string) bool {
	steps := childrenOf(group)
	for i := range steps {
		if leftAGate(result, &steps[i], plan.Join(path, steps[i].ID)) {
			return true
		}
	}
	return false
}

// leftAGate judges one step. A gate under a skipped step does not count, and neither does one only in a fallback that
// had no reason to run.
func leftAGate(result Result, s *plan.Step, path string) bool {
	res, ran := result(path)
	if ran && res.Status == events.StatusSkipped {
		return false
	}
	if (s.Kind == plan.KindGate && !ran) || GateNeverReached(result, s, path) {
		return true
	}
	return s.OrUse != nil && ran && failed(res.Status) && leftAGate(result, s.OrUse, plan.Join(path, s.OrUse.ID))
}
