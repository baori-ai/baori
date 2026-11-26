package chain

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

// TestLockExcludesAnotherHolder proves a second holder of the same lock file, as another process on the state volume
// would open it, waits until the first lets it go.
func TestLockExcludesAnotherHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "append.lock")
	unlock, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	var released atomic.Bool
	got := make(chan bool)
	go func() {
		second, err := Lock(path)
		if err != nil {
			got <- false
			return
		}
		got <- released.Load()
		_ = second()
	}()
	released.Store(true)
	if err := unlock(); err != nil {
		t.Fatal(err)
	}
	if !<-got {
		t.Fatal("got the lock taken twice at once")
	}
	if _, err := Lock(filepath.Join(path, "missing", "x.lock")); err == nil {
		t.Fatal("got a lock file under a missing folder")
	}
}

// TestWriteOnceIsAtomic proves a write leaves the whole bytes under the name with mode 0600 and no temporary file,
// and a second write under the same name fails with fs.ErrExist and keeps the first bytes.
func TestWriteOnceIsAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "1-policy.json")
	if err := WriteOnce(path, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := WriteOnce(path, []byte("second")); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("got %v, want fs.ErrExist", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("got %v %v, want the one file and no temporary file", entries, err)
	}
	info, err := os.Stat(path)
	raw, _ := os.ReadFile(filepath.Clean(path))
	if err != nil || info.Mode().Perm() != 0o600 || string(raw) != "first" {
		t.Fatalf("got %v %v %q, want the first bytes with mode 0600", info, err, raw)
	}
	if err := WriteOnce(filepath.Join(dir, "missing", "x"), nil); err == nil {
		t.Fatal("got a write under a missing folder")
	}
	if err := syncFolder(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("got a missing folder synced")
	}
}
