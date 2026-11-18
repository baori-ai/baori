package claimtable_test

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/claimtable"
)

const (
	runA = "run_a"
	runB = "run_b"
	runC = "run_c"
	runD = "run_d"
	runE = "run_e"
)

func withRuns(t *testing.T, db *sql.DB, runs ...[2]string) {
	t.Helper()
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `CREATE TABLE runs (ord INTEGER PRIMARY KEY, id TEXT NOT NULL UNIQUE,
		status TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, run := range runs {
		if _, err := db.ExecContext(ctx, `INSERT INTO runs (id, status) VALUES (?, ?)`, run[0], run[1]); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFR27LapsedRunsArePagedByTheirLeaseAndNoneIsSkipped(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	table := tableOver(db)
	withRuns(t, db, [2]string{runA, store.RunRunning}, [2]string{runB, store.RunRunning},
		[2]string{runC, store.RunWaiting}, [2]string{runD, store.RunRunning}, [2]string{runE, store.RunRunning})
	live := store.Lease{Scope: store.LeaseRun, Key: runB, Holder: "h", Until: start().Add(1)}
	lapsed := store.Lease{Scope: store.LeaseRun, Key: runD, Holder: "h", Until: start()}
	for _, lease := range []store.Lease{live, lapsed} {
		if _, _, err := table.TakeLease(ctx, lease, start().Add(-1)); err != nil {
			t.Fatal(err)
		}
	}
	found := []string{}
	for after := int64(0); ; {
		page, last, err := table.LapsedRuns(ctx, store.RunRunning, start(), after, 2)
		if err != nil {
			t.Fatal(err)
		}
		found = append(found, page...)
		if len(page) < 2 {
			break
		}
		after = last
	}
	if !slices.Equal(found, []string{runA, runD, runE}) {
		t.Errorf("the lapsed runs were %v", found)
	}
}

func TestFR28AnAnswerIsMarkedDeliveredInTheStepSaveAndUndeliveredOnesArePaged(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	table := tableOver(db)
	withRuns(t, db, [2]string{runA, store.RunWaiting}, [2]string{runB, store.RunWaiting},
		[2]string{runC, store.RunCompleted})
	for _, answer := range []store.TicketAnswer{
		{RunID: runA, Path: "v", Attempt: 1},
		{RunID: runA, Path: "w", Attempt: 1},
		{RunID: runB, Path: "v", Attempt: 2},
		{RunID: runC, Path: "v", Attempt: 1},
	} {
		if _, _, err := table.SaveTicketAnswer(ctx, answer); err != nil {
			t.Fatal(err)
		}
	}
	mark := func(res store.StepResult) {
		t.Helper()
		err := txOver(db)(ctx, true, func(tx *sql.Tx) error {
			return claimtable.Delivered(ctx, tx, func(q string) string { return q }, runA, res)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	mark(store.StepResult{Path: "w", Attempt: 1, Status: events.StatusWaiting})
	mark(store.StepResult{Path: "v", Attempt: 1, Status: events.StatusDone})
	pagedAnswers(t, table)
}

func pagedAnswers(t *testing.T, table *claimtable.Table) {
	t.Helper()
	ctx := context.Background()
	first, err := table.UndeliveredAnswers(ctx, store.TicketAnswer{}, 1)
	if err != nil || len(first) != 1 || first[0].Path != "w" {
		t.Fatalf("the first page was %+v %v", first, err)
	}
	rest, err := table.UndeliveredAnswers(ctx, first[0], 5)
	if err != nil || len(rest) != 1 || rest[0].RunID != runB {
		t.Errorf("the next page was %+v %v", rest, err)
	}
	kept, _ := table.TicketAnswers(ctx, runA)
	if !kept[0].Delivered || kept[1].Delivered {
		t.Errorf("the delivered marks were %+v", kept)
	}
}
