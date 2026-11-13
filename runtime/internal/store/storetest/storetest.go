// Package storetest opens the store a Go test runs on: the in-memory store by default, or a fresh embedded file when
// BAORI_TEST_STORE is embedded, so a suite such as the guard-load acceptance proofs runs on the store a guard keeps.
package storetest

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// Variable names the environment variable that chooses the store, and Embedded the value that picks the file.
const (
	Variable = "BAORI_TEST_STORE"
	Embedded = "embedded"
)

// Open gives the store the environment chooses, closed when the test ends.
func Open(tb testing.TB) store.Store {
	tb.Helper()
	if !OnEmbedded() {
		return memory.New()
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
