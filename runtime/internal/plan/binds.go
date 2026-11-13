package plan

import (
	"errors"
	"fmt"
)

// ErrBinds marks a plan in which an approval binds no write, or a write it cannot tell from another of the same id.
var ErrBinds = errors.New("an approval must bind exactly one write")

// checkBinds refuses an approval whose binds names no write of its own plan, or a write when another write in its reach
// shares that id. Its own plan holds its groups and fallbacks; its reach adds the sub-agents that plan holds.
func checkBinds(steps []Step, prefix string) error {
	var found error
	walkSteps(prefix, steps, func(path string, s *Step) {
		if found != nil {
			return
		}
		if s.Kind == KindAgent && s.Plan != nil {
			found = checkBinds(s.Plan.Steps, path)
		}
		if s.Kind != KindApproval || s.Binds == "" || insideAgent(steps, prefix, path) {
			return
		}
		own, reach := writesNamed(steps, s.Binds, false), writesNamed(steps, s.Binds, true)
		if own != 1 || reach != 1 {
			found = fmt.Errorf("%w: approval %s binds %q, which names %d writes of its own plan and %d in its reach",
				ErrBinds, path, s.Binds, own, reach)
		}
	})
	return found
}

func writesNamed(steps []Step, id string, subAgents bool) int {
	count := 0
	for i := range steps {
		s := &steps[i]
		if s.ID == id && s.Kind == KindTool && s.Access == AccessWrite {
			count++
		}
		if s.OrUse != nil {
			count += writesNamed([]Step{*s.OrUse}, id, subAgents)
		}
		count += writesNamed(s.Steps, id, subAgents)
		if s.Plan != nil && subAgents {
			count += writesNamed(s.Plan.Steps, id, subAgents)
		}
	}
	return count
}

func insideAgent(steps []Step, prefix, path string) bool {
	inside := false
	walkSteps(prefix, steps, func(at string, s *Step) {
		if s.Kind == KindAgent && s.Plan != nil && len(path) > len(at) && path[:len(at)+1] == at+"." {
			inside = true
		}
	})
	return inside
}
