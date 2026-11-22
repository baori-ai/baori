package cases_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/cases"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/signals/signalstest"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	tenant    = "acme"
	refund    = "refund"
	stepCheck = "check"
	goodRun   = "good"
)

func runOf(id, status string) store.Run {
	return store.Run{
		ID: id, Agent: refund, Status: status, Input: map[string]any{"order": id},
		Result: map[string]any{"refunded": true}, Plan: signalstest.PlanOf(refund,
			plan.Step{ID: "lookup", Kind: plan.KindTool, Tool: "orders.get"}, plan.Step{ID: stepCheck, Kind: plan.KindGate},
			plan.Step{ID: "draft", Kind: plan.KindAI}, plan.Step{ID: "approve", Kind: plan.KindApproval}),
	}
}

func goodSteps() []store.StepResult {
	return []store.StepResult{
		{Path: "lookup", Status: events.StatusDone, Output: map[string]any{"total": 12}},
		{Path: "draft", Status: events.StatusDone, Output: "words"},
		{Path: stepCheck, Status: events.StatusDone},
	}
}

func withAnswer(change map[string]any) []store.StepResult {
	return append(goodSteps(), store.StepResult{Path: "approve", Status: events.StatusDone, Answered: &store.Approval{
		Answers: []store.Answer{{Slot: "approver", By: "x", Change: change}},
	}})
}

func expectCase(t *testing.T, got []learning.Case, err error) {
	t.Helper()
	if err != nil || len(got) != 1 || got[0].Run != goodRun {
		t.Fatalf("the kept cases were %+v, %v", got, err)
	}
	var answers []cases.Answer
	if err := json.Unmarshal(got[0].Answers, &answers); err != nil || len(answers) != 1 ||
		answers[0].Tool != "orders.get" || string(answers[0].Output) != `{"total":12}` {
		t.Errorf("the tool answers were %s", got[0].Answers)
	}
	if string(got[0].Input) != `{"order":"good"}` || string(got[0].Output) != `{"refunded":true}` {
		t.Errorf("the case held input %s and output %s", got[0].Input, got[0].Output)
	}
}

// @obligation AC-59
// TestOnlyRunsThatEndedWellAreKept keeps the runs that finished, passed their checks and had no person step in, with
// their input, the answers of their tools and their output, and leaves out a hand-over, a changed answer, a failed
// check and a run that did not finish (M-4).
func TestOnlyRunsThatEndedWellAreKept(t *testing.T) {
	kept, ctx := learningtest.NewCases(), context.Background()
	keeper := &cases.Keeper{Store: kept}
	failedCheck := []store.StepResult{goodSteps()[0], {Path: stepCheck, Status: events.StatusFailed}}
	for _, c := range []struct {
		id     string
		status string
		steps  []store.StepResult
	}{
		{"good", store.RunCompleted, goodSteps()},
		{"handover", store.RunCompleted, withAnswer(nil)},
		{"changed", store.RunCompleted, withAnswer(map[string]any{"a": 1})},
		{"check", store.RunCompleted, failedCheck},
		{"failed", store.RunFailed, goodSteps()},
		{"running", store.RunRunning, goodSteps()},
	} {
		if err := keeper.Keep(ctx, tenant, refund, runOf(c.id, c.status), c.steps); err != nil {
			t.Fatal(err)
		}
	}
	got, err := kept.Cases(ctx, tenant, refund, learning.SortKept, 10)
	expectCase(t, got, err)
}

// @obligation AC-59
// TestAKeeperKeepsAtMostItsLimitPerAgent stops keeping once the agent has its share of good cases.
func TestAKeeperKeepsAtMostItsLimitPerAgent(t *testing.T) {
	kept, ctx := learningtest.NewCases(), context.Background()
	keeper := &cases.Keeper{Store: kept, Limit: 2}
	for _, id := range []string{"a", "b", "c"} {
		if err := keeper.Keep(ctx, tenant, refund, runOf(id, store.RunCompleted), goodSteps()); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := kept.Cases(ctx, tenant, refund, learning.SortKept, 10); len(got) != 2 {
		t.Errorf("%d cases were kept, want 2", len(got))
	}
}

type brokenStore struct{ learning.CaseStore }

func (brokenStore) Keep(context.Context, string, learning.Case) error { return errors.New("full") }

// @obligation AC-59
// TestACaseThatCannotBeWrittenOrKeptIsNamed returns the store's failure and the failure to write a part of a case.
func TestACaseThatCannotBeWrittenOrKeptIsNamed(t *testing.T) {
	ctx := context.Background()
	keeper := &cases.Keeper{Store: brokenStore{}}
	if err := keeper.Keep(ctx, tenant, refund, runOf("a", store.RunCompleted), goodSteps()); err == nil {
		t.Error("a failing store gave no error")
	}
	bad := runOf("b", store.RunCompleted)
	bad.Input = make(chan int)
	if _, _, err := cases.Build(bad, goodSteps()); err == nil {
		t.Error("an input that is not JSON gave no error")
	}
	empty := runOf("c", store.RunCompleted)
	empty.Input, empty.Result = nil, nil
	if made, ok, err := cases.Build(empty, nil); err != nil || !ok || string(made.Input) != "null" {
		t.Errorf("a run with no input built %+v, %v, %v", made, ok, err)
	}
}

// @obligation AC-59
// TestAToolAnswerThatCannotBeWrittenIsNamed refuses a tool step whose output or input is not JSON, keeps the input of
// one that is, and keeps no answer from a plan it cannot read.
func TestAToolAnswerThatCannotBeWrittenIsNamed(t *testing.T) {
	good := runOf(goodRun, store.RunCompleted)
	for name, change := range map[string]func(*store.StepResult){
		"output": func(s *store.StepResult) { s.Output = make(chan int) },
		"input":  func(s *store.StepResult) { s.Input = make(chan int) },
	} {
		steps := goodSteps()
		change(&steps[0])
		if _, _, err := cases.Build(good, steps); err == nil {
			t.Errorf("a tool %s that is not JSON gave no error", name)
		}
	}
	checkToolInputKept(t, good)
	unread := runOf("unread", store.RunCompleted)
	unread.Plan = []byte("not a plan")
	if made, ok, err := cases.Build(unread, goodSteps()); err != nil || (ok && string(made.Answers) != "[]") {
		t.Errorf("a plan that is not readable gave %s, %v, %v", made.Answers, ok, err)
	}
}

func checkToolInputKept(t *testing.T, good store.Run) {
	t.Helper()
	steps := goodSteps()
	steps[0].Input = map[string]any{"order": goodRun}
	made, ok, err := cases.Build(good, steps)
	var answers []cases.Answer
	if err != nil || !ok || json.Unmarshal(made.Answers, &answers) != nil || len(answers) != 1 ||
		string(answers[0].Input) != `{"order":"good"}` {
		t.Errorf("a tool input was kept as %s, %v, %v", made.Answers, ok, err)
	}
}
