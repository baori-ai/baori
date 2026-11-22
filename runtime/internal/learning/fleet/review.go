package fleet

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/lessons"
)

// The thresholds of the review.
const (
	// ImproveBelow is the share of runs that ended well under which an agent is worth improving.
	ImproveBelow = 0.9
	// MinRuns is how many runs an agent needs in the window to be judged to improve.
	MinRuns = 10
	// IdleRuns is the most runs an agent may have had in the window to be offered for removal.
	IdleRuns = 2
	// CreateSignals is how many out-of-scope signals across the fleet are worth a new agent.
	CreateSignals = 5
	// SplitTools is how many tools an agent may call before it is offered for splitting.
	SplitTools = 12
	// MergeOverlap is the share of tools two agents must share to be offered for merging.
	MergeOverlap = 0.8
)

// Proposal is one change to the fleet, ranked by its expected gain: the runs of the window it would touch.
type Proposal struct {
	Kind      learning.Kind
	Agents    []string
	Why       string
	Gain      float64
	DependsOn []string
}

// NumbersSource reads the weekly rows of every agent of a tenant from a week on in one query.
type NumbersSource interface {
	Fleet(ctx context.Context, tenant, fromWeek string) ([]learning.Numbers, error)
}

// OpenSource reads every open lesson of a tenant in one query.
type OpenSource interface {
	OpenLessons(ctx context.Context, tenant string) ([]learning.Lesson, error)
}

// Reviewer reviews the fleet of one business.
type Reviewer struct {
	Numbers  NumbersSource
	Open     OpenSource
	Profiles ProfileSource
	Top      int
}

// Review is the top proposals and whether any agent's numbers were partial.
type Review struct {
	Top     []Proposal
	Partial bool
}

type total struct {
	runs, succeeded, outOfScope int
	partial                     bool
}

func totals(rows []learning.Numbers) (map[string]*total, bool) {
	by := map[string]*total{}
	partial := false
	for _, row := range rows {
		t := by[row.Agent]
		if t == nil {
			t = &total{}
			by[row.Agent] = t
		}
		t.runs += row.Runs
		t.succeeded += row.Succeeded
		t.outOfScope += row.Signals[learning.SignalOutOfScope]
		t.partial = t.partial || row.Partial
		partial = partial || row.Partial
	}
	return by, partial
}

func names(by map[string]*total) []string {
	agents := make([]string, 0, len(by))
	for agent := range by {
		agents = append(agents, agent)
	}
	slices.Sort(agents)
	return agents
}

func dependents(profiles []Profile, agent string) []string {
	found := []string{}
	for _, p := range profiles {
		if slices.Contains(p.Calls, agent) {
			found = append(found, p.Agent)
		}
	}
	return found
}

func candidates(by map[string]*total, profiles []Profile) []Proposal {
	found := []Proposal{}
	create := Proposal{Kind: learning.KindCreate}
	for _, agent := range names(by) {
		t := by[agent]
		if t.runs >= MinRuns && float64(t.succeeded)/float64(t.runs) < ImproveBelow {
			found = append(found, Proposal{
				Kind: learning.KindImprove, Agents: []string{agent}, Gain: float64(t.runs - t.succeeded),
				Why: fmt.Sprintf("%d of %d runs did not end well", t.runs-t.succeeded, t.runs),
			})
		}
		if t.runs <= IdleRuns {
			found = append(found, Proposal{
				Kind: learning.KindRemove, Agents: []string{agent}, Gain: float64(t.runs),
				Why: fmt.Sprintf("only %d runs in the window", t.runs), DependsOn: dependents(profiles, agent),
			})
		}
		if t.outOfScope > 0 {
			create.Agents, create.Gain = append(create.Agents, agent), create.Gain+float64(t.outOfScope)
		}
	}
	if create.Gain >= CreateSignals {
		create.Why = fmt.Sprintf("%d questions were outside what any of these agents does", int(create.Gain))
		found = append(found, create)
	}
	return found
}

func overlap(a, b []string) float64 {
	shared := len(common(a, b))
	most := max(len(a), len(b))
	if most == 0 {
		return 0
	}
	return float64(shared) / float64(most)
}

func mergeSplit(by map[string]*total, profiles []Profile) []Proposal {
	found := []Proposal{}
	for i, a := range profiles {
		if len(a.Tools) > SplitTools && by[a.Agent] != nil {
			found = append(found, Proposal{
				Kind: learning.KindMergeSplit, Agents: []string{a.Agent},
				Gain: float64(by[a.Agent].runs) / 2, Why: fmt.Sprintf("it calls %d tools, split it", len(a.Tools)),
			})
		}
		for _, b := range profiles[i+1:] {
			if len(a.Tools) > 0 && overlap(a.Tools, b.Tools) >= MergeOverlap && by[a.Agent] != nil && by[b.Agent] != nil {
				found = append(found, Proposal{
					Kind: learning.KindMergeSplit, Agents: []string{a.Agent, b.Agent},
					Gain: float64(min(by[a.Agent].runs, by[b.Agent].runs)), Why: "they call almost the same tools, merge them",
				})
			}
		}
	}
	return found
}

func negated(text string) (string, bool) {
	words := lessons.Words(text)
	for _, mark := range []string{"never ", "do not ", "don't ", "must not "} {
		if rest, found := strings.CutPrefix(words, mark); found {
			return rest, true
		}
	}
	return strings.TrimPrefix(words, "always "), false
}

func against(open []learning.Lesson) []Proposal {
	found := []Proposal{}
	for i, a := range open {
		for _, b := range open[i+1:] {
			bodyA, notA := negated(a.Text)
			bodyB, notB := negated(b.Text)
			if a.Target != b.Target || bodyA != bodyB {
				continue
			}
			kind, why := learning.KindDuplicate, "two lessons say the same"
			if notA != notB {
				kind, why = learning.KindContradiction, "two lessons say the opposite"
			}
			found = append(found, Proposal{
				Kind: kind, Agents: []string{a.Agent, b.Agent}, Why: why,
				Gain: max(a.Evidence.Data["count"], 1) + max(b.Evidence.Data["count"], 1),
			})
		}
	}
	return found
}

func (r Reviewer) top() int {
	if r.Top <= 0 {
		return learning.DefaultFleetTop
	}
	return r.Top
}

// Run reviews the fleet from the weekly rows from a week on, the open lessons and the profiles, and gives the top
// proposals by expected gain, the same gain by kind and then by agent.
func (r Reviewer) Run(ctx context.Context, tenant, fromWeek string) (Review, error) {
	rows, err := r.Numbers.Fleet(ctx, tenant, fromWeek)
	if err != nil {
		return Review{}, fmt.Errorf("reading the weekly rows of the fleet: %w", err)
	}
	open, err := r.Open.OpenLessons(ctx, tenant)
	if err != nil {
		return Review{}, fmt.Errorf("reading the open lessons: %w", err)
	}
	profiles, err := r.Profiles.Profiles(ctx, tenant)
	if err != nil {
		return Review{}, fmt.Errorf("reading the agents' plans: %w", err)
	}
	by, partial := totals(rows)
	all := append(candidates(by, profiles), mergeSplit(by, profiles)...)
	all = append(all, against(open)...)
	slices.SortFunc(all, func(a, b Proposal) int {
		return cmp.Or(cmp.Compare(b.Gain, a.Gain), strings.Compare(string(a.Kind), string(b.Kind)),
			strings.Compare(strings.Join(a.Agents, ","), strings.Join(b.Agents, ",")))
	})
	return Review{Top: all[:min(len(all), r.top())], Partial: partial}, nil
}
