package embedded

import (
	"context"
	"database/sql"
	"os"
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

func TestAFolderOrFileThatCannotBeMadeOwnerOnlyIsRefused(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may change any mode, so nothing here would refuse it")
	}
	if err := prepare("/baori.db"); err == nil || !strings.Contains(err.Error(), "making the store folder / owner-only") {
		t.Fatalf("a folder this user does not own gave %v", err)
	}
	path := filepath.Join(t.TempDir(), "baori.db")
	if err := os.Symlink(os.DevNull, path); err != nil {
		t.Fatalf("link: %v", err)
	}
	if err := prepare(path); err == nil {
		t.Fatal("a file this user does not own was made owner-only")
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
