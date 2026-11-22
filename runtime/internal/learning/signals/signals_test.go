package signals_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/signals"
	"github.com/baori-ai/baori/runtime/internal/learning/signals/signalstest"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	tenant       = "acme"
	refund       = "refund"
	stepCheck    = "check"
	stepDraft    = "draft"
	stepApprove  = "approve"
	roleApprover = "approver"
)

func monday() time.Time { return time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC) }

func refundPlan() []byte {
	return signalstest.PlanOf(refund,
		plan.Step{
			ID: "lookup", Kind: plan.KindTool, Tool: "orders.get",
			OrUse: &plan.Step{ID: "alt", Kind: plan.KindTool, Tool: "orders.find"},
		},
		plan.Step{ID: stepCheck, Kind: plan.KindGate},
		plan.Step{ID: stepDraft, Kind: plan.KindAI},
		plan.Step{ID: stepApprove, Kind: plan.KindApproval})
}

func spec(id string, mutate func(*signalstest.Spec)) signalstest.Spec {
	s := signalstest.Spec{
		ID: id, Tenant: tenant, Status: store.RunCompleted, Created: monday().Add(-time.Hour),
		Finished: monday().Add(-time.Hour + time.Second), Plan: refundPlan(),
	}
	if mutate != nil {
		mutate(&s)
	}
	return s
}

func answered(change map[string]any) store.StepResult {
	return store.StepResult{Path: stepApprove, Status: events.StatusDone, Answered: &store.Approval{
		Answers: []store.Answer{{Slot: roleApprover, By: "person-a", Change: change}, {Slot: roleApprover, By: "person-b"}},
	}}
}

func scanner(runs learning.RunSource, lessons learning.LessonStore) *signals.Scanner {
	return &signals.Scanner{Runs: runs, Store: lessons, Clock: monday}
}

func options() signals.Options {
	return signals.Options{Tenant: tenant, Agent: refund, Budget: signals.Budget{Share: 0.1, Capacity: 1000}}
}

func kinds(read signals.Read) []learning.SignalKind {
	found := []learning.SignalKind{}
	for _, s := range read.Signals {
		found = append(found, s.Kind)
	}
	return found
}

func surprises() map[string]struct {
	mutate func(*signalstest.Spec)
	want   []learning.SignalKind
} {
	type surprise = struct {
		mutate func(*signalstest.Spec)
		want   []learning.SignalKind
	}
	handed := func(change map[string]any) func(*signalstest.Spec) {
		return func(s *signalstest.Spec) { s.Steps = []store.StepResult{answered(change)} }
	}
	onlyStep := func(path, status string) func(*signalstest.Spec) {
		return func(s *signalstest.Spec) { s.Steps = []store.StepResult{{Path: path, Status: status}} }
	}
	return map[string]surprise{
		"failure": {
			func(s *signalstest.Spec) { s.Status, s.Code = store.RunFailed, "output_invalid" },
			[]learning.SignalKind{learning.SignalFailure},
		},
		"handover": {handed(nil), []learning.SignalKind{learning.SignalHandOver}},
		"fallback": {onlyStep("lookup.alt", events.StatusDone), []learning.SignalKind{learning.SignalFallback}},
		"changed": {
			handed(map[string]any{"amount": 5}),
			[]learning.SignalKind{learning.SignalHandOver, learning.SignalApproverChanged},
		},
		"check": {onlyStep(stepCheck, events.StatusFailed), []learning.SignalKind{learning.SignalFailedCheck}},
		"scope": {
			func(s *signalstest.Spec) { s.Code = signals.OutOfScopeCode },
			[]learning.SignalKind{learning.SignalOutOfScope},
		},
	}
}

func detected(s signalstest.Spec) signals.Read {
	row := store.RunRow{
		ID: s.ID, Agent: refund, Status: s.Status, ErrorCode: s.Code, Created: s.Created,
		Finished: s.Finished,
	}
	return signals.Detect(row, store.Run{ID: s.ID, Agent: refund, Plan: s.Plan, Status: s.Status}, s.Steps)
}

func issueNames(result signals.Result) []string {
	names := []string{}
	for _, issue := range result.Issues {
		names = append(names, issue.Name)
	}
	return names
}

func expectSignals(t *testing.T, name string, read signals.Read, want []learning.SignalKind) {
	t.Helper()
	if got := kinds(read); !slices.Equal(got, want) {
		t.Errorf("%s gave %v, want %v", name, got, want)
	}
	if well := name == "fallback" || name == "scope"; read.EndedWell != well {
		t.Errorf("%s ended well is %v, rule M-4 says %v", name, read.EndedWell, well)
	}
}

// @obligation AC-53
// TestEverySurpriseBecomesASignal reads a failure, a hand-over, a fallback, an approver who changed a value, a failed
// check and an out-of-scope question into their signals, and groups them into named issues in a scan, with no model.
func TestEverySurpriseBecomesASignal(t *testing.T) {
	runs, lessons := signalstest.New(), learningtest.NewLessons()
	all := surprises()
	for name, c := range all {
		s := spec(name, c.mutate)
		expectSignals(t, name, detected(s), c.want)
		runs.Add(refund, s)
	}
	result, err := scanner(runs, lessons).Scan(context.Background(), options())
	if err != nil || result.Partial || result.Numbers.Runs != len(all) || result.Numbers.Succeeded != 2 {
		t.Fatalf("the scan gave %+v, %v", result.Numbers, err)
	}
	for _, want := range []string{
		"failure:output_invalid", "hand-over:approve", "fallback:lookup.alt",
		"approver-changed:approve", "failed-check:check", "out-of-scope:out_of_scope",
	} {
		if !slices.Contains(issueNames(result), want) {
			t.Errorf("issue %s was not found in %v", want, issueNames(result))
		}
	}
	if result.Numbers.Signals[learning.SignalHandOver] != 2 || result.Roles[0].People != 2 {
		t.Errorf("hand-overs counted %v, roles %v", result.Numbers.Signals, result.Roles)
	}
}

// @obligation AC-59
// TestARunThatEndedWellGivesNoSignal reads a finished run with passed checks and nobody stepping in.
func TestARunThatEndedWellGivesNoSignal(t *testing.T) {
	s := spec("ok", nil)
	row := store.RunRow{
		ID: "ok", Agent: refund, Status: s.Status, Created: s.Created, Finished: s.Finished,
		Cost: store.RunCost{Amount: 0.0025},
	}
	run := store.Run{ID: "ok", Agent: refund, Plan: s.Plan, Status: s.Status}
	steps := []store.StepResult{{Path: stepCheck, Status: events.StatusDone}}
	read := signals.Detect(row, run, steps)
	if len(read.Signals) != 0 || !read.EndedWell || !read.ChecksOK || read.CostMicros != 2500 {
		t.Errorf("a good run read as %+v", read)
	}
	if !signals.EndedWell(row, run, steps) || signals.EndedWell(row, run, []store.StepResult{answered(nil)}) {
		t.Error("EndedWell does not follow the rule")
	}
	if signals.Finished(store.RunRunning) || !signals.Finished(store.RunStopped) {
		t.Error("Finished misreads a status")
	}
	if len(signals.KindsOf([]byte("not a plan"))) != 0 {
		t.Error("an unreadable plan gave kinds")
	}
}

// @obligation AC-53
// TestAnIssueKeepsAFewRunsAndAllTheCount groups many signals under one name.
func TestAnIssueKeepsAFewRunsAndAllTheCount(t *testing.T) {
	var found []learning.Signal
	for i := range signals.EvidenceRuns + 10 {
		found = append(found, learning.Signal{
			Agent: refund, Kind: learning.SignalFailure, Code: "x",
			Run: fmt.Sprintf("run-%d", i),
		})
	}
	found = append(found, learning.Signal{Agent: refund, Kind: learning.SignalCostAnomaly})
	issues := signals.Group(found)
	if len(issues) != 2 || issues[0].Count != signals.EvidenceRuns+10 || len(issues[0].Runs) != signals.EvidenceRuns ||
		issues[1].Name != "cost-anomaly" {
		t.Errorf("issues were %+v", issues)
	}
	if signals.Week(monday()) != "2026-W48" {
		t.Errorf("the week was %s", signals.Week(monday()))
	}
}

// @obligation AC-53
// TestTheTunedKindsAreTheOnlyOnesCounted counts only the signal kinds Momo is tuned to.
func TestTheTunedKindsAreTheOnlyOnesCounted(t *testing.T) {
	runs := signalstest.New()
	runs.Add(refund, spec("one", func(s *signalstest.Spec) { s.Status, s.Code = store.RunFailed, "boom" }))
	runs.Add(refund, spec("two", func(s *signalstest.Spec) { s.Steps = []store.StepResult{answered(nil)} }))
	o := options()
	o.Only = []learning.SignalKind{learning.SignalFailure}
	result, err := scanner(runs, learningtest.NewLessons()).Scan(context.Background(), o)
	if err != nil || len(result.Issues) != 1 || result.Numbers.Signals[learning.SignalHandOver] != 0 {
		t.Errorf("the tuned scan gave %+v, %v", result.Issues, err)
	}
}

// @obligation AC-66
// TestAnotherTenantsRunIsNeverRead leaves a run of another business out of the week's numbers.
func TestAnotherTenantsRunIsNeverRead(t *testing.T) {
	runs := signalstest.New()
	runs.Add(refund, spec("mine", nil))
	runs.Add(refund, spec("theirs", func(s *signalstest.Spec) { s.Tenant = "rival" }))
	runs.Add(refund, spec("legacy", func(s *signalstest.Spec) { s.Tenant = "" }))
	runs.Add(refund, spec("running", func(s *signalstest.Spec) { s.Status = store.RunRunning }))
	result, err := scanner(runs, learningtest.NewLessons()).Scan(context.Background(), options())
	if err != nil || result.Numbers.Runs != 1 {
		t.Errorf("the scan read %d runs, %v", result.Numbers.Runs, err)
	}
}
