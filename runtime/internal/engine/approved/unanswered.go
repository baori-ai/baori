package approved

import (
	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// WasSkipped says an approval left nobody answering, by its own false or a false on a group around it.
const WasSkipped = "was skipped"

// NobodyAnswered says how the approval at a path leaves a write with no person's answer behind it, or nothing when it
// does not. Earlier says the approval comes before the write in plan order, beside that it runs at the same time.
func NobodyAnswered(result func(string) (store.StepResult, bool), path string, earlier, beside bool) string {
	approval, _ := result(path)
	skipped := approval.Binding != nil && approval.Binding.Skipped
	switch {
	case skipped && (earlier || beside), earlier && skippedByAGroup(result, path):
		return WasSkipped
	case approval.Status == events.StatusFailed && earlier:
		return "failed, so no person's answer stands"
	case approval.Status != events.StatusDone && beside:
		return "has no answer from a person yet"
	}
	return ""
}

// skippedByAGroup tells whether a false on a group around an approval skipped it, so it never ran and holds nothing.
func skippedByAGroup(result func(string) (store.StepResult, bool), path string) bool {
	for group := planpath.Parent(path); group != ""; group = planpath.Parent(group) {
		if res, ran := result(group); ran && res.Status == events.StatusSkipped {
			return true
		}
	}
	return false
}
