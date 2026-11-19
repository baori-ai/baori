package planpath

import (
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Around is the plan a step belongs to: the nearest sub-agent above it, or the top plan. A sub-agent's tools run on
// that sub-agent's own grants.
func Around(top *plan.Plan, path string) *plan.Plan {
	for at := Parent(path); at != ""; at = Parent(at) {
		if s := StepAt(top, at); s != nil && s.Kind == plan.KindAgent && s.Plan != nil {
			return s.Plan
		}
	}
	return top
}

// BesideInParallel tells whether the nearest group holding both steps is a parallel one, so neither waits for the
// other. A step's own fallback is not beside it: it runs only after the step has ended.
func BesideInParallel(top *plan.Plan, one, other string) bool {
	if strings.HasPrefix(other, one+".") {
		return false
	}
	for group := Parent(one); group != ""; group = Parent(group) {
		if strings.HasPrefix(other, group+".") {
			return StepAt(top, group).Kind == plan.KindParallel
		}
	}
	return false
}

// NamesItsApproval tells whether an approval by the id a write names binds the write or a write it falls back from.
func NamesItsApproval(top *plan.Plan, path, named string) bool {
	isNamed := func(at string) bool { return StepAt(top, at).ID == named }
	for origin := path; origin != ""; origin = Parent(origin) {
		if slices.ContainsFunc(Approvals(top, origin), isNamed) {
			return true
		}
	}
	return false
}
