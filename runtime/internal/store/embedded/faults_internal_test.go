package embedded

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func TestACompactionOnAClosedDatabaseSaysWhichStepFailed(t *testing.T) {
	db, err := sql.Open(sqliteDriver, "file:"+filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_ = db.Close()
	if err := compact(context.Background(), db); err == nil || !strings.Contains(err.Error(), "running PRAGMA") {
		t.Fatalf("got %v", err)
	}
}

func TestADriverThatIsNotThereIsRefusedOnOpenAndOnInspect(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage", "baori.db")
	_, err := openWith(context.Background(), "missing", path, steps())
	if err == nil || !strings.Contains(err.Error(), "opening the store") {
		t.Fatalf("open gave %v", err)
	}
	if _, err := readVersion(context.Background(), "missing", path); err == nil ||
		!strings.Contains(err.Error(), "opening") {
		t.Fatalf("inspect gave %v", err)
	}
}

func TestABackupThatCannotBeWrittenSaysSo(t *testing.T) {
	db, err := sql.Open(sqliteDriver, "file:"+filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_ = db.Close()
	path := filepath.Join(t.TempDir(), "baori.db")
	if err := backup(context.Background(), db, path, 1); err == nil || !strings.Contains(err.Error(), "backing up") {
		t.Fatalf("got %v", err)
	}
}
