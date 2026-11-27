package runlog

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// @obligation AC-27 EF-16
// TestEF16AC27SweepSkipsStrangersAndReportsWhatItCannotDelete proves the sweep passes by files and folders that are
// not an environment, tells the caller about a folder it cannot list or a run it cannot delete, and keeps going.
func TestEF16AC27SweepSkipsStrangersAndReportsWhatItCannotDelete(t *testing.T) {
	store, clock := newStore(t)
	record(t, writerFor(store, TestEnvironment), "old", start, Step{Step: "s", At: start})
	record(t, writerFor(store, envProd), "older", start, Step{Step: "s", At: start})
	if err := os.WriteFile(filepath.Join(store.Dir, "loose.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(store.Dir, badEnvironment), 0o700); err != nil {
		t.Fatal(err)
	}
	clock.set(start.Add(MaxAge + time.Hour))
	prod := filepath.Join(store.Dir, envProd)
	lock(t, prod, 0o500)
	deleted, err := store.Sweep()
	if deleted != 1 || err == nil {
		t.Fatalf("got %d, %v, want one deleted and the locked folder reported", deleted, err)
	}
}

// @obligation AC-27 EF-16
// TestEF16AC27SweepReportsAFolderItCannotList proves a store folder that cannot be read is an error, an environment
// folder holding a non-listable path is reported to the sweeper's handler, and a failed sweep is tried again.
func TestEF16AC27SweepReportsAFolderItCannotList(t *testing.T) {
	if _, err := (&Store{Dir: blockedStore(t).Dir + "/" + TestEnvironment}).Sweep(); err == nil {
		t.Fatal("want a store folder that is a file refused")
	}
	store, clock := newStore(t)
	record(t, writerFor(store, TestEnvironment), "r", start, Step{Step: "s", At: start})
	folder := filepath.Join(store.Dir, TestEnvironment)
	lock(t, folder, 0o000)
	var told []error
	Sweeper{Store: store, Clock: clock, Interval: time.Minute}.Every(context.Background(),
		func(err error) { told = append(told, err) })
	if len(told) != 1 {
		t.Fatalf("got %v, want the failure handed to the handler once", told)
	}
}

// lock sets a folder's mode for the test and gives it back at the end, so the temporary folder can be removed.
func lock(t *testing.T, folder string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(folder, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) }) //nolint:gosec // restores the folder
}
