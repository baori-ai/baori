package lessons_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/brief"
	"github.com/baori-ai/baori/runtime/internal/learning/health"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/lessons"
	"github.com/baori-ai/baori/runtime/internal/learning/signals"
	"github.com/baori-ai/baori/runtime/internal/learning/signals/signalstest"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const canary = "Zebulon Canary"

type noLedger struct{}

func (noLedger) Settled(context.Context, string, time.Time, time.Time) ([]health.Settled, error) {
	return nil, nil
}

type noFleet struct{}

func (noFleet) Top(context.Context, string, int) ([]health.Fleet, error) { return nil, nil }

func canaryRuns() *signalstest.Runs {
	runs := signalstest.New()
	steps := signalstest.PlanOf(refund, plan.Step{ID: "approve", Kind: plan.KindApproval})
	for i := range 4 {
		runs.Add(refund, signalstest.Spec{
			ID: fmt.Sprintf("run_%d", i), Tenant: tenant, Status: store.RunCompleted, Created: monday().Add(-time.Hour),
			Finished: monday().Add(-time.Hour + time.Second), Plan: steps, Actor: canary,
			Input:  map[string]any{"customerName": canary, "note": canary + " wants a refund"},
			Result: map[string]any{"text": "dear " + canary},
			Steps: []store.StepResult{{
				Path: "approve", Status: events.StatusDone, Input: canary, Output: canary,
				Answered: &store.Approval{Answers: []store.Answer{
					{Slot: roleApprover, By: canary, Person: canary},
					{Slot: roleApprover, By: "someone else"},
				}},
			}},
		})
	}
	return runs
}

func jsonOf(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func ticketPaper(t *testing.T, kept learning.Lesson) []string {
	t.Helper()
	if kept.Path != learning.PathTicket {
		return nil
	}
	b, err := brief.Build(kept, nil)
	if err != nil {
		t.Fatal(err)
	}
	document, _ := brief.Document(b)
	return []string{jsonOf(b), string(document)}
}

func everythingMadeFrom(t *testing.T, runs *signalstest.Runs, store learning.LessonStore) []string {
	t.Helper()
	ctx := context.Background()
	scan := &signals.Scanner{Runs: runs, Store: store, Clock: monday}
	result, err := scan.Scan(ctx, signals.Options{
		Tenant: tenant, Agent: refund,
		Budget: signals.Budget{Share: 0.1, Capacity: 100},
	})
	drafts := lessons.Drafts(refund, result)
	if err != nil || len(result.Issues) == 0 || len(drafts) == 0 {
		t.Fatalf("the scan gave %+v, %v", result, err)
	}
	made, everything := proposer(store, lessons.RunNames{Runs: runs}), []string{jsonOf(result)}
	for _, draft := range drafts {
		kept, err := made.Propose(ctx, tenant, draft)
		if err != nil {
			t.Fatalf("the draft %q was refused: %v", draft.Text, err)
		}
		everything = append(everything, jsonOf(kept))
		everything = append(everything, ticketPaper(t, kept)...)
	}
	maker := health.Maker{
		Lessons: store, Ledger: noLedger{}, Fleet: noFleet{},
		Agents: func(context.Context, string) ([]string, error) { return []string{refund}, nil },
	}
	weekly, err := maker.Make(ctx, tenant, monday().AddDate(0, 0, 7))
	if err != nil {
		t.Fatal(err)
	}
	return append(everything, jsonOf(weekly), weekly.Text)
}

// @obligation AC-61
// TestTheCanaryNameReachesNoOutput puts a canary name in a run's input, its actor and its approvers' answers, and finds
// it in no lesson, no ticket brief and no weekly health report made from that run.
func TestTheCanaryNameReachesNoOutput(t *testing.T) {
	runs, store := canaryRuns(), learningtest.NewLessons()
	for _, text := range everythingMadeFrom(t, runs, store) {
		if strings.Contains(strings.ToLower(text), "zebulon") {
			t.Errorf("the canary reached %.80s", text)
		}
	}
}

// @obligation AC-61
// TestALessonThatQuotesTheCanaryIsRefused refuses a lesson written with a name from the evidence runs.
func TestALessonThatQuotesTheCanaryIsRefused(t *testing.T) {
	runs, ctx := canaryRuns(), context.Background()
	quoting := good()
	quoting.Evidence.Runs = []string{"run_0"}
	quoting.Text = "Tell " + canary + " first."
	made := proposer(learningtest.NewLessons(), lessons.RunNames{Runs: runs})
	if _, err := made.Propose(ctx, tenant, quoting); !errors.Is(err, learning.ErrNamesAPerson) {
		t.Errorf("a lesson that quotes the canary gave %v", err)
	}
	if _, err := (lessons.RunNames{Runs: runs}).Names(ctx, tenant, []string{"run_none"}); err == nil {
		t.Error("names of a run that does not exist were given")
	}
}

func allKinds() []learning.SignalKind {
	return []learning.SignalKind{
		learning.SignalFailure, learning.SignalHandOver, learning.SignalApproverChanged,
		learning.SignalFallback, learning.SignalFailedCheck, learning.SignalCostAnomaly, learning.SignalSpeedAnomaly,
		learning.SignalOutOfScope,
	}
}

func issuesOf(kinds []learning.SignalKind) []learning.Issue {
	var issues []learning.Issue
	for _, kind := range kinds {
		issues = append(issues, learning.Issue{
			Agent: refund, Kind: kind, Name: string(kind) + ":x", Count: 5,
			Runs: []string{"r1"},
		})
	}
	return append(issues, learning.Issue{Agent: refund, Kind: learning.SignalTeach, Name: "teach", Count: 9},
		learning.Issue{Agent: refund, Kind: learning.SignalFailure, Name: "failure:rare", Count: lessons.MinIssueRuns - 1})
}

// @obligation AC-60
// TestDraftsAreTemplatesOfCodesAndCountsThatPassTheirOwnGuards drafts a lesson for each kind of issue and for an AI
// step that never changed its output, and keeps each, with only roles of two people or more.
func TestDraftsAreTemplatesOfCodesAndCountsThatPassTheirOwnGuards(t *testing.T) {
	result := signals.Result{
		Issues: issuesOf(allKinds()), Stable: []signals.Stable{{Step: "draft", Runs: 30}},
		Roles:   []learning.RoleCount{{Role: roleApprover, People: 3}, {Role: "lonely", People: 1}},
		Numbers: learning.Numbers{Runs: 50},
	}
	drafts := lessons.Drafts(refund, result)
	if len(drafts) != 9 {
		t.Fatalf("%d drafts were made, want 9", len(drafts))
	}
	store, ctx := learningtest.NewLessons(), context.Background()
	for _, d := range drafts {
		for _, role := range d.Evidence.Roles {
			if role.Role != roleApprover {
				t.Errorf("draft %s counted the lonely role %+v", d.Text, role)
			}
		}
		if _, err := proposer(store, nil).Propose(ctx, tenant, d); err != nil {
			t.Errorf("draft %q was refused: %v", d.Text, err)
		}
	}
}
