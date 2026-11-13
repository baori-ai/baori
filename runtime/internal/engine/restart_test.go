package engine_test

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func openEmbedded(t *testing.T, path string) *embedded.Store {
	t.Helper()
	s, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("opening the store: %v", err)
	}
	return s
}

func engineOver(b *bench, s store.Store) *engine.Engine {
	return engine.New(engine.Options{
		Approvers: approverstest.Shop(),
		Store:     s, Worker: b.stub, Hub: b.hub, Mode: engine.ModeFakes, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
	})
}

func pausedRun(t *testing.T, b *bench, path string) string {
	t.Helper()
	first := openEmbedded(t, path)
	before := engineOver(b, first)
	runID, err := before.Start(engine.StartRequest{Plan: planOf(t, askStep, boundWrite)})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	before.Wait()
	before.Close()
	if err := first.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	return runID
}

// The stop and start in this test is a close and reopen of the store file, with no fixed sleep anywhere.
func TestAC7AC13AC14ARunPausedAtItsApprovalFinishesAfterARestartAndIsAnsweredOnce(t *testing.T) {
	b := newBench(t)
	b.engine.Close()
	scriptApproval(b)
	path := filepath.Join(t.TempDir(), "storage", "baori.db")
	runID := pausedRun(t, b, path)
	again := openEmbedded(t, path)
	defer func() { _ = again.Close() }()
	after := engineOver(b, again)
	defer after.Close()
	pending, err := again.PendingApprovals()
	if err != nil || len(pending) != 1 || pending[0].RunID != runID {
		t.Fatalf("after the restart the pending approvals are %+v (%v)", pending, err)
	}
	if _, err := after.Answer(pending[0].ID, approveWith(nil)); err != nil {
		t.Fatalf("answering after the restart: %v", err)
	}
	after.Wait()
	run, _, err := again.LoadRun(runID)
	if err != nil || run.Status != store.RunCompleted {
		t.Fatalf("the run after the answer is %s (%v)", run.Status, err)
	}
	if _, err := after.Answer(pending[0].ID, approveWith(nil)); !errors.Is(err, store.ErrAlreadyAnswered) {
		t.Fatalf("a second answer gave %v", err)
	}
	runs, _ := again.Runs("")
	if !slices.ContainsFunc(runs, func(r store.Run) bool { return r.ID == runID }) {
		t.Fatalf("the run list lost the run from before the restart")
	}
}

// loadRuns and loadAnswerP95 are the load thresholds of the embedded store, fixed in the spec before build.
const (
	loadRuns      = 1000
	loadAnswerP95 = 50 * time.Millisecond
)

func TestAC17OneThousandRunsOnTheEmbeddedStoreAnswerWithin50msAtP95(t *testing.T) {
	s := openEmbedded(t, filepath.Join(t.TempDir(), "storage", "baori.db"))
	defer func() { _ = s.Close() }()
	took := make([]time.Duration, 0, loadRuns)
	for i := range loadRuns {
		id := "run_" + time.Duration(i).String()
		if err := s.CreateRun(store.Run{ID: id, Status: store.RunWaiting, Created: time.Now()}); err != nil {
			t.Fatalf("create: %v", err)
		}
		approval := store.Approval{
			ID: "ap_" + id, RunID: id, Approvers: []string{"a"}, Count: 1,
			Status: store.ApprovalPending,
		}
		if err := s.CreateApproval(approval); err != nil {
			t.Fatalf("approval: %v", err)
		}
		started := time.Now()
		_, err := s.AnswerApproval(approval.ID, store.Answer{By: "ann", Revision: 1, Decision: store.ApprovalApproved})
		took = append(took, time.Since(started))
		if err != nil {
			t.Fatalf("answer: %v", err)
		}
	}
	slices.Sort(took)
	if p95 := took[len(took)*95/100]; p95 > loadAnswerP95 {
		t.Fatalf("the approval answer took %s at p95 over %d runs, the threshold is %s", p95, loadRuns, loadAnswerP95)
	}
}
