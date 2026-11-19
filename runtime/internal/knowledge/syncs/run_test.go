package syncs_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
)

func syncRuns(t *testing.T, runs store.Store) []store.Run {
	t.Helper()
	var all []store.Run
	for _, status := range []string{store.RunRunning, store.RunCompleted, store.RunFailed} {
		found, err := runs.Runs(status)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, found...)
	}
	return all
}

func TestAC24AnAppliedSyncIsARunOfKnowledgeSetWithItsForEachStepAndItsRunID(t *testing.T) {
	var logs bytes.Buffer
	s := service(&logs)
	runs := memory.New()
	s.Runs = runs
	planned, err := s.Plan(t.Context(), policiesName)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := s.Apply(t.Context(), policiesName, planned.Token, false)
	if err != nil || !strings.HasPrefix(applied.Run, "run_") {
		t.Fatalf("the apply gave %+v, %v", applied, err)
	}
	run, steps, err := runs.LoadRun(applied.Run)
	if err != nil || run.Agent != "knowledge:policies" || run.Status != store.RunCompleted || len(steps) != 1 {
		t.Fatalf("the sync run is %+v with %+v, %v", run, steps, err)
	}
	drawnAsEach(t, run, steps[0])
}

// drawnAsEach checks a sync run's plan is one for-each step over the documents, and that step counts them.
func drawnAsEach(t *testing.T, run store.Run, step store.StepResult) {
	t.Helper()
	var drawn plan.Plan
	if err := json.Unmarshal(run.Plan, &drawn); err != nil || drawn.Steps[0].Kind != plan.KindEach ||
		drawn.Steps[0].ID != syncs.DocumentsStep {
		t.Fatalf("the sync run's plan is %s", run.Plan)
	}
	if out, _ := step.Output.(map[string]any); out["documents"] != 1 {
		t.Fatalf("the documents step says %+v", step)
	}
}

func TestAC24AScheduledSyncCountsOnItsOwnKnowledgeSetLineInTheMonthSpendTable(t *testing.T) {
	var logs bytes.Buffer
	s, calls := service(&logs), 0
	priced(s, "small", &calls)
	book := spend.NewMemory()
	s.Spend, s.Runs = book, memory.New()
	payer := syncs.Payer{Agent: triageAgent, Month: &plan.Envelope{Money: &plan.Money{Amount: 10, Currency: usd}}}
	done, err := s.Scheduled(t.Context(), policiesName, payer)
	if err != nil || done.Run == "" {
		t.Fatalf("the scheduled sync gave %+v, %v", done, err)
	}
	own, _ := book.Month("knowledge:policies", store.MonthOf(time.Now()))
	payers, _ := book.Month(triageAgent, store.MonthOf(time.Now()))
	if own.Cost == nil || payers.Cost != nil {
		t.Fatalf("the month spend table: own line %+v, the agent's %+v", own, payers)
	}
}

func TestAC25AScheduledSyncWithNoYesSpendsNothingAndItsDocumentsWaitSearchableByWords(t *testing.T) {
	var logs bytes.Buffer
	s, calls := service(&logs), 0
	priced(s, "small", &calls)
	book := spend.NewMemory()
	s.Spend, s.Runs = book, memory.New()
	over := syncs.Payer{Agent: triageAgent, Month: &plan.Envelope{Money: &plan.Money{Amount: 0, Currency: usd}}}
	done, err := s.Scheduled(t.Context(), policiesName, over)
	if err != nil || calls != 0 || done.Applied.Documents != 1 || done.Applied.Waiting == 0 {
		t.Fatalf("a sync with no money left did %+v, %d embed calls, %v", done.Applied, calls, err)
	}
	if own, _ := book.Month("knowledge:policies", store.MonthOf(time.Now())); own.Cost != nil {
		t.Fatalf("no money may be spent, the line says %+v", own)
	}
}

func TestAC36ASyncAlreadyRunningRefusesASecondStartNamingTheRunningRun(t *testing.T) {
	var logs bytes.Buffer
	s, calls := service(&logs), 0
	priced(s, "small", &calls)
	runs := memory.New()
	s.Runs = runs
	release := make(chan struct{})
	entered := make(chan struct{})
	s.Embed = func(*plan.Step) knowledge.Embedder {
		return func(context.Context, []string) ([][]float64, *events.Cost, error) {
			close(entered)
			<-release
			return nil, nil, errors.New("stopped")
		}
	}
	planned, err := s.Plan(t.Context(), policiesName)
	if err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() {
		_, err := s.Apply(context.Background(), policiesName, planned.Token, true)
		finished <- err
	}()
	<-entered
	running := syncRuns(t, runs)
	_, second := s.Plan(t.Context(), policiesName)
	close(release)
	failed := <-finished
	if len(running) != 1 || !errors.Is(second, knowledge.ErrSyncing) ||
		!strings.Contains(second.Error(), "already running as run "+running[0].ID) {
		t.Fatalf("a second start gave %v with runs %+v", second, running)
	}
	if failed == nil || len(syncRuns(t, runs)) != 1 {
		t.Fatalf("one run only, failed visibly: %v", failed)
	}
	run, _, _ := runs.LoadRun(running[0].ID)
	if run.Status != store.RunFailed || !strings.Contains(run.Reason, "stopped") {
		t.Fatalf("the failed sync run is %+v", run)
	}
}
