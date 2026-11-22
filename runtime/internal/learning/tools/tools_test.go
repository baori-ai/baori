package tools_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/cases"
	"github.com/baori-ai/baori/runtime/internal/learning/fleet"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/lessons"
	"github.com/baori-ai/baori/runtime/internal/learning/signals"
	"github.com/baori-ai/baori/runtime/internal/learning/signals/signalstest"
	"github.com/baori-ai/baori/runtime/internal/learning/tools"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	tenant       = "acme"
	refund       = "refund"
	ordersGet    = "orders.get"
	roleApprover = "approver"
	nameNumbers  = "agent.numbers"
	keyAgent     = "agent"
	nameMap      = "fleet.map"
	nameCases    = "runs.cases"
	nameSignals  = "runs.signals"
)

func monday() time.Time { return time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC) }

type fleetNumbers struct{ learning.LessonStore }

func (f fleetNumbers) Fleet(ctx context.Context, tenant, _ string) ([]learning.Numbers, error) {
	return f.Numbers(ctx, tenant, refund, 4)
}

func (f fleetNumbers) OpenLessons(ctx context.Context, tenant string) ([]learning.Lesson, error) {
	return f.Open(ctx, tenant, refund)
}

type planned struct{ runs learning.RunSource }

func (p planned) Profiles(ctx context.Context, tenant string) ([]fleet.Profile, error) {
	return fleet.RunProfiles{Runs: p.runs, Agents: func(context.Context, string) ([]string, error) {
		return []string{refund}, nil
	}}.Profiles(ctx, tenant)
}

func approvals(who string) []store.StepResult {
	return []store.StepResult{{Path: "approve", Status: events.StatusDone, Answered: &store.Approval{
		Answers: []store.Answer{{Slot: roleApprover, By: who}, {Slot: roleApprover, By: who + "2"}},
	}}}
}

func seed(runs *signalstest.Runs) {
	raw := signalstest.PlanOf(refund, plan.Step{ID: "lookup", Kind: plan.KindTool, Tool: ordersGet},
		plan.Step{ID: "approve", Kind: plan.KindApproval})
	for i, who := range []string{"a", "b", "c", "d"} {
		at := monday().Add(-time.Duration(i+1) * time.Hour)
		runs.Add(refund, signalstest.Spec{
			ID: "run_" + who, Tenant: tenant, Status: store.RunCompleted, Created: at,
			Finished: at.Add(time.Second), Plan: raw, Steps: approvals(who), Input: map[string]any{"n": i},
		})
	}
	runs.Add(refund, signalstest.Spec{
		ID: "run_other", Tenant: "rival", Status: store.RunFailed, Code: "boom",
		Created: monday().Add(-time.Minute), Finished: monday(), Plan: raw,
	})
}

func rig(t *testing.T) (*builtin.Registry, learning.LessonStore) {
	t.Helper()
	runs, lessonStore, kept := signalstest.New(), learningtest.NewLessons(), learningtest.NewCases()
	seed(runs)
	both := fleetNumbers{lessonStore}
	deps := tools.Deps{
		Scanner: &signals.Scanner{Runs: runs, Store: lessonStore, Keeper: &cases.Keeper{Store: kept}, Clock: monday},
		Cases:   kept, Lessons: lessonStore,
		Proposer: &lessons.Proposer{Store: lessonStore, Names: lessons.RunNames{Runs: runs}, Clock: monday},
		Reviewer: fleet.Reviewer{Numbers: both, Open: both, Profiles: planned{runs}},
		Open:     both, Profiles: planned{runs},
		Settings: func(context.Context, string) learning.Settings {
			return learning.Settings{
				BudgetShare: 0.1, AnomalyFactor: 2, Weeks: 4,
				Surprising: map[string]learning.Surprising{refund: {AnomalyFactor: 3}},
			}
		},
		Capacity: func(context.Context, string, string) int { return 1000 }, Clock: monday,
	}
	registry := builtin.New()
	if err := tools.Register(registry, deps); err != nil {
		t.Fatal(err)
	}
	return registry, lessonStore
}

func call(t *testing.T, r *builtin.Registry, agent, tenant, name string, input any) (map[string]any, error) {
	t.Helper()
	ctx := builtin.WithCaller(context.Background(), builtin.Caller{Tenant: tenant, Agent: agent, Run: "run_momo"})
	out, err := r.Call(ctx, connections.Tool{Connection: builtin.Connection, Name: name}, input)
	if err != nil {
		return nil, err
	}
	data, _ := json.Marshal(out)
	var plain map[string]any
	_ = json.Unmarshal(data, &plain)
	return plain, nil
}

func asMomo(t *testing.T, r *builtin.Registry, tenant, name string, input any) map[string]any {
	t.Helper()
	out, err := call(t, r, tools.Momo, tenant, name, input)
	if err != nil {
		t.Fatalf("%s gave %v", name, err)
	}
	return out
}

// @obligation AC-66
// TestOnlyMomoIsOfferedTheBaoriTools registers Momo's five tools, with their accesses, and offers them to the agent
// momo and to no customer agent.
func TestOnlyMomoIsOfferedTheBaoriTools(t *testing.T) {
	registry, _ := rig(t)
	names, access := []string{}, map[string]string{}
	for _, tool := range registry.Tools() {
		names = append(names, tool.Name)
		access[tool.Name] = tool.Access
	}
	if want := []string{nameNumbers, nameMap, "lessons.propose", nameCases, nameSignals}; !slices.Equal(names, want) {
		t.Fatalf("the tools were %v, want %v", names, want)
	}
	if access["lessons.propose"] != builtin.AccessWrite || access[nameSignals] != builtin.AccessRead {
		t.Errorf("the accesses were %v", access)
	}
	for _, name := range names {
		if _, err := call(t, registry, refund, tenant, name, map[string]any{}); !errors.Is(err, builtin.ErrNotOffered) {
			t.Errorf("a customer agent calling %s gave %v", name, err)
		}
	}
}

// @obligation AC-66
// TestBaoriToolsAreMomosOnly scopes every read of Momo to the tenant of the calling run: another business's runs are
// never in a scan, and its numbers are kept apart.
func TestBaoriToolsAreMomosOnly(t *testing.T) {
	registry, _ := rig(t)
	scan := map[string]any{keyAgent: refund}
	if mine := asMomo(t, registry, tenant, nameSignals, scan); mine["runs"] != float64(4) || mine["partial"] != false {
		t.Errorf("the scan of the tenant gave %v", mine)
	}
	if rival := asMomo(t, registry, "rival", nameSignals, scan); rival["runs"] != float64(1) {
		t.Errorf("the other tenant's scan gave %v", rival)
	}
	weeks := map[string]any{keyAgent: refund, "weeks": 2}
	if rows := asMomo(t, registry, tenant, nameNumbers, weeks); len(rows["rows"].([]any)) != 1 {
		t.Errorf("the numbers were %v", rows)
	}
	if none := asMomo(t, registry, "unknown", nameNumbers, weeks); len(none["rows"].([]any)) != 0 {
		t.Errorf("a tenant with no scan read the numbers of another: %v", none)
	}
}

func proposal() map[string]any {
	return map[string]any{
		keyAgent: refund, "kind": "knowledge", "path": "data", "text": "Refunds take 14 days.",
		"target": "policies", "expects": "works", "evidence": map[string]any{
			"reason":    "approver-changed",
			"rationale": "r", "runs": []string{"run_a"}, "roles": []map[string]any{{"role": roleApprover, "people": 2}},
			"data": map[string]any{"count": 4},
		},
	}
}

// @obligation AC-66
// TestMomoProposesThroughTheToolAndIsRefusedWhatMustBeRefused keeps a proposal, and refuses a second open one and a
// widening one.
func TestMomoProposesThroughTheToolAndIsRefusedWhatMustBeRefused(t *testing.T) {
	registry, lessonStore := rig(t)
	made := asMomo(t, registry, tenant, "lessons.propose", proposal())
	if made["state"] != "proposed" || !strings.HasPrefix(made["id"].(string), "L-") {
		t.Fatalf("the proposal gave %v", made)
	}
	_, err := call(t, registry, tools.Momo, tenant, "lessons.propose", proposal())
	if !errors.Is(err, learning.ErrOpenProposal) {
		t.Errorf("a second proposal gave %v", err)
	}
	widening := proposal()
	widening["text"] = "Raise the budget for refunds."
	if _, err := call(t, registry, tools.Momo, tenant, "lessons.propose", widening); !errors.Is(err, learning.ErrWidens) {
		t.Errorf("a widening proposal gave %v", err)
	}
	if open, _ := lessonStore.Open(context.Background(), tenant, refund); len(open) != 1 {
		t.Errorf("%d proposals are open", len(open))
	}
}

// @obligation AC-66
// TestMomoReadsCasesAndTheFleetAndTakesOnlyWhatTheToolsDefine reads the cases and the fleet map and refuses an input
// with a field the tool does not know.
func TestMomoReadsCasesAndTheFleetAndTakesOnlyWhatTheToolsDefine(t *testing.T) {
	registry, _ := rig(t)
	asMomo(t, registry, tenant, nameSignals, map[string]any{keyAgent: refund})
	kept := asMomo(t, registry, tenant, nameCases, map[string]any{keyAgent: refund, "limit": 5})
	if len(kept["cases"].([]any)) != 0 {
		t.Errorf("the kept cases were %v", kept)
	}
	asMomo(t, registry, tenant, "lessons.propose", proposal())
	if mapped := asMomo(t, registry, tenant, nameMap, map[string]any{}); len(mapped["agents"].([]any)) != 1 ||
		len(mapped["matches"].([]any)) != 1 {
		t.Errorf("the fleet map was %v", mapped)
	}
	for _, name := range []string{nameSignals, nameCases, nameNumbers, "lessons.propose", nameMap} {
		if _, err := call(t, registry, tools.Momo, tenant, name, map[string]any{"unknown": 1}); err == nil {
			t.Errorf("%s took an input it does not know", name)
		}
	}
	if err := tools.Register(registry, tools.Deps{}); !errors.Is(err, builtin.ErrDuplicate) {
		t.Errorf("registering twice gave %v", err)
	}
}

var errBroken = errors.New("broken")

type brokenLessons struct{ learning.LessonStore }

func (brokenLessons) Cursor(context.Context, string, string) (string, time.Time, error) {
	return "", time.Time{}, errBroken
}

func (brokenLessons) Numbers(context.Context, string, string, int) ([]learning.Numbers, error) {
	return nil, errBroken
}

type brokenCases struct{ learning.CaseStore }

func (brokenCases) Cases(context.Context, string, string, string, int) ([]learning.Case, error) {
	return nil, errBroken
}

type brokenProfiles struct{}

func (brokenProfiles) Profiles(context.Context, string) ([]fleet.Profile, error) {
	return nil, errBroken
}

type brokenOpen struct{}

func (brokenOpen) OpenLessons(context.Context, string) ([]learning.Lesson, error) {
	return nil, errBroken
}

type siblings struct{}

func (siblings) Profiles(context.Context, string) ([]fleet.Profile, error) {
	shared := []string{ordersGet}
	return []fleet.Profile{{Agent: refund, Tools: shared}, {Agent: "sibling", Tools: shared}}, nil
}

func registryOf(t *testing.T, d tools.Deps) *builtin.Registry {
	t.Helper()
	d.Settings = func(context.Context, string) learning.Settings { return learning.Settings{} }
	d.Capacity = func(context.Context, string, string) int { return 1 }
	d.Clock = monday
	registry := builtin.New()
	if err := tools.Register(registry, d); err != nil {
		t.Fatal(err)
	}
	return registry
}

func brokenSources(t *testing.T, good learning.LessonStore) *builtin.Registry {
	t.Helper()
	return registryOf(t, tools.Deps{
		Scanner: &signals.Scanner{Runs: signalstest.New(), Store: brokenLessons{good}, Clock: monday},
		Cases:   brokenCases{}, Lessons: brokenLessons{good}, Profiles: brokenProfiles{}, Open: brokenOpen{},
		Reviewer: fleet.Reviewer{Numbers: fleetNumbers{good}, Open: brokenOpen{}, Profiles: brokenProfiles{}},
	})
}

// @obligation AC-66
// TestAToolNamesWhatItCouldNotRead returns the failure of each source a tool reads through.
func TestAToolNamesWhatItCouldNotRead(t *testing.T) {
	broken := brokenSources(t, learningtest.NewLessons())
	agent := map[string]any{keyAgent: refund}
	for name, input := range map[string]any{
		nameSignals: agent, nameCases: agent, nameNumbers: agent, nameMap: map[string]any{},
	} {
		if _, err := call(t, broken, tools.Momo, tenant, name, input); !errors.Is(err, errBroken) {
			t.Errorf("%s gave %v", name, err)
		}
	}
}

func siblingRig(t *testing.T, numbers fleet.NumbersSource) *builtin.Registry {
	t.Helper()
	good := learningtest.NewLessons()
	open := fleetNumbers{good}
	lesson := learning.Lesson{
		ID: "L-1", Agent: refund, Kind: learning.KindKnowledge, Target: "policies",
		State: learning.StateProposed, Fingerprint: "f", Evidence: learning.Evidence{Reason: "r"},
	}
	if err := good.Save(context.Background(), tenant, lesson); err != nil {
		t.Fatal(err)
	}
	return registryOf(t, tools.Deps{
		Profiles: siblings{}, Open: open,
		Reviewer: fleet.Reviewer{Numbers: numbers, Open: open, Profiles: siblings{}},
	})
}

// @obligation AC-66
// TestTheFleetMapMatchesALessonToASiblingAndNamesWhatItCouldNotRead gives the lesson to the agent that shares its
// tools, and the failure of the review and of the open lessons.
func TestTheFleetMapMatchesALessonToASiblingAndNamesWhatItCouldNotRead(t *testing.T) {
	out := asMomo(t, siblingRig(t, fleetNumbers{learningtest.NewLessons()}), tenant, nameMap, map[string]any{})
	matches := out["matches"].([]any)
	if len(matches) != 1 || matches[0].(map[string]any)["matched"].([]any)[0] != "sibling" {
		t.Errorf("the lesson matched %v", out)
	}
	if _, err := call(t, siblingRig(t, brokenNumbers{}), tools.Momo, tenant, nameMap, map[string]any{}); err == nil {
		t.Error("a review that could not read the numbers gave no error")
	}
	noLessons := registryOf(t, tools.Deps{Profiles: siblings{}, Open: brokenOpen{}})
	if _, err := call(t, noLessons, tools.Momo, tenant, nameMap, map[string]any{}); err == nil {
		t.Error("open lessons that could not be read gave no error")
	}
}

type brokenNumbers struct{}

func (brokenNumbers) Fleet(context.Context, string, string) ([]learning.Numbers, error) {
	return nil, errBroken
}
