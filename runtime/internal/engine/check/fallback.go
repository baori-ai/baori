package check

import (
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// FallbackOfBoundWrite gives a sentence for a group or agent step that holds a write an approval binds and whose
// orUse writes: that fallback would run in the place of the approved write without its approval. Empty when none does.
func FallbackOfBoundWrite(p *plan.Plan) string {
	bound := map[string]bool{}
	plan.Walk(p, func(_ string, s *plan.Step) {
		if s.Kind == plan.KindApproval && s.Binds != "" {
			bound[s.Binds] = true
		}
	})
	sentence := ""
	plan.Walk(p, func(path string, s *plan.Step) {
		if sentence != "" || s.OrUse == nil || (len(s.Steps) == 0 && s.Plan == nil) {
			return
		}
		held := heldWrite(inner(s), bound)
		if held != "" && heldWrite([]plan.Step{*s.OrUse}, nil) != "" {
			sentence = fmt.Sprintf("the orUse of %s writes, and %s holds %s, which an approval binds; "+
				"a fallback cannot stand in for an approved write, so move the write or drop the fallback",
				path, path, held)
		}
	})
	return sentence
}

func inner(s *plan.Step) []plan.Step {
	if s.Plan != nil {
		return append(append([]plan.Step{}, s.Steps...), s.Plan.Steps...)
	}
	return s.Steps
}

func heldWrite(steps []plan.Step, bound map[string]bool) string {
	for i := range steps {
		s := &steps[i]
		if s.Kind == plan.KindTool && s.Access == plan.AccessWrite && (bound == nil || bound[s.ID]) {
			return s.ID
		}
		if s.OrUse != nil {
			if found := heldWrite([]plan.Step{*s.OrUse}, bound); found != "" {
				return found
			}
		}
		if found := heldWrite(inner(s), bound); found != "" {
			return found
		}
	}
	return ""
}
