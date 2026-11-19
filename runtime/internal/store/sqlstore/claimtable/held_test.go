package claimtable_test

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/claimtable"
)

const heldPath = "~event/paid"

func early(runID string, payload any) store.TicketAnswer {
	return store.TicketAnswer{RunID: runID, Path: heldPath, Payload: payload, At: start()}
}

func TestEarlyAnswersAreHeldUpToTheCapARepeatWritesNothingAndATakenOneFreesItsPlace(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	table := tableOver(db)
	heldToTheCap(t, table)
	took := &store.Took{Path: heldPath, Attempt: 1}
	err := txOver(db)(ctx, true, func(tx *sql.Tx) error {
		return claimtable.Delivered(ctx, tx, func(q string) string { return q }, runA,
			store.StepResult{Path: "wait", Attempt: 1, Status: events.StatusDone, Took: took})
	})
	if err != nil {
		t.Fatal(err)
	}
	if held, err := table.HoldAnswer(ctx, early(runA, float64(7)), 2); !held || err != nil {
		t.Fatalf("a taken answer still counted against the cap: %v %v", held, err)
	}
	if listed, _ := table.TicketAnswers(ctx, runA); len(listed) != 3 || listed[2].Attempt != 3 {
		t.Fatalf("the held answers are %+v", listed)
	}
}

func heldToTheCap(t *testing.T, table *claimtable.Table) {
	t.Helper()
	ctx := context.Background()
	for n := range 2 {
		if held, err := table.HoldAnswer(ctx, early(runA, float64(n)), 2); !held || err != nil {
			t.Fatalf("answer %d: %v %v", n, held, err)
		}
	}
	if held, err := table.HoldAnswer(ctx, early(runA, float64(1)), 2); held || err != nil {
		t.Fatalf("a repeat gave %v %v", held, err)
	}
	if _, err := table.HoldAnswer(ctx, early(runA, float64(7)), 2); !errors.Is(err, store.ErrHeldFull) {
		t.Fatalf("one over the cap gave %v", err)
	}
}

func TestTheHeldAnswersOfEndedOrGoneRunsAreForgottenInBatches(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	table := tableOver(db)
	withRuns(t, db, [2]string{runA, store.RunCompleted}, [2]string{runB, store.RunWaiting})
	for _, answer := range []store.TicketAnswer{early(runA, "a"), early(runA, "b"), early(runC, "c"), early(runB, "d")} {
		if _, err := table.HoldAnswer(ctx, answer, 8); err != nil {
			t.Fatal(err)
		}
	}
	first, err := table.ForgetHeld(ctx, "~event/", 2)
	second, _ := table.ForgetHeld(ctx, "~event/", 2)
	kept, _ := table.TicketAnswers(ctx, runB)
	if err != nil || first != 2 || second != 1 || len(kept) != 1 {
		t.Fatalf("forgot %d then %d (%v), kept %+v", first, second, err, kept)
	}
}

func TestHoldingFailsOnAnAnswerThatIsNotJSONABadRowOrAClosedDatabase(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	table := tableOver(db)
	if _, err := table.HoldAnswer(ctx, early(runA, math.Inf(1)), 2); err == nil {
		t.Error("an answer that is not JSON was held")
	}
	odd := `INSERT INTO ticket_answers VALUES ('odd', ?, 'x', '1', 0, 0)`
	if _, err := db.ExecContext(ctx, odd, heldPath); err != nil {
		t.Fatal(err)
	}
	if _, err := table.HoldAnswer(ctx, early("odd", "a"), 2); err == nil {
		t.Error("a held row that does not scan was counted")
	}
	if _, err := table.ForgetHeld(ctx, "~event/", 2); err == nil {
		t.Error("a forget with no runs table did not fail")
	}
	ended, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = ended.Rollback()
	if err := claimtable.Delivered(ctx, ended, func(q string) string { return q }, runA, store.StepResult{}); err == nil {
		t.Error("a mark in an ended transaction did not fail")
	}
	_ = db.Close()
	if _, err := table.HoldAnswer(ctx, early(runA, "a"), 2); err == nil {
		t.Error("a hold on a closed database did not fail")
	}
}

func TestEveryStatementThatFailsInsideItsTransactionIsAnError(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	table := claimtable.New(claimtable.Dialect{DB: db, Tx: txOver(db), Q: func(string) string { return "NOT SQL" }})
	lease := store.Lease{Scope: store.LeaseRun, Key: runA, Holder: "h", Until: start()}
	if _, _, err := table.TakeLease(ctx, lease, start()); err == nil {
		t.Error("a take that could not write did not fail")
	}
	if _, err := table.FreeLease(ctx, store.LeaseRun, runA, "h"); err == nil {
		t.Error("a free that could not write did not fail")
	}
	if _, _, err := table.HeldLease(ctx, store.LeaseRun, runA, start()); err == nil {
		t.Error("a lease read that could not read did not fail")
	}
	if _, _, err := table.SaveTicketAnswer(ctx, early(runA, "a")); err == nil {
		t.Error("a save that could not write did not fail")
	}
	if _, err := table.HoldAnswer(ctx, early(runA, "a"), 2); err == nil {
		t.Error("a hold that could not read what is held did not fail")
	}
}
