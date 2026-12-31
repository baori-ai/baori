package check

import (
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// FalseReason says why a false from the worker cannot stand by the check alone, or nothing when the guard agrees.
// untrusted says whether any of the paths it is given holds outside content.
func FalseReason(judged *plan.Check, values map[string]any, untrusted func(paths []string) bool) string {
	if judged == nil {
		return "the guard could not confirm the worker's false, as this condition has no check it can read"
	}
	own := Evaluate(judged, values)
	if own == True {
		read, _ := scope.LookupIn(values, judged.Read)
		return fmt.Sprintf("the worker answered false, but %s is %s, so the guard reads %s as true",
			judged.Read, ValueWords(read), Words(judged))
	}
	if own == CannotTell {
		return "the guard could not tell from " + judged.Read + " whether the worker's false is right"
	}
	if untrusted([]string{judged.Read}) {
		return judged.Read + " holds outside content, so the guard does not rely on the worker's false"
	}
	return ""
}
