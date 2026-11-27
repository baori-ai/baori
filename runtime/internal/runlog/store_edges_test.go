package runlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const badEnvironment = "Bad Env"

// blockedStore is a store whose folder for the test environment is a plain file, so every listing of it fails.
func blockedStore(t *testing.T) *Store {
	t.Helper()
	store, _ := newStore(t)
	if err := os.WriteFile(filepath.Join(store.Dir, TestEnvironment), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return store
}

// @obligation AC-27 EF-16
// TestEF16AC27StoreRefusesWhatItCannotKeepSafely proves an environment that is not a name, a store folder that is a
// file and a stem past the integer range are refused by every store door.
func TestEF16AC27StoreRefusesWhatItCannotKeepSafely(t *testing.T) {
	store := blockedStore(t)
	if _, _, _, ok := parseStem("9999999999999999999_run.json"); ok {
		t.Fatal("want a start time past the integer range refused")
	}
	if _, _, _, ok := parseStem("nonsense.json"); ok {
		t.Fatal("want a name that is not a stem refused")
	}
	if _, err := store.list(badEnvironment); err == nil {
		t.Fatal("want list to refuse a bad environment")
	}
	if _, err := store.list(TestEnvironment); err == nil {
		t.Fatal("want list to refuse a folder that is a file")
	}
	if err := store.remove(badEnvironment, stemOf(start, "r")); err == nil {
		t.Fatal("want remove to refuse a bad environment")
	}
	checkBlocked(t, store)
}

// checkBlocked proves the writing doors refuse a bad environment and a folder that is a file.
func checkBlocked(t *testing.T, store *Store) {
	t.Helper()
	if err := store.append(badEnvironment, "r", start, entry{Step: "s"}); err == nil {
		t.Fatal("want append to refuse a bad environment")
	}
	if err := store.append(TestEnvironment, "r", start, entry{Step: "s"}); err == nil {
		t.Fatal("want append to refuse a folder that is a file")
	}
	if err := store.capEnvironment(TestEnvironment, ""); err == nil {
		t.Fatal("want the cap to refuse a folder that is a file")
	}
	if _, err := store.Read(Query{Environment: TestEnvironment, Limit: 1}); err == nil {
		t.Fatal("want read to refuse a folder that is a file")
	}
	if err := (&Store{Dir: filepath.Join(store.Dir, TestEnvironment, "sub")}).append(
		envStage, "r", start, entry{Step: "s"}); err == nil {
		t.Fatal("want append to refuse a store folder it cannot make")
	}
}

// @obligation AC-27 EF-16
// TestEF16AC27AFreshStoreContinuesAnExistingRunAndSkipsBrokenFiles proves a restarted store finds the file of a run
// it holds, keeps adding to it, refuses to grow a file that does not read and leaves unrelated files unread.
func TestEF16AC27AFreshStoreContinuesAnExistingRunAndSkipsBrokenFiles(t *testing.T) {
	store, clock := newStore(t)
	record(t, writerFor(store, TestEnvironment), runOne, start, Step{Step: "a", At: start})
	again := &Store{Dir: store.Dir, Now: clock.Now}
	record(t, writerFor(again, TestEnvironment), runOne, start.Add(time.Hour), Step{Step: "b", At: start})
	if got := readAll(t, again, TestEnvironment); len(got.Runs) != 1 || len(got.Runs[0].Steps) != 2 {
		t.Fatalf("got %+v, want one run with two steps", got.Runs)
	}
	folder := filepath.Join(store.Dir, TestEnvironment)
	broken := filepath.Join(folder, stemOf(start.Add(time.Minute), "bad")+fileExt)
	if err := os.WriteFile(broken, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "note.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, store, TestEnvironment); len(got.Runs) != 1 {
		t.Fatalf("got %d runs, want the broken file skipped", len(got.Runs))
	}
	w := writerFor(store, TestEnvironment)
	if err := w.Record("bad", start.Add(time.Minute), Step{Step: "s", At: start}); err == nil {
		t.Fatal("want a run file that does not read refused")
	}
}

// @obligation AC-27 EF-16
// TestEF16AC27ACapDropsTheStepWhenEvenItsMetadataIsTooBig proves a run past its byte cap takes no more steps, and the
// environment cap never deletes the run just written even when that run alone is past the cap.
func TestEF16AC27ACapDropsTheStepWhenEvenItsMetadataIsTooBig(t *testing.T) {
	store, _ := newStore(t)
	store.runCap = 10
	record(t, writerFor(store, TestEnvironment), runOne, start, Step{Step: "s", At: start})
	if stems, _ := store.list(TestEnvironment); len(stems) != 0 {
		t.Fatalf("got %v, want no file for a step past the cap", stems)
	}
	store, _ = newStore(t)
	store.envCap = 1
	w := writerFor(store, TestEnvironment)
	record(t, w, "r1", start, Step{Step: "s", At: start})
	record(t, w, "r2", start.Add(time.Minute), Step{Step: "s", At: start})
	if got := readAll(t, store, TestEnvironment); len(got.Runs) != 1 || got.Runs[0].RunID != "r2" {
		t.Fatalf("got %+v, want only the run just written", got.Runs)
	}
	if err := writeFile(filepath.Join(store.Dir, "missing"), "x", nil); err == nil {
		t.Fatal("want a write into a missing folder refused")
	}
	folder := filepath.Join(store.Dir, "dir")
	if err := os.MkdirAll(filepath.Join(folder, "target", "inner"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(folder, filepath.Join(folder, "target"), []byte("x")); err == nil {
		t.Fatal("want a rename over a folder refused")
	}
	if left, _ := filepath.Glob(filepath.Join(folder, ".run-*")); len(left) != 0 {
		t.Fatalf("got %v, want no temporary file left", left)
	}
	if got := truncate(strings.Repeat("a", 5), 3); got != "aaa" {
		t.Fatalf("got %q", got)
	}
}
