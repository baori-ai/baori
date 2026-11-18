package check

import (
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Guard is what a guard can run: the step kinds it knows, and in live mode what it has to run them with.
type Guard struct {
	Known func(kind string) bool
	// Live is set on a live guard; nil checks a guard in fakes mode.
	Live *Live
}

// Plan refuses a plan the guard cannot run, before any step runs, with a sentence that names the first step it
// cannot run or the reason the plan as a whole is refused.
func (g Guard) Plan(p *plan.Plan) error {
	var found error
	plan.Walk(p, func(path string, s *plan.Step) {
		if found == nil {
			found = g.step(path, s)
		}
	})
	if found != nil {
		return found
	}
	for _, sentence := range []string{plan.SiblingRead(p), FallbackOfBoundWrite(p)} {
		if sentence != "" {
			return errors.New(sentence)
		}
	}
	return nil
}

func (g Guard) step(path string, s *plan.Step) error {
	if !g.Known(s.Kind) {
		return fmt.Errorf("step %s is a %s step, which is not supported by this guard yet", path, s.Kind)
	}
	if g.Live != nil {
		if err := LiveStep(path, s, *g.Live); err != nil {
			return err
		}
	}
	if s.Kind == plan.KindApproval && s.Count > len(s.Approvers) {
		return fmt.Errorf("step %s asks for %d approvals from %d approvers, list as many approvers as it needs",
			path, s.Count, len(s.Approvers))
	}
	return nil
}
