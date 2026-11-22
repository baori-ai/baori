package fleet

import (
	"math"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Scope is what agents must share to be affected by the same lesson, by dimension.
type Scope struct {
	Tools     []string
	StepKinds []string
	Knowledge []string
	Subjects  []string
}

// Found is a lesson one agent learned and the profile of that agent.
type Found struct {
	Lesson  learning.Lesson
	Profile Profile
}

// Pattern is one lesson found by one or several agents.
type Pattern struct {
	Key        string
	Kind       learning.Kind
	Target     string
	Reason     string
	Agents     []string
	Confidence float64
	Lesson     learning.Lesson
	Profiles   []Profile
}

func keyOf(l learning.Lesson) string {
	return string(l.Kind) + "|" + l.Target + "|" + l.Evidence.Reason
}

// Consolidate groups what the agents learned into patterns and ranks a pattern several agents found above one
// agent's; the same count ranks by confidence, then by key.
func Consolidate(found []Found) []Pattern {
	byKey := map[string]*Pattern{}
	for _, f := range found {
		key := keyOf(f.Lesson)
		p := byKey[key]
		if p == nil {
			p = &Pattern{
				Key: key, Kind: f.Lesson.Kind, Target: f.Lesson.Target, Reason: f.Lesson.Evidence.Reason,
				Lesson: f.Lesson,
			}
			byKey[key] = p
		}
		if !slices.Contains(p.Agents, f.Lesson.Agent) {
			p.Agents = append(p.Agents, f.Lesson.Agent)
			p.Profiles = append(p.Profiles, f.Profile)
		}
		if f.Lesson.Confidence > p.Confidence {
			p.Confidence, p.Lesson = f.Lesson.Confidence, f.Lesson
		}
	}
	patterns := make([]Pattern, 0, len(byKey))
	for _, p := range byKey {
		slices.Sort(p.Agents)
		patterns = append(patterns, *p)
	}
	slices.SortFunc(patterns, func(a, b Pattern) int {
		switch {
		case len(a.Agents) != len(b.Agents):
			return len(b.Agents) - len(a.Agents)
		case a.Confidence != b.Confidence:
			if a.Confidence > b.Confidence {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Key, b.Key)
	})
	return patterns
}

func common(lists ...[]string) []string {
	if len(lists) == 0 {
		return nil
	}
	shared := slices.Clone(lists[0])
	for _, list := range lists[1:] {
		shared = slices.DeleteFunc(shared, func(item string) bool { return !slices.Contains(list, item) })
	}
	return shared
}

// ScopeOf is what the agents of a pattern share: the tools, step kinds, knowledge and subjects every one of them has.
func ScopeOf(profiles []Profile) Scope {
	var tools, kinds, knowledge, subjects [][]string
	for _, p := range profiles {
		tools, kinds = append(tools, p.Tools), append(kinds, p.StepKinds)
		knowledge, subjects = append(knowledge, p.Knowledge), append(subjects, p.Subjects)
	}
	return Scope{
		Tools: common(tools...), StepKinds: common(kinds...), Knowledge: common(knowledge...),
		Subjects: common(subjects...),
	}
}

func holdsAll(have, need []string) bool {
	return len(need) > 0 && !slices.ContainsFunc(need, func(item string) bool { return !slices.Contains(have, item) })
}

func (s Scope) matches(p Profile) bool {
	return holdsAll(p.Tools, s.Tools) || holdsAll(p.Knowledge, s.Knowledge) || holdsAll(p.Subjects, s.Subjects) ||
		holdsAll(p.StepKinds, s.StepKinds) && len(s.Tools)+len(s.Knowledge)+len(s.Subjects) == 0
}

// Matched gives one lesson per other agent of the business that shares the pattern's scope, copied from the pattern's
// best lesson with no id and no fingerprint until it is proposed, and a confidence raised by every agent that found
// it. An agent that found the pattern already gets none.
func Matched(p Pattern, all []Profile) []learning.Lesson {
	scope := ScopeOf(p.Profiles)
	matched := []learning.Lesson{}
	for _, profile := range all {
		if slices.Contains(p.Agents, profile.Agent) || !scope.matches(profile) {
			continue
		}
		copied := p.Lesson
		copied.ID, copied.Fingerprint, copied.State, copied.Approval, copied.Proof = "", "", "", "", nil
		copied.Agent = profile.Agent
		copied.Confidence = math.Round(min(p.Confidence+0.05*float64(len(p.Agents)), 0.95)*100) / 100
		matched = append(matched, copied)
	}
	slices.SortFunc(matched, func(a, b learning.Lesson) int { return strings.Compare(a.Agent, b.Agent) })
	return matched
}
