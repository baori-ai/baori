// Package planpath finds steps of a compiled plan by their dotted paths: the step at a path, the groups around it and
// the writes an approval binds.
package planpath

import (
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// StepAt gives the step at a path of the plan, or nil when none is there. A loop item's index in the path is passed
// over.
func StepAt(top *plan.Plan, path string) *plan.Step {
	var step *plan.Step
	path = plan.StepPathOf(path)
	plan.Walk(top, func(found string, s *plan.Step) {
		if found == path {
			step = s
		}
	})
	return step
}

// Parent gives the path of the group around a step, or nothing at the top level.
func Parent(path string) string {
	at := strings.LastIndex(path, ".")
	if at < 0 {
		return ""
	}
	return path[:at]
}

// Levels lists the groups around a step, innermost first. An agent step ends them: a sub-agent has a plan of its own.
func Levels(top *plan.Plan, path string) []string {
	levels := []string{}
	for prefix := Parent(path); ; prefix = Parent(prefix) {
		levels = append(levels, prefix)
		if isAgent(top, prefix) || prefix == "" {
			return levels
		}
	}
}

// Candidates finds the writes an approval binds; a step that is no write is passed over in both searches, so it never
// takes the binding from a write of the same name. The exact path wins, at each level from the approval's group
// outwards, so a same-named nested step never takes the binding from the real write. Only when no level has one does it
// look deeper, and with two there it cannot tell which one the people would be approving: the approval fails, and both
// count as bound by it, so neither may run on the strength of a failure that named neither.
func Candidates(top *plan.Plan, approvalPath, binds string) []string {
	levels := Levels(top, approvalPath)
	for _, prefix := range levels {
		if exact := plan.Join(prefix, binds); isWrite(StepAt(top, exact)) {
			return []string{exact}
		}
	}
	for _, prefix := range levels {
		if nested := nestedUnder(top, prefix, binds); len(nested) > 0 {
			return nested
		}
	}
	return nil
}

// Approvals lists every approval step in the plan that binds a write path.
func Approvals(top *plan.Plan, writePath string) []string {
	found := []string{}
	plan.Walk(top, func(path string, s *plan.Step) {
		if s.Kind == plan.KindApproval && s.Binds != "" && slices.Contains(Candidates(top, path, s.Binds), writePath) {
			found = append(found, path)
		}
	})
	return found
}

func isWrite(s *plan.Step) bool {
	return s != nil && s.Kind == plan.KindTool && s.Access == plan.AccessWrite
}

func isAgent(top *plan.Plan, path string) bool {
	s := StepAt(top, path)
	return s != nil && s.Kind == plan.KindAgent
}

// nestedUnder finds the writes by this id below a level, leaving out what lies inside a sub-agent.
func nestedUnder(top *plan.Plan, prefix, id string) []string {
	found := []string{}
	plan.Walk(top, func(path string, s *plan.Step) {
		under := prefix == "" || strings.HasPrefix(path, prefix+".")
		if s.ID == id && isWrite(s) && under && !insideAgent(top, prefix, path) {
			found = append(found, path)
		}
	})
	return found
}

func insideAgent(top *plan.Plan, prefix, path string) bool {
	for at := Parent(path); at != prefix && at != ""; at = Parent(at) {
		if isAgent(top, at) {
			return true
		}
	}
	return false
}
