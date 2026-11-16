package storetest

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func TestTheMemoryStoreIsTheDefault(t *testing.T) {
	t.Setenv(Variable, "")
	if _, isMemory := Open(t).(*memory.Store); !isMemory {
		t.Fatal("no variable did not give the memory store")
	}
}

func TestTheVariableChoosesAFreshEmbeddedFile(t *testing.T) {
	t.Setenv(Variable, Embedded)
	if _, isFile := Open(t).(*embedded.Store); !isFile {
		t.Fatal("the variable did not give the embedded store")
	}
}

// refusing is a test whose folder cannot hold the store, and whose Fatalf records the reason and stops the call.
type refusing struct {
	testing.TB
	folder string
	reason string
}

func (r *refusing) TempDir() string { return r.folder }

func (r *refusing) Fatalf(format string, args ...any) {
	r.reason = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func TestAStoreThatCannotOpenFailsTheTestWithTheReason(t *testing.T) {
	t.Setenv(Variable, Embedded)
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	refused := &refusing{TB: t, folder: blocked}
	done := make(chan struct{})
	go func() {
		defer close(done)
		Open(refused)
	}()
	<-done
	if !strings.Contains(refused.reason, "opening the embedded test store") {
		t.Fatalf("the failure said %q", refused.reason)
	}
}

func TestTheLoadThresholdsAreReadAsTheSuiteStatesThem(t *testing.T) {
	t.Setenv("BAORI_LOAD_RUNS", "1000")
	t.Setenv("BAORI_LOAD_ANSWER_P95_MS", "50")
	t.Setenv("BAORI_LOAD_ANSWERERS", "8")
	if runs, p95, answerers := LoadThresholds(t); runs != 1000 || p95.Milliseconds() != 50 || answerers != 8 {
		t.Fatalf("read %d, %s, %d", runs, p95, answerers)
	}
	t.Run("without them the load test does not run", func(t *testing.T) {
		t.Setenv("BAORI_LOAD_RUNS", "")
		LoadThresholds(t)
		t.Error("the load test ran with no thresholds")
	})
}

func TestAStepStatementThatCreatesOrAddsWithoutIfNotExistsIsNamedAsNotRerunnable(t *testing.T) {
	for _, c := range []struct {
		statement string
		named     bool
	}{
		{`CREATE TABLE runs (id TEXT)`, true},
		{`CREATE TABLE IF NOT EXISTS runs (id TEXT)`, false},
		{`CREATE UNIQUE INDEX runs_id ON runs (id)`, true},
		{`CREATE INDEX IF NOT EXISTS runs_id ON runs (id)`, false},
		{`CREATE VIRTUAL TABLE IF NOT EXISTS words USING fts5(words)`, false},
		{`ALTER TABLE runs ADD COLUMN agent TEXT`, true},
		{`ALTER TABLE runs ADD COLUMN IF NOT EXISTS agent TEXT`, false},
		{`DROP INDEX IF EXISTS runs_id`, false},
		{"\n\t\tCREATE TABLE padded (id TEXT)", true},
	} {
		if got := len(NotRerunnable([][]string{{c.statement}})) == 1; got != c.named {
			t.Errorf("%q named %v, want %v", c.statement, got, c.named)
		}
	}
}
