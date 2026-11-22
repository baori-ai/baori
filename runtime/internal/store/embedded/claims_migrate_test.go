package embedded_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/claimtable"
)

const refundAgent = "refund"

func TestAC121AVersion8StoreWithRunsMigratesTo10IntactAndADownWithAnswersIsRefused(t *testing.T) {
	ctx := context.Background()
	path := pathIn(t)
	s := open(t, path)
	if err := s.CreateRun(store.Run{ID: "run_1", Agent: refundAgent, Status: store.RunWaiting}); err != nil {
		t.Fatal(err)
	}
	for _, to := range []int{13, 12, 11, 10, 9, 8} {
		if err := s.StepDown(ctx); err != nil {
			t.Fatalf("stepping down to %d: %v", to, err)
		}
	}
	if found, _ := s.Version(ctx); found != 8 {
		t.Fatalf("the store is at %d, want 8", found)
	}
	_ = s.Close()
	again := open(t, path)
	defer func() { _ = again.Close() }()
	if found, _ := again.Version(ctx); found != again.Current() {
		t.Fatalf("the store migrated to %d, want %d", found, again.Current())
	}
	keptAnswers(t, again)
}

func keptAnswers(t *testing.T, again *embedded.Store) {
	t.Helper()
	ctx := context.Background()
	run, _, err := again.LoadRun("run_1")
	if err != nil || run.Status != store.RunWaiting {
		t.Fatalf("the run did not survive the migration: %+v %v", run, err)
	}
	answer := store.TicketAnswer{RunID: "run_1", Path: "verify", Attempt: 1, Payload: true, At: time.Now()}
	if _, saved, err := again.SaveTicketAnswer(answer); !saved || err != nil {
		t.Fatalf("saving an answer: %v %v", saved, err)
	}
	for range 5 {
		if err := again.StepDown(ctx); err != nil {
			t.Fatalf("stepping down past the empty learning, console, loops, front desk and controls: %v", err)
		}
	}
	if err := again.StepDown(ctx); !errors.Is(err, claimtable.ErrHoldsAnswers) {
		t.Fatalf("a step down over kept answers gave %v", err)
	}
}
