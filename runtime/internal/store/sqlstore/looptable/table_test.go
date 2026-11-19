package looptable_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/loops"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/looptable"

	_ "modernc.org/sqlite"
)

func rawDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "loops.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	statements := append([]string{`CREATE TABLE runs (id TEXT, status TEXT)`}, looptable.Steps("INTEGER")...)
	for _, statement := range statements {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func same(query string) string { return query }

func tx(db *sql.DB) func(context.Context, bool, func(*sql.Tx) error) error {
	return func(ctx context.Context, _ bool, fn func(*sql.Tx) error) error {
		held, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err := fn(held); err != nil {
			return errors.Join(err, held.Rollback())
		}
		return held.Commit()
	}
}

func tableOver(db *sql.DB) *looptable.Table {
	return looptable.New(looptable.Dialect{DB: db, Tx: tx(db), Q: same})
}

func TestAC1AC2AC33TheTablePassesTheCheckpointSuite(t *testing.T) {
	loops.Run(t, loops.Harness{Fresh: func(t *testing.T) checkpoints.Book {
		t.Helper()
		return tableOver(rawDB(t))
	}})
}

func refused(t *testing.T, db *sql.DB) error {
	t.Helper()
	held, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Rollback() }()
	return looptable.RefuseDown(context.Background(), held, "file")
}

func TestAC1TheStepDownIsRefusedOnlyWhileARunningRunHoldsACheckpoint(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	book := tableOver(db)
	if err := refused(t, db); err != nil {
		t.Fatalf("an empty book refused: %v", err)
	}
	for _, statement := range []string{
		`INSERT INTO runs (id, status) VALUES ('run_1', 'completed')`,
		`INSERT INTO runs (id, status) VALUES ('run_2', 'running')`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	cp := checkpoints.Checkpoint{Run: "run_1", Loop: "l", Count: 1, Status: checkpoints.Finished}
	if err := book.Save(ctx, cp, nil); err != nil {
		t.Fatal(err)
	}
	if err := refused(t, db); err != nil {
		t.Fatalf("a finished run's checkpoint refused: %v", err)
	}
	cp.Run, cp.Status = "run_2", checkpoints.Running
	if err := book.Save(ctx, cp, nil); err != nil {
		t.Fatal(err)
	}
	if err := refused(t, db); !errors.Is(err, looptable.ErrHoldsProgress) {
		t.Fatalf("a running run's checkpoint gave %v", err)
	}
}

func TestEveryCallOnAClosedDatabaseIsUnreachable(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	book := tableOver(db)
	_ = db.Close()
	cp := checkpoints.Checkpoint{Run: "r", Loop: "l", Status: checkpoints.Running}
	_, _, readErr := book.Checkpoint(ctx, "r", "l")
	_, itemsErr := book.Items(ctx, "r", "l")
	for name, err := range map[string]error{
		"save": book.Save(ctx, cp, nil), "checkpoint": readErr, "items": itemsErr, "forget": book.Forget(ctx, "r"),
	} {
		if err == nil {
			t.Errorf("%s on a closed database gave no error", name)
		}
	}
	held, _ := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "none.db"))
	defer func() { _ = held.Close() }()
	if err := refused(t, held); err == nil {
		t.Error("a database with no loop tables did not refuse")
	}
}

func exec(t *testing.T, db *sql.DB, statement string) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), statement); err != nil {
		t.Fatal(err)
	}
}

func TestABatchThatCannotBeWrittenLeavesNoCheckpoint(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	exec(t, db, `CREATE TRIGGER no_items BEFORE INSERT ON loop_items BEGIN SELECT RAISE(ABORT, 'no'); END`)
	book := tableOver(db)
	cp := checkpoints.Checkpoint{Run: "r", Loop: "l", Count: 1, Status: checkpoints.Running}
	item := checkpoints.Item{Key: "a", Doc: []byte(`{}`)}
	if err := book.Save(ctx, cp, []checkpoints.Item{item}); !errors.Is(err, checkpoints.ErrUnreachable) {
		t.Fatalf("a refused item gave %v", err)
	}
	if _, ok, err := book.Checkpoint(ctx, "r", "l"); ok || err != nil {
		t.Fatalf("the checkpoint of a refused batch was kept: %v %v", ok, err)
	}
	exec(t, db, `DROP TABLE loop_items`)
	if err := book.Save(ctx, cp, nil); !errors.Is(err, checkpoints.ErrUnreachable) {
		t.Fatalf("a missing item table gave %v on save", err)
	}
	if err := book.Forget(ctx, "r"); !errors.Is(err, checkpoints.ErrUnreachable) {
		t.Fatalf("a missing item table gave %v on forget", err)
	}
}

func TestAnUnreadableItemOrCheckpointIsUnreachableAndDownDropsBothTables(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	book := tableOver(db)
	exec(t, db, `DROP TABLE loop_items`)
	exec(t, db, `CREATE TABLE loop_items (run_id TEXT, loop TEXT, item_key TEXT, ord INTEGER, doc TEXT)`)
	exec(t, db, `INSERT INTO loop_items VALUES ('r', 'l', 'a', 1, NULL)`)
	if _, err := book.Items(ctx, "r", "l"); !errors.Is(err, checkpoints.ErrUnreachable) {
		t.Fatalf("an unreadable item gave %v", err)
	}
	exec(t, db, `CREATE TRIGGER no_checkpoints BEFORE INSERT ON loop_checkpoints BEGIN SELECT RAISE(ABORT, 'no'); END`)
	cp := checkpoints.Checkpoint{Run: "r", Loop: "l", Status: checkpoints.Running}
	if err := book.Save(ctx, cp, nil); !errors.Is(err, checkpoints.ErrUnreachable) {
		t.Fatalf("a refused checkpoint gave %v", err)
	}
	for _, statement := range looptable.Down() {
		exec(t, db, statement)
	}
	var left int
	const tables = `SELECT COUNT(*) FROM sqlite_master WHERE name LIKE 'loop_%'`
	if err := db.QueryRowContext(ctx, tables).Scan(&left); err != nil || left != 0 {
		t.Fatalf("down left %d loop tables (%v)", left, err)
	}
}
