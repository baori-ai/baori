package plan

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SiblingRead gives the sentence for the first step that reads a sibling's output inside one parallel group, or "" when
// none does. A step cannot know a sibling has finished, so its read would see a value or not by timing alone. The same
// sentence comes from the compiler (sibling-read), since a hand-written plan never passes through it.
//
// It does not use Walk, which descends into a sub-agent's plan: a sub-agent has its own context, so it gives its own id
// only, its own reads count and its inner ones do not. Each parallel inside its plan is judged in that plan's context.
func SiblingRead(p *Plan) string {
	return siblingAmong(p.Steps)
}

func siblingAmong(steps []Step) string {
	for i := range steps {
		if sentence := siblingUnder(&steps[i]); sentence != "" {
			return sentence
		}
	}
	return ""
}

// siblingUnder looks inside a step first, so the innermost parallel holding both steps is the one named.
func siblingUnder(s *Step) string {
	if sentence := siblingAmong(childSteps(s)); sentence != "" {
		return sentence
	}
	if s.Plan != nil {
		if sentence := siblingAmong(s.Plan.Steps); sentence != "" {
			return sentence
		}
	}
	if s.Kind != KindParallel {
		return ""
	}
	for i := range s.Steps {
		if sentence := readAcross(&s.Steps[i], keysBesides(s.Steps, i), s.ID); sentence != "" {
			return sentence
		}
	}
	return ""
}

// childSteps gives what runs inside a step in the same context: its steps and its fallback.
func childSteps(s *Step) []Step {
	if s.OrUse == nil {
		return s.Steps
	}
	return append([]Step{*s.OrUse}, s.Steps...)
}

func keysBesides(children []Step, reader int) map[string]bool {
	keys := map[string]bool{}
	for i := range children {
		if i != reader {
			for _, key := range keysOf(&children[i]) {
				keys[key] = true
			}
		}
	}
	return keys
}

func keysOf(s *Step) []string {
	keys := []string{s.ID}
	inside := childSteps(s)
	for i := range inside {
		keys = append(keys, keysOf(&inside[i])...)
	}
	return keys
}

// readAcross walks one child's subtree in plan order. A step whose reads are not fully declared cannot be judged, so it
// is refused here too.
func readAcross(s *Step, others map[string]bool, group string) string {
	if s.ReadsPartial {
		return fmt.Sprintf("%s may read more than it declares inside the %s group; "+
			"declare its reads or move it after the group", SentenceName(s.ID), group)
	}
	for _, read := range declaredReads(s) {
		head, _, _ := strings.Cut(read, ".")
		if others[head] {
			return fmt.Sprintf("%s reads %s inside the %s group; move it after the group", SentenceName(s.ID), head, group)
		}
	}
	inside := childSteps(s)
	for i := range inside {
		if sentence := readAcross(&inside[i], others, group); sentence != "" {
			return sentence
		}
	}
	return ""
}

func declaredReads(s *Step) []string {
	reads := slices.Concat(s.Reads, s.Unique, s.Shows)
	if s.Condition != nil {
		reads = append(reads, s.Condition.Reads...)
	}
	if s.Condition != nil && s.Condition.Check != nil {
		reads = append(reads, s.Condition.Check.Read)
	}
	return reads
}

// SentenceName gives a step id the way a sentence opens with it: largeRefund reads as LargeRefund.
func SentenceName(id string) string {
	first, size := utf8.DecodeRuneInString(id)
	return string(unicode.ToUpper(first)) + id[size:]
}
