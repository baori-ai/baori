package fixit

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/seams/seamstest"
)

// stagingName is the environment most tests count.
const stagingName = "staging"

func open(t *testing.T, dir string) *Counter {
	t.Helper()
	counter, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return counter
}

// @obligation UE-22
// @obligation AC-31
// TestUE22FailedTriesRiseAndResetOnLive proves the count rises on each failed try, is per environment, resets when the
// environment goes live and is kept across a restart.
func TestUE22FailedTriesRiseAndResetOnLive(t *testing.T) {
	dir := t.TempDir()
	counter := open(t, dir)
	for want := 1; want <= 3; want++ {
		if got, err := counter.Failed(t.Context(), stagingName); err != nil || got != want {
			t.Fatalf("got %d %v, want %d", got, err, want)
		}
	}
	if _, err := counter.Failed(t.Context(), "demo"); err != nil {
		t.Fatal(err)
	}
	restarted := open(t, dir)
	checkRestart(t, dir, restarted)
}

// checkRestart proves the counts survive a restart, stay apart per environment and reset on live.
func checkRestart(t *testing.T, dir string, restarted *Counter) {
	t.Helper()
	if got, _ := restarted.Count(t.Context(), stagingName); got != 3 {
		t.Fatalf("got %d after a restart, want 3", got)
	}
	if got, _ := restarted.Count(t.Context(), "demo"); got != 1 {
		t.Fatalf("got %d, want the count of another environment kept apart", got)
	}
	if err := restarted.Live(t.Context(), stagingName); err != nil {
		t.Fatal(err)
	}
	if got, _ := open(t, dir).Count(t.Context(), stagingName); got != 0 {
		t.Fatalf("got %d, want 0 after a live success", got)
	}
	if got, _ := restarted.Count(t.Context(), "never-seen"); got != 0 {
		t.Fatalf("got %d, want 0 for an unknown environment", got)
	}
	if err := restarted.Live(t.Context(), "never-seen"); err != nil {
		t.Fatal(err)
	}
	checkMode(t, dir)
}

func checkMode(t *testing.T, dir string) {
	t.Helper()
	info, err := os.Stat(filepath.Join(dir, folderName, fileName))
	if err != nil || info.Mode().Perm() != fileMode {
		t.Fatalf("got %v %v, want a file only the connector's user reads", info, err)
	}
}

// @obligation UE-22
// TestUE22TheCounterPassesTheSeamContract runs the shared seam contract on the persisted counter.
func TestUE22TheCounterPassesTheSeamContract(t *testing.T) {
	seamstest.TryCounter(t, open(t, t.TempDir()))
}

// @obligation UE-22
// TestUE22RecordCountsFailuresAndResetsOnLive proves a failed run counts, a live run resets, a refusal before the run
// and a production environment change nothing.
func TestUE22RecordCountsFailuresAndResetsOnLive(t *testing.T) {
	counter := open(t, t.TempDir())
	steps := []struct {
		production bool
		outcome    seams.Outcome
		want       int
	}{
		{false, seams.Outcome{Stage: seams.StageFailed}, 1},
		{false, seams.Outcome{Stage: seams.StageFailed, Code: "build-failed"}, 2},
		{false, seams.Outcome{Stage: seams.StageReceived, Code: "release-outside-policy"}, 2},
		{true, seams.Outcome{Stage: seams.StageFailed}, 2},
		{false, seams.Outcome{Stage: seams.StageLive}, 0},
	}
	for _, step := range steps {
		if err := counter.Record(t.Context(), stagingName, step.production, step.outcome); err != nil {
			t.Fatal(err)
		}
		if got, _ := counter.Count(t.Context(), stagingName); got != step.want {
			t.Fatalf("after %+v got %d, want %d", step, got, step.want)
		}
	}
}

// @obligation UE-22
// @obligation AC-31
// TestUE22RowsAreTheObservedBlock proves observed state lists each environment with failed tries, by name, and none
// when no environment has any.
func TestUE22RowsAreTheObservedBlock(t *testing.T) {
	counter := open(t, t.TempDir())
	if rows := counter.Rows(t.Context()); rows != nil {
		t.Fatalf("got %+v, want no block", rows)
	}
	for _, name := range []string{stagingName, "demo", stagingName} {
		if _, err := counter.Failed(t.Context(), name); err != nil {
			t.Fatal(err)
		}
	}
	want := []egret.ObservedFixIt{{Environment: "demo", FailedTries: 1}, {Environment: stagingName, FailedTries: 2}}
	rows := counter.Rows(t.Context())
	if len(rows) != 2 || rows[0] != want[0] || rows[1] != want[1] {
		t.Fatalf("got %+v, want %+v", rows, want)
	}
}

// @obligation UE-22
// TestUE22BadNamesAreRefused proves a name that is not an environment is refused with an error that says the fix.
func TestUE22BadNamesAreRefused(t *testing.T) {
	counter := open(t, t.TempDir())
	for _, name := range []string{"", "Staging", "two words", "../x"} {
		if _, err := counter.Failed(t.Context(), name); !errors.Is(err, ErrEnvironment) {
			t.Fatalf("got %q counted", name)
		}
		if err := counter.Live(t.Context(), name); !errors.Is(err, ErrEnvironment) {
			t.Fatalf("got %q reset", name)
		}
		if got, err := counter.Count(t.Context(), name); got != 0 || err != nil {
			t.Fatalf("got %d %v, want 0 for a name that is not one", got, err)
		}
	}
}

// @obligation UE-22
// TestUE22FilesThatDoNotReadAreRefused proves a counts file that does not read or holds a value that is not a
// count, and a folder that cannot be made, are each refused at open.
func TestUE22FilesThatDoNotReadAreRefused(t *testing.T) {
	for name, content := range map[string]string{
		"not json": "{", "a negative count": `{stagingName:-1}`, "a bad name": `{"Two Words":1}`,
		"an over count": `{stagingName:9999999}`,
	} {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, folderName), folderMode); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, folderName, fileName), []byte(content), fileMode); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(dir); err == nil {
			t.Fatalf("%s: got a counts file that does not read accepted", name)
		}
	}
	file := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(file, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(file); err == nil {
		t.Fatal("got a folder that cannot be made accepted")
	}
}

// @obligation UE-22
// TestUE22AnUnwritableFolderFailsLoudly proves a failed write is returned, not swallowed.
func TestUE22AnUnwritableFolderFailsLoudly(t *testing.T) {
	dir := t.TempDir()
	counter := open(t, dir)
	folder := filepath.Join(dir, folderName)
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(folder, []byte("not a folder"), fileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := counter.Failed(t.Context(), stagingName); err == nil {
		t.Fatal("got a count kept though the folder cannot be written")
	}
}

// @obligation UE-22
// TestUE22ACountsFileThatStopsReadingFailsEveryCall proves a counts file damaged after the server started fails each
// call with an error, and observed state reports no made-up number.
func TestUE22ACountsFileThatStopsReadingFailsEveryCall(t *testing.T) {
	dir := t.TempDir()
	counter := open(t, dir)
	if err := os.WriteFile(filepath.Join(dir, folderName, fileName), []byte("{"), fileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := counter.Failed(t.Context(), stagingName); err == nil {
		t.Fatal("got a failed try counted over a damaged file")
	}
	if err := counter.Live(t.Context(), stagingName); err == nil {
		t.Fatal("got a reset over a damaged file")
	}
	if _, err := counter.Count(t.Context(), stagingName); err == nil {
		t.Fatal("got a count read from a damaged file")
	}
	if rows := counter.Rows(t.Context()); rows != nil {
		t.Fatalf("got %+v, want no rows from a damaged file", rows)
	}
	if err := counter.Record(t.Context(), stagingName, false, seams.Outcome{Stage: seams.StageFailed}); err == nil {
		t.Fatal("got a failed run recorded over a damaged file")
	}
}

// @obligation UE-22
// TestUE22ATornDirectoryFailsTheWrite proves a counts file that cannot be replaced is an error.
func TestUE22ATornDirectoryFailsTheWrite(t *testing.T) {
	dir := t.TempDir()
	counter := open(t, dir)
	if _, err := counter.Failed(t.Context(), stagingName); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, folderName, fileName)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path, "held"), folderMode); err != nil {
		t.Fatal(err)
	}
	if _, err := counter.Failed(t.Context(), "demo"); err == nil {
		t.Fatal("got a count written over a folder")
	}
}

// @obligation UE-22
// TestUE22RowsStopAtTheContractLimit proves observed state lists at most 51 environments.
func TestUE22RowsStopAtTheContractLimit(t *testing.T) {
	dir := t.TempDir()
	counter := open(t, dir)
	many := map[string]int{}
	for i := range 60 {
		many["env-"+strconv.Itoa(1000+i)] = i + 1
	}
	raw, err := json.Marshal(many)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, folderName, fileName), raw, fileMode); err != nil {
		t.Fatal(err)
	}
	if got := len(counter.Rows(t.Context())); got != maxRows {
		t.Fatalf("got %d rows, want %d", got, maxRows)
	}
}

// @obligation AC-704
// TestAC704AWaitsFileThatCannotBeReadFailsEveryCallThatNeedsIt proves a waits file that is not a file is an error for
// each call that reads it, never a wait that is silently dropped or invented.
func TestAC704AWaitsFileThatCannotBeReadFailsEveryCallThatNeedsIt(t *testing.T) {
	dir := t.TempDir()
	counter := open(t, dir)
	if err := os.MkdirAll(filepath.Join(dir, folderName, waitingName, "held"), folderMode); err != nil {
		t.Fatal(err)
	}
	if _, err := counter.WaitingOnPerson(t.Context(), stagingName); err == nil {
		t.Fatal("got a wait read from a folder")
	}
	if err := counter.WaitOnPerson(t.Context(), stagingName); err == nil {
		t.Fatal("got a wait marked over a folder")
	}
	if err := counter.PolicySigned(t.Context(), []string{stagingName}); err == nil {
		t.Fatal("got a wait ended over a folder")
	}
	if err := counter.Live(t.Context(), stagingName); err == nil {
		t.Fatal("got a reset over a folder")
	}
	if err := counter.Record(t.Context(), stagingName, false, seams.Outcome{Stage: seams.StageLive}); err == nil {
		t.Fatal("got a live run recorded over a folder")
	}
}
