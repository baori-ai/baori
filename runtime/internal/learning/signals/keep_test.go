package signals_test

import (
	"context"
	"fmt"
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

type keeping struct {
	runs []string
	err  error
}

func (k *keeping) Keep(_ context.Context, _, _ string, run store.Run, _ []store.StepResult) error {
	k.runs = append(k.runs, run.ID)
	return k.err
}

func aiRuns(count int, different bool) *signalstest.Runs {
	runs := signalstest.New()
	aiPlan := signalstest.PlanOf(refund, plan.Step{ID: stepDraft, Kind: plan.KindAI})
	for i := range count {
		output := "same"
		if different && i == 0 {
			output = "other"
		}
		runs.Add(refund, spec(fmt.Sprintf("ai-%02d", i), func(s *signalstest.Spec) {
			s.Plan = aiPlan
			s.Steps = []store.StepResult{{Path: stepDraft, Status: events.StatusDone, Output: output}}
		}))
	}
	return runs
}

// @obligation AC-59
// TestAScanKeepsGoodRunsAndFindsAnAIStepThatNeverChanged hands every run that ended well to the keeper and offers an AI
// step with one output across enough runs as a rule, but not one whose output changed.
func TestAScanKeepsGoodRunsAndFindsAnAIStepThatNeverChanged(t *testing.T) {
	keeper := &keeping{}
	s := scanner(aiRuns(signals.MinStableRuns, false), learningtest.NewLessons())
	s.Keeper = keeper
	result, err := s.Scan(context.Background(), options())
	if err != nil || len(keeper.runs) != signals.MinStableRuns || len(result.Stable) != 1 ||
		result.Stable[0].Step != stepDraft {
		t.Fatalf("the scan kept %d runs and found %+v, %v", len(keeper.runs), result.Stable, err)
	}
	again := scanner(aiRuns(signals.MinStableRuns, true), learningtest.NewLessons())
	changed, err := again.Scan(context.Background(), options())
	if err != nil || len(changed.Stable) != 0 {
		t.Errorf("a step that changed its output was offered as a rule: %+v, %v", changed.Stable, err)
	}
	few, err := scanner(aiRuns(3, false), learningtest.NewLessons()).Scan(context.Background(), options())
	if err != nil || len(few.Stable) != 0 {
		t.Errorf("three runs were enough for a rule: %+v, %v", few.Stable, err)
	}
}

type brokenRuns struct {
	learning.RunSource
	on string
}

func (b brokenRuns) Finished(ctx context.Context, agent string, since time.Time, cursor string) (store.RunPage, error) {
	if b.on == "page" {
		return store.RunPage{}, errBroken
	}
	return b.RunSource.Finished(ctx, agent, since, cursor)
}

func (b brokenRuns) Load(ctx context.Context, id string) (store.Run, []store.StepResult, error) {
	if b.on == "load" {
		return store.Run{}, nil, errBroken
	}
	return b.RunSource.Load(ctx, id)
}

// @obligation AC-56
// TestAScanNamesTheRunSourceOrKeeperThatFailed fails a page, a run and the keeper in turn.
func TestAScanNamesTheRunSourceOrKeeperThatFailed(t *testing.T) {
	for _, on := range []string{"page", "load", "keep"} {
		s := scanner(brokenRuns{RunSource: aiRuns(2, false), on: on}, learningtest.NewLessons())
		if on == "keep" {
			s.Keeper = &keeping{err: errBroken}
		}
		if _, err := s.Scan(context.Background(), options()); err == nil {
			t.Errorf("a scan with %s failing gave no error", on)
		}
	}
}

// @obligation AC-54
// TestTheOptionsTuneTheFactorAndTheWeeksAndAPersonIsCountedOnce reads a custom factor and window and counts a person
// of one slot once however many times they answer.
func TestTheOptionsTuneTheFactorAndTheWeeksAndAPersonIsCountedOnce(t *testing.T) {
	lessons := learningtest.NewLessons()
	history(t, lessons, 10_000_000, 10_000_000, 10_000_000, 10_000_000)
	o := options()
	o.AnomalyFactor, o.Weeks = 3, 2
	kinds, err := scanner(signalstest.New(), lessons).Judge(context.Background(), o, weekly("2026-W48", 25_000_000))
	if err != nil || len(kinds) != 0 {
		t.Errorf("a week of 2.5 times the median was an anomaly at a factor of 3: %v, %v", kinds, err)
	}
	runs := signalstest.New()
	for _, id := range []string{"x", "y"} {
		runs.Add(refund, spec(id, func(s *signalstest.Spec) {
			s.Steps = []store.StepResult{{Path: stepApprove, Status: events.StatusDone, Answered: &store.Approval{
				Answers: []store.Answer{{Slot: roleApprover, Person: "p1", By: "ignored"}, {Slot: roleApprover, By: "p2"}},
			}}}
		}))
	}
	result, err := scanner(runs, learningtest.NewLessons()).Scan(context.Background(), options())
	if err != nil || len(result.Roles) != 1 || result.Roles[0].People != 2 {
		t.Errorf("the roles were %+v, %v", result.Roles, err)
	}
}
