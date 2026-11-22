package signals

import (
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// IssueName names a group of signals by their kind and what they share: the code, else the step.
func IssueName(s learning.Signal) string {
	switch {
	case s.Code != "":
		return string(s.Kind) + ":" + s.Code
	case s.Step != "":
		return string(s.Kind) + ":" + s.Step
	}
	return string(s.Kind)
}

type grouping struct {
	issues map[string]*learning.Issue
}

func newGrouping() *grouping {
	return &grouping{issues: map[string]*learning.Issue{}}
}

func (g *grouping) add(s learning.Signal) {
	name := IssueName(s)
	issue, found := g.issues[name]
	if !found {
		issue = &learning.Issue{Agent: s.Agent, Name: name, Kind: s.Kind}
		g.issues[name] = issue
	}
	issue.Count++
	if len(issue.Runs) < EvidenceRuns && !slices.Contains(issue.Runs, s.Run) {
		issue.Runs = append(issue.Runs, s.Run)
	}
}

func (g *grouping) list() []learning.Issue {
	issues := make([]learning.Issue, 0, len(g.issues))
	for _, issue := range g.issues {
		issues = append(issues, *issue)
	}
	slices.SortFunc(issues, func(a, b learning.Issue) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(a.Name, b.Name)
	})
	return issues
}

// Group groups signals into named issues, the most frequent first.
func Group(found []learning.Signal) []learning.Issue {
	g := newGrouping()
	for _, s := range found {
		g.add(s)
	}
	return g.list()
}
