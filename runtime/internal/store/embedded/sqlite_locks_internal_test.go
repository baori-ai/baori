package embedded

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// held opens a plain rollback-journal file with a schema version and holds an exclusive lock on it until release.
func held(t *testing.T) (path string, release func()) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "baori.db")
	db, err := sql.Open(sqliteDriver, "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	for _, statement := range []string{
		`CREATE TABLE baori_schema (version INTEGER NOT NULL)`, `INSERT INTO baori_schema VALUES (3)`,
		`BEGIN EXCLUSIVE`,
	} {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	return path, func() { _, _ = db.ExecContext(context.Background(), `COMMIT`) }
}

func TestAC5AReadOnlyVersionReadWaitsForAWriteLockInsteadOfFailing(t *testing.T) {
	path, release := held(t)
	time.AfterFunc(200*time.Millisecond, release)
	found, err := readVersion(context.Background(), sqliteDriver, path)
	if err != nil || found != 3 {
		t.Fatalf("a version read under a held lock gave %d, %v", found, err)
	}
}

func TestAC6TheStoreDSNBeginsImmediateWithABusyTimeoutSoTwoWritersBothSucceed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baori.db")
	address := dsn(path)
	if !strings.Contains(address, "_txlock=immediate") || !strings.Contains(address, "busy_timeout(") {
		t.Fatalf("the store dsn %s lacks _txlock=immediate or a busy timeout", address)
	}
	open := func() *sql.DB {
		db, err := sql.Open(sqliteDriver, address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	first, second := open(), open()
	ctx := context.Background()
	if _, err := first.ExecContext(ctx, `CREATE TABLE notes (n INTEGER)`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- write(ctx, first, 200*time.Millisecond) }()
	time.Sleep(50 * time.Millisecond)
	if err := write(ctx, second, 0); err != nil {
		t.Fatalf("the second writer gave %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("the first writer gave %v", err)
	}
}

// write reads the row count in a transaction, waits, then writes it back, so a second writer starting in the pause
// finds the first holding the file.
func write(ctx context.Context, db *sql.DB, pause time.Duration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM notes`).Scan(&n); err != nil {
		_ = tx.Rollback()
		return err
	}
	time.Sleep(pause)
	if _, err := tx.ExecContext(ctx, `INSERT INTO notes VALUES (?)`, n); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
