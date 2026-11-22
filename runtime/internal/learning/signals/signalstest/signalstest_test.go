package signalstest_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/signals/signalstest"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func epoch() time.Time { return time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC) }

// @obligation AC-56
// TestRunsPagesNewestFirstFromACursor pages kept runs 100 at a time and loads one by id.
func TestRunsPagesNewestFirstFromACursor(t *testing.T) {
	runs, ctx := signalstest.New(), context.Background()
	for i := range 150 {
		runs.Add("a", signalstest.Spec{
			ID: string(rune('A'+i%26)) + time.Duration(i).String(), Created: epoch().Add(time.Duration(i) * time.Second),
			Status: store.RunCompleted, Actor: "p",
		})
	}
	first, err := runs.Finished(ctx, "a", epoch(), "")
	if err != nil || len(first.Runs) != learning.RunPage || first.Next != "100" {
		t.Fatalf("the first page held %d runs, next %q, %v", len(first.Runs), first.Next, err)
	}
	second, _ := runs.Finished(ctx, "a", epoch(), first.Next)
	if len(second.Runs) != 50 || second.Next != "" || runs.Counts.Pages != 2 {
		t.Errorf("the second page held %d runs, next %q", len(second.Runs), second.Next)
	}
}

// @obligation AC-56
// TestRunsLoadsOneRunById loads a kept run with its actor, and refuses an id never added.
func TestRunsLoadsOneRunById(t *testing.T) {
	runs, ctx := signalstest.New(), context.Background()
	runs.Add("a", signalstest.Spec{ID: "one", Created: epoch(), Status: store.RunCompleted, Actor: "p"})
	if run, _, err := runs.Load(ctx, "one"); err != nil || run.Actor.Name != "p" {
		t.Errorf("loading gave %+v, %v", run, err)
	}
	if _, _, err := runs.Load(ctx, "none"); err == nil {
		t.Error("a run that was never added was loaded")
	}
	if codes, err := runs.Codes(ctx, nil); err != nil || codes != nil {
		t.Errorf("codes were %v, %v", codes, err)
	}
}

func expectPages(t *testing.T, synthetic *signalstest.Synthetic) {
	t.Helper()
	ctx := context.Background()
	page, err := synthetic.Finished(ctx, "b-1", time.Time{}, "")
	if err != nil || len(page.Runs) != learning.RunPage || page.Next != "149" {
		t.Fatalf("the first page held %d runs, next %q, %v", len(page.Runs), page.Next, err)
	}
	last, _ := synthetic.Finished(ctx, "b-1", time.Time{}, "49")
	if len(last.Runs) != 50 || last.Next != "" {
		t.Errorf("the last page held %d runs, next %q", len(last.Runs), last.Next)
	}
	recent, _ := synthetic.Finished(ctx, "b-1", epoch().Add(-5*time.Second), "")
	if len(recent.Runs) != 5 {
		t.Errorf("a window of five seconds held %d runs", len(recent.Runs))
	}
}

// @obligation AC-58
// TestSyntheticMakesRunsOnDemand makes the runs of an agent newest first, one in ten failed, and stops at a time.
func TestSyntheticMakesRunsOnDemand(t *testing.T) {
	synthetic, ctx := &signalstest.Synthetic{PerAgent: 250, Newest: epoch(), Cost: 1}, context.Background()
	expectPages(t, synthetic)
	run, _, err := synthetic.Load(ctx, "b-1-240")
	if err != nil || run.Agent != "b-1" || run.Status != store.RunFailed {
		t.Errorf("loading gave %+v, %v", run, err)
	}
	if synthetic.Pages() != 3 || synthetic.Loads() != 1 {
		t.Errorf("%d pages and %d loads were counted", synthetic.Pages(), synthetic.Loads())
	}
	if _, _, err := synthetic.Load(ctx, "nodash"); err == nil {
		t.Error("an id with no agent was loaded")
	}
	if codes, err := synthetic.Codes(ctx, nil); err != nil || codes != nil || len(signalstest.PlanOf("a")) == 0 {
		t.Errorf("codes were %v, %v", codes, err)
	}
}
