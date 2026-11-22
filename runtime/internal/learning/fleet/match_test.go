package fleet_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/fleet"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/lessons"
	"github.com/baori-ai/baori/runtime/internal/learning/signals/signalstest"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	tenant    = "acme"
	policies  = "policies"
	ordersGet = "orders.get"
)

func monday() time.Time { return time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC) }

func lessonFor(agent, target, reason string, confidence float64) learning.Lesson {
	return learning.Lesson{
		Agent: agent, Kind: learning.KindKnowledge, Path: learning.PathData, Target: target,
		Text: "Digital goods are refunded within 14 days.", Expects: learning.MeasureWorks, Confidence: confidence,
		Evidence: learning.Evidence{Reason: reason, Runs: []string{"r1", "r2"}, Roles: []learning.RoleCount{}},
	}
}

func profile(agent string, tools, knowledge []string) fleet.Profile {
	return fleet.Profile{Agent: agent, Tools: tools, Knowledge: knowledge, StepKinds: []string{"ai", "tool"}}
}

func business() map[string]fleet.Profile {
	shared, kb := []string{ordersGet}, []string{policies}
	return map[string]fleet.Profile{
		"a1": profile("a1", shared, kb), "a2": profile("a2", shared, kb), "a3": profile("a3", shared, kb),
		"b1": profile("b1", []string{"crm.find"}, nil), "c1": profile("c1", shared, nil),
		"c2": profile("c2", []string{"crm.find"}, nil), "c3": profile("c3", []string{"mail.send"}, kb),
	}
}

func findings(profiles map[string]fleet.Profile) []fleet.Found {
	var found []fleet.Found
	for _, agent := range []string{"a1", "a2", "a3"} {
		found = append(found, fleet.Found{
			Lesson:  lessonFor(agent, policies, "approver-changed", 0.6),
			Profile: profiles[agent],
		})
	}
	return append(found, fleet.Found{Lesson: lessonFor("b1", "sales", "failure", 0.9), Profile: profiles["b1"]},
		fleet.Found{Lesson: lessonFor("a1", policies, "approver-changed", 0.7), Profile: profiles["a1"]})
}

func agentsOf(drafts []learning.Lesson) []string {
	agents := []string{}
	for _, l := range drafts {
		agents = append(agents, l.Agent)
	}
	return agents
}

// @obligation AC-64
// TestConsolidationRanksWhatSeveralAgentsFoundFirst ranks a lesson three agents learned above one only one learned.
func TestConsolidationRanksWhatSeveralAgentsFoundFirst(t *testing.T) {
	patterns := fleet.Consolidate(findings(business()))
	if len(patterns) != 2 || len(patterns[0].Agents) != 3 || len(patterns[1].Agents) != 1 ||
		patterns[0].Confidence != 0.7 {
		t.Fatalf("the patterns were %+v", patterns)
	}
	if scope := fleet.ScopeOf(nil); len(scope.Tools) != 0 {
		t.Error("no agents gave a scope")
	}
}

func expectProposable(t *testing.T, matched []learning.Lesson) {
	t.Helper()
	proposer := &lessons.Proposer{Store: learningtest.NewLessons(), Clock: monday}
	for _, l := range matched {
		if l.ID != "" || l.Fingerprint != "" || l.State != "" || l.Confidence <= 0.6 {
			t.Errorf("a matched lesson was not a fresh draft: %+v", l)
		}
		if _, err := proposer.Propose(context.Background(), tenant, l); err != nil {
			t.Errorf("the matched lesson of %s was refused: %v", l.Agent, err)
		}
	}
}

// @obligation AC-64
// TestConsolidationAndMatchingAreCode matches the lesson three agents learned by code to every other agent that shares
// the tools, knowledge or subjects, one proposal per affected agent, each proposed once with its own fingerprint.
func TestConsolidationAndMatchingAreCode(t *testing.T) {
	profiles := business()
	all := []fleet.Profile{}
	for _, p := range profiles {
		all = append(all, p)
	}
	patterns := fleet.Consolidate(findings(profiles))
	matched := fleet.Matched(patterns[0], all)
	if want := []string{"c1", "c3"}; !slices.Equal(agentsOf(matched), want) {
		t.Fatalf("the lesson matched %v, want %v", agentsOf(matched), want)
	}
	expectProposable(t, matched)
	expectEdgeMatches(t, patterns, all)
}

func expectEdgeMatches(t *testing.T, patterns []fleet.Pattern, all []fleet.Profile) {
	t.Helper()
	if len(fleet.Matched(patterns[1], all)) != 1 || len(fleet.Matched(fleet.Pattern{Agents: []string{"x"}}, all)) != 0 {
		t.Error("the single agent's lesson or a pattern with no scope matched the wrong agents")
	}
}

func refundPlan() []byte {
	return signalstest.PlanOf("refund",
		plan.Step{ID: "lookup", Kind: plan.KindTool, Tool: ordersGet},
		plan.Step{ID: "kb", Kind: plan.KindKnowledge, Set: policies},
		plan.Step{ID: "mem", Kind: plan.KindMemory, SubjectKind: "customer"},
		plan.Step{ID: "sub", Kind: plan.KindAgent, Agent: "verify"})
}

// @obligation AC-64
// TestAProfileIsReadFromThePlan reads tools, kinds, knowledge, subjects and sub-agents from a plan.
func TestAProfileIsReadFromThePlan(t *testing.T) {
	p := fleet.ProfileOf("refund", refundPlan())
	if !slices.Equal(p.Tools, []string{ordersGet}) || !slices.Equal(p.Knowledge, []string{policies}) ||
		!slices.Equal(p.Subjects, []string{"customer"}) || !slices.Equal(p.Calls, []string{"verify"}) ||
		len(p.StepKinds) != 4 {
		t.Errorf("the profile was %+v", p)
	}
	if bad := fleet.ProfileOf("x", []byte("nope")); bad.Agent != "x" || len(bad.Tools) != 0 {
		t.Errorf("an unreadable plan gave %+v", bad)
	}
}

func toolCounts(t *testing.T, tenantName string) []int {
	t.Helper()
	runs := signalstest.New()
	for agent, owner := range map[string]string{"refund": tenant, "theirs": "rival", "legacy": ""} {
		runs.Add(agent, signalstest.Spec{
			ID: agent + "-run", Tenant: owner, Status: store.RunCompleted,
			Created: monday(), Plan: refundPlan(),
		})
	}
	source := fleet.RunProfiles{Runs: runs, Agents: func(context.Context, string) ([]string, error) {
		return []string{"refund", "theirs", "legacy", "silent"}, nil
	}}
	got, err := source.Profiles(context.Background(), tenantName)
	if err != nil || len(got) != 4 {
		t.Fatalf("the profiles were %+v, %v", got, err)
	}
	counts := []int{}
	for _, p := range got {
		counts = append(counts, len(p.Tools))
	}
	return counts
}

// @obligation AC-64
// TestProfilesAreReadOnlyFromTheTenantsOwnRuns gives an empty profile for an agent whose latest run belongs to another
// business, and reads a run of the default tenant only for it.
func TestProfilesAreReadOnlyFromTheTenantsOwnRuns(t *testing.T) {
	if got := toolCounts(t, tenant); !slices.Equal(got, []int{1, 0, 0, 0}) {
		t.Errorf("the tenant's tool counts were %v", got)
	}
	if got := toolCounts(t, "default"); !slices.Equal(got, []int{0, 0, 1, 0}) {
		t.Errorf("the default tenant's tool counts were %v", got)
	}
	broken := fleet.RunProfiles{Agents: func(context.Context, string) ([]string, error) { return nil, context.Canceled }}
	if _, err := broken.Profiles(context.Background(), tenant); err == nil {
		t.Error("an agent list that failed gave no error")
	}
}
