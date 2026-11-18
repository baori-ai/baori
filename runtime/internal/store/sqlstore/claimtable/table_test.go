package claimtable_test

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/claimtable"

	_ "modernc.org/sqlite"
)

func rawDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "claims.db")+"?_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, statement := range claimtable.Steps("INTEGER") {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func txOver(db *sql.DB) func(context.Context, bool, func(*sql.Tx) error) error {
	return func(ctx context.Context, _ bool, fn func(*sql.Tx) error) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			_ = tx.Rollback()
			return err
		}
		return tx.Commit()
	}
}

func tableOver(db *sql.DB) *claimtable.Table {
	return claimtable.New(claimtable.Dialect{DB: db, Tx: txOver(db), Q: func(q string) string { return q }})
}

func TestAC121ALeaseIsTakenOnceRenewedByItsHolderAndTakenOverOnceLapsed(t *testing.T) {
	ctx := context.Background()
	table := tableOver(rawDB(t))
	lease := store.Lease{Scope: store.LeaseRun, Key: "run_1", Holder: "a", Until: start().Add(30 * time.Second)}
	if _, taken, err := table.TakeLease(ctx, lease, start()); !taken || err != nil {
		t.Fatalf("take %v %v", taken, err)
	}
	other := lease
	other.Holder, other.Until = "b", start().Add(time.Minute)
	if held, taken, _ := table.TakeLease(ctx, other, start().Add(time.Second)); taken || held.Holder != "a" {
		t.Errorf("a live lease was taken: %+v", held)
	}
	if _, found, _ := table.HeldLease(ctx, store.LeaseRun, "run_1", start().Add(30*time.Second)); found {
		t.Error("a lapsed lease is held")
	}
	if _, taken, _ := table.TakeLease(ctx, other, start().Add(31*time.Second)); !taken {
		t.Error("a lapsed lease was not taken over")
	}
	if freed, _ := table.FreeLease(ctx, store.LeaseRun, "run_1", "a"); freed {
		t.Error("a non-holder freed the lease")
	}
	held, found, _ := table.HeldLease(ctx, store.LeaseRun, "run_1", start().Add(31*time.Second))
	if !found || held.Holder != "b" {
		t.Errorf("held %+v", held)
	}
}

func TestAC121AFirstTicketAnswerIsKept(t *testing.T) {
	ctx := context.Background()
	table := tableOver(rawDB(t))
	first := store.TicketAnswer{RunID: "r", Path: "p", Attempt: 1, Payload: map[string]any{"v": 1.0}, At: start()}
	if _, saved, err := table.SaveTicketAnswer(ctx, first); !saved || err != nil {
		t.Fatalf("save %v %v", saved, err)
	}
	second := first
	second.Payload = "late"
	kept, saved, err := table.SaveTicketAnswer(ctx, second)
	if saved || err != nil || kept.Payload.(map[string]any)["v"] != 1.0 {
		t.Errorf("kept %+v %v %v", kept, saved, err)
	}
	if _, _, err := table.SaveTicketAnswer(ctx, store.TicketAnswer{Payload: math.Inf(1)}); err == nil {
		t.Error("an answer that is not JSON was saved")
	}
}

func TestClaimTableFailuresAreErrors(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	table := tableOver(db)
	if _, err := db.ExecContext(ctx, `INSERT INTO ticket_answers VALUES ('bad', 'p', 1, 'not json', 0, 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := table.TicketAnswers(ctx, "bad"); err == nil {
		t.Error("an answer that does not decode was read")
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO ticket_answers VALUES ('odd', 'p', 'x', '1', 0, 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := table.TicketAnswers(ctx, "odd"); err == nil {
		t.Error("an answer that does not scan was read")
	}
	bad := store.TicketAnswer{RunID: "bad", Path: "p", Attempt: 1}
	if _, saved, err := table.SaveTicketAnswer(ctx, bad); saved || err == nil {
		t.Error("a kept answer that does not decode was given back")
	}
	_ = db.Close()
	closedFails(t, table)
}

func closedFails(t *testing.T, table *claimtable.Table) {
	t.Helper()
	ctx := context.Background()
	lease := store.Lease{Scope: "s", Key: "k", Holder: "h", Until: start()}
	if _, _, err := table.TakeLease(ctx, lease, start()); !errors.Is(err, sql.ErrConnDone) && err == nil {
		t.Error("a take on a closed database did not fail")
	}
	if _, err := table.FreeLease(ctx, "s", "k", "h"); err == nil {
		t.Error("a free on a closed database did not fail")
	}
	if _, _, err := table.HeldLease(ctx, "s", "k", start()); err == nil {
		t.Error("a read on a closed database did not fail")
	}
	if _, _, err := table.SaveTicketAnswer(ctx, store.TicketAnswer{}); err == nil {
		t.Error("a save on a closed database did not fail")
	}
	if _, err := table.TicketAnswers(ctx, "r"); err == nil {
		t.Error("a list on a closed database did not fail")
	}
	if _, _, err := table.LapsedRuns(ctx, store.RunRunning, start(), 0, 1); err == nil {
		t.Error("a lapsed list on a closed database did not fail")
	}
	if len(claimtable.Down()) != 2 {
		t.Error("the way down drops both tables")
	}
}

func TestClaimTableRefusesADownWhileAnswersAreKept(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	refuse := func() error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		return claimtable.RefuseDown(ctx, tx, "claims.db")
	}
	if err := refuse(); err != nil {
		t.Fatalf("an empty store refused: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO ticket_answers VALUES ('r', 'p', 1, '1', 0, 0)`); err != nil {
		t.Fatal(err)
	}
	if err := refuse(); !errors.Is(err, claimtable.ErrHoldsAnswers) {
		t.Errorf("kept answers gave %v", err)
	}
	if _, err := db.ExecContext(ctx, `DROP TABLE ticket_answers`); err != nil {
		t.Fatal(err)
	}
	if err := refuse(); err == nil {
		t.Error("a missing table did not fail")
	}
}

func start() time.Time { return time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC) }
