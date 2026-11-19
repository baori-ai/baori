package plan

import "regexp"

// itemSegment is the item key part of a step path inside a loop: checked/s1.check runs step check for item s1.
var itemSegment = regexp.MustCompile(`/[^/.]*`)

// StepPathOf is the plan path of a step path a run records: inside a loop the item keys are left out, so
// checked/s1.check is the step checked.check of the plan.
func StepPathOf(path string) string {
	return itemSegment.ReplaceAllString(path, "")
}

// Join builds a dotted step path.
func Join(prefix, id string) string {
	if prefix == "" {
		return id
	}
	return prefix + "." + id
}

// Walk calls visit for every step in the plan with its dotted path, fallbacks and sub-agent plans included.
func Walk(p *Plan, visit func(path string, s *Step)) {
	walkSteps("", p.Steps, visit)
}

func walkSteps(prefix string, steps []Step, visit func(path string, s *Step)) {
	for i := range steps {
		walkStep(prefix, &steps[i], visit)
	}
}

func walkStep(prefix string, s *Step, visit func(path string, s *Step)) {
	path := Join(prefix, s.ID)
	visit(path, s)
	if s.OrUse != nil {
		walkStep(path, s.OrUse, visit)
	}
	walkSteps(path, s.Steps, visit)
	if s.Plan != nil {
		walkSteps(path, s.Plan.Steps, visit)
	}
}
