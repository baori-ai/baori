// Package storetest opens the store a Go test runs on: the in-memory store by default, or a fresh embedded file when
// BAORI_TEST_STORE is embedded, so a suite such as the guard-load acceptance proofs runs on the store a guard keeps.
package storetest

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// Variable names the environment variable that chooses the store. Embedded is the value that picks the file, and Memory
// the name of the store it picks otherwise.
const (
	Variable = "BAORI_TEST_STORE"
	Embedded = "embedded"
	Memory   = "memory"
)

// Open gives the store the environment chooses, closed when the test ends.
func Open(tb testing.TB) store.Store {
	tb.Helper()
	if OnEmbedded() {
		return OpenNamed(tb, Embedded)
	}
	return OpenNamed(tb, Memory)
}

// OpenNamed gives the store of that name whatever the environment chooses, closed when the test ends, so one test can
// run on both.
func OpenNamed(tb testing.TB, name string) store.Store {
	tb.Helper()
	if name == Memory {
		return memory.New()
	}
	if name != Embedded {
		tb.Fatalf("there is no test store named %q", name)
	}
	opened, err := embedded.Open(context.Background(), filepath.Join(tb.TempDir(), "storage", "baori.db"))
	if err != nil {
		tb.Fatalf("opening the embedded test store: %v", err)
	}
	tb.Cleanup(func() { _ = opened.Close() })
	return opened
}

// OnEmbedded says whether the tests run on the embedded store.
func OnEmbedded() bool {
	return os.Getenv(Variable) == Embedded
}

// LoadThresholds reads the runs, the p95 and how many answer at once, as test/guard-load-acceptance.test.ts states them
// in BAORI_LOAD_RUNS, BAORI_LOAD_ANSWER_P95_MS and BAORI_LOAD_ANSWERERS. A load test runs only when that suite gives
// them, without the race detector, and is skipped otherwise.
func LoadThresholds(tb testing.TB) (int, time.Duration, int) {
	tb.Helper()
	runs, runsErr := strconv.Atoi(os.Getenv("BAORI_LOAD_RUNS"))
	p95, p95Err := strconv.Atoi(os.Getenv("BAORI_LOAD_ANSWER_P95_MS"))
	answerers, answerersErr := strconv.Atoi(os.Getenv("BAORI_LOAD_ANSWERERS"))
	if runsErr != nil || p95Err != nil || answerersErr != nil {
		tb.Skip("test/guard-load-acceptance.test.ts runs this with its stated thresholds")
	}
	return runs, time.Duration(p95) * time.Millisecond, answerers
}
