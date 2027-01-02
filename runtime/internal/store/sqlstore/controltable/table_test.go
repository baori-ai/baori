package controltable_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/controltable"

	_ "modernc.org/sqlite"
)

func rawDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "controls.db")+"?_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	statements := append(controltable.Steps("INTEGER", "INTEGER PRIMARY KEY"),
		`CREATE TABLE runs (id TEXT, status TEXT)`)
	for _, statement := range statements {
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

func tableOver(db *sql.DB) *controltable.Table {
	return controltable.New(controltable.Dialect{DB: db, Tx: txOver(db), Q: func(q string) string { return q }})
}

func start() time.Time { return time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC) }

// AC-27: a control is written once from its revision and recorded.
func TestAC27AControlIsWrittenOnceFromItsRevisionAndRecorded(t *testing.T) {
	ctx := context.Background()
	table := tableOver(rawDB(t))
	next := store.ControlState{Action: store.ControlStop, Revision: 1, Who: "ops", At: start()}
	record := store.ControlRecord{Action: store.ControlStop, Outcome: store.ControlApplied, Who: "ops", At: start()}
	if _, err := table.SetControl(ctx, next, record); err != nil {
		t.Fatalf("the first write: %v", err)
	}
	held, err := table.SetControl(ctx, next, record)
	if !errors.Is(err, store.ErrStaleControl) || held.Action != store.ControlStop || held.Revision != 1 {
		t.Fatalf("the second write gave %+v %v", held, err)
	}
	if err := table.RecordControl(ctx, record); err != nil {
		t.Fatal(err)
	}
	records, err := table.ControlRecords(ctx, 5)
	if err != nil || len(records) != 2 || records[0].Seq != 2 {
		t.Fatalf("the records are %+v (%v)", records, err)
	}
}

// AC-1: a record of a release written before records named their runs still reads, as one that names none.
func TestAC1ARecordWrittenBeforeRunsWereNamedStillReads(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	table := tableOver(db)
	old := `{"seq":0,"action":"release","outcome":"applied","who":"ops","at":"2026-11-18T12:00:00Z","before":"none"`
	for _, doc := range []string{old + `,"runs":2}`, old + `}`} {
		if _, err := db.ExecContext(ctx, `INSERT INTO control_records (doc) VALUES (?)`, doc); err != nil {
			t.Fatal(err)
		}
	}
	records, err := table.ControlRecords(ctx, 5)
	if err != nil || len(records) != 2 {
		t.Fatalf("the old records read as %+v (%v)", records, err)
	}
	for i, want := range []int{0, 2} {
		if got := records[i]; got.Runs != want || got.Named != nil || !got.At.Equal(start()) {
			t.Errorf("an old record reads as %+v, want %d runs and no name", got, want)
		}
	}
}

// AC-43: the step down is refused under a control or with held or queued runs.
func TestAC43TheStepDownIsRefusedUnderAControlOrWithHeldOrQueuedRuns(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	refuse := func() error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		return controltable.RefuseDown(ctx, tx, "controls.db")
	}
	if err := refuse(); err != nil {
		t.Fatalf("an empty store refused: %v", err)
	}
	for _, c := range []struct{ name, statement, undo string }{
		{"a held run", `INSERT INTO runs VALUES ('r', 'held')`, `DELETE FROM runs`},
		{"a queued run", `INSERT INTO runs VALUES ('r', 'queued')`, `DELETE FROM runs`},
		{"a control", `UPDATE control_state SET action = 'pause'`, `UPDATE control_state SET action = 'none'`},
	} {
		if _, err := db.ExecContext(ctx, c.statement); err != nil {
			t.Fatal(err)
		}
		if err := refuse(); !errors.Is(err, controltable.ErrInForce) {
			t.Errorf("%s gave %v", c.name, err)
		}
		if _, err := db.ExecContext(ctx, c.undo); err != nil {
			t.Fatal(err)
		}
	}
	if len(controltable.Down()) != 2 {
		t.Error("the way down drops only the two control tables")
	}
	if _, err := db.ExecContext(ctx, `DROP TABLE control_state`); err != nil {
		t.Fatal(err)
	}
	if err := refuse(); err == nil {
		t.Error("a missing table did not fail")
	}
}

// AC-28: a control on a broken database is not in force.
func TestAC28AControlOnABrokenDatabaseIsNotInForce(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	table := tableOver(db)
	if _, err := db.ExecContext(ctx, `INSERT INTO control_records (doc) VALUES ('not json')`); err != nil {
		t.Fatal(err)
	}
	if _, err := table.ControlRecords(ctx, 1); err == nil {
		t.Error("a broken record was read")
	}
	if _, err := db.ExecContext(ctx, `DROP TABLE control_records`); err != nil {
		t.Fatal(err)
	}
	next := store.ControlState{Action: store.ControlPause, Revision: 1}
	if _, err := table.SetControl(ctx, next, store.ControlRecord{}); !errors.Is(err, controltable.ErrWrite) {
		t.Errorf("a control with no record table gave %v", err)
	}
	if held, err := table.Control(ctx); err != nil || held.Action != store.ControlNone {
		t.Errorf("the control whose record failed is in force: %+v %v", held, err)
	}
	_ = db.Close()
	if _, err := table.Control(ctx); err == nil {
		t.Error("a read on a closed database did not fail")
	}
	if _, err := table.SetControl(ctx, next, store.ControlRecord{}); err == nil {
		t.Error("a write on a closed database did not fail")
	}
	if _, err := table.ControlRecords(ctx, 1); err == nil {
		t.Error("a list on a closed database did not fail")
	}
}
