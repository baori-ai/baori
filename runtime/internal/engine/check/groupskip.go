package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// GroupSkips refuses an approval inside a group with a condition when the write it binds lies outside that group. A
// false there would skip the approval without its having run, with nothing to hold the write to.
func GroupSkips(p *plan.Plan) error {
	var found error
	plan.Walk(p, func(path string, s *plan.Step) {
		if found == nil && s.Kind == plan.KindApproval && s.Binds != "" {
			found = groupCanSkip(p, path, s)
		}
	})
	return found
}

func groupCanSkip(p *plan.Plan, path string, s *plan.Step) error {
	for _, level := range planpath.Levels(p, path) {
		group := planpath.StepAt(p, level)
		if group == nil || group.Condition == nil {
			continue
		}
		outside := func(write string) bool { return !strings.HasPrefix(write, level+".") }
		if slices.ContainsFunc(planpath.Candidates(p, path, s.Binds), outside) {
			return fmt.Errorf("%s binds %s outside the %s group, whose condition can skip it; "+
				"move the approval or the write", plan.SentenceName(s.ID), s.Binds, group.ID)
		}
	}
	return nil
}
