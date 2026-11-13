package embedded_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func refusedWith(t *testing.T, path, want string) {
	t.Helper()
	s, err := embedded.Open(context.Background(), path)
	if err == nil {
		_ = s.Close()
		t.Fatalf("the store at %s opened", path)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v, want %q", err, want)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
}

func TestAStoreFolderThatCannotBeMadeIsRefusedNamingIt(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	refusedWith(t, filepath.Join(blocked, "storage", "baori.db"), "creating the store folder")
}

func TestAStorePathThatIsAFolderIsRefusedNamingIt(t *testing.T) {
	path := pathIn(t)
	mkdir(t, path)
	refusedWith(t, path, "creating the store")
}

func TestALockThatCannotBeOpenedIsRefusedNamingTheStore(t *testing.T) {
	path := pathIn(t)
	mkdir(t, path+".lock")
	refusedWith(t, path, "opening the lock of the store")
}

func TestABackupPlaceThatCannotBeClearedStopsTheMigration(t *testing.T) {
	path := pathIn(t)
	older, err := embedded.OpenAt(context.Background(), path, 1)
	if err != nil {
		t.Fatalf("older: %v", err)
	}
	if err := older.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	mkdir(t, filepath.Join(embedded.BackupPath(path, 1), "held"))
	refusedWith(t, path, "replacing the backup")
}
