// Package fleet is Momo's view across the agents of one business, all in code: it matches a lesson one agent learned
// to the other agents that share its tools, step kinds, knowledge or subjects, ranks a pattern several agents found
// above one agent's, and reviews the whole fleet from the weekly rows of every agent, read in one query and never one
// per agent, giving the top proposals to improve, create, remove, merge or split, with contradictions and duplicates
// among the open lessons. Nothing here reaches across a tenant: every source is asked for one tenant's agents.
package fleet

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Profile is what an agent is made of, read from its plan: the tools it calls, the kinds of step it has, the
// knowledge sets it reads, the subjects it remembers and the agents it calls.
type Profile struct {
	Agent     string
	Tools     []string
	StepKinds []string
	Knowledge []string
	Subjects  []string
	Calls     []string
}

// ProfileSource gives the profiles of one tenant's agents.
type ProfileSource interface {
	Profiles(ctx context.Context, tenant string) ([]Profile, error)
}

func addOnce(list []string, item string) []string {
	if item == "" || slices.Contains(list, item) {
		return list
	}
	return append(list, item)
}

// ProfileOf reads a plan's profile; a plan that cannot be read gives an empty one.
func ProfileOf(agent string, raw []byte) Profile {
	p := Profile{Agent: agent}
	decoded, err := plan.Decode(bytes.NewReader(raw))
	if err != nil {
		return p
	}
	p.Knowledge = append(p.Knowledge, decoded.Knowledge...)
	p.Subjects = append(p.Subjects, decoded.Memory...)
	plan.Walk(decoded, func(_ string, s *plan.Step) {
		p.StepKinds = addOnce(p.StepKinds, s.Kind)
		switch s.Kind {
		case plan.KindTool:
			p.Tools = addOnce(p.Tools, s.Tool)
		case plan.KindAgent:
			p.Calls = addOnce(p.Calls, s.Agent)
		case plan.KindKnowledge:
			p.Knowledge = addOnce(p.Knowledge, s.Set)
		case plan.KindMemory:
			p.Subjects = addOnce(p.Subjects, s.SubjectKind)
		}
	})
	for _, list := range [][]string{p.Tools, p.StepKinds, p.Knowledge, p.Subjects, p.Calls} {
		slices.Sort(list)
	}
	return p
}

// RunProfiles is the ProfileSource over the run source: each named agent's plan is the plan its latest run ran.
type RunProfiles struct {
	Runs   learning.RunSource
	Agents func(ctx context.Context, tenant string) ([]string, error)
}

var _ ProfileSource = RunProfiles{}

// Profiles reads the plan of each agent's latest run.
func (r RunProfiles) Profiles(ctx context.Context, tenant string) ([]Profile, error) {
	names, err := r.Agents(ctx, tenant)
	if err != nil {
		return nil, fmt.Errorf("listing the agents: %w", err)
	}
	profiles := make([]Profile, 0, len(names))
	for _, name := range names {
		page, err := r.Runs.Finished(ctx, name, time.Time{}, "")
		if err != nil {
			return nil, fmt.Errorf("reading the latest run of %s: %w", name, err)
		}
		if len(page.Runs) == 0 {
			profiles = append(profiles, Profile{Agent: name})
			continue
		}
		run, _, err := r.Runs.Load(ctx, page.Runs[0].ID)
		if err != nil {
			return nil, fmt.Errorf("reading run %s: %w", page.Runs[0].ID, err)
		}
		if run.Tenant != "" && run.Tenant != tenant || run.Tenant == "" && tenant != "default" {
			profiles = append(profiles, Profile{Agent: name})
			continue
		}
		profiles = append(profiles, ProfileOf(name, run.Plan))
	}
	return profiles, nil
}
