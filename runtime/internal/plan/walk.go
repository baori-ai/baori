package plan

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
