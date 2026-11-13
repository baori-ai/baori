// Package storetest opens the store a Go test runs on: the in-memory store by default, or a fresh embedded file when
// BAORI_TEST_STORE is embedded, so a suite such as the guard-load acceptance proofs runs on the store a guard keeps.
package storetest

import (
	"context"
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
func Open(t testing.TB) store.Store {
	t.Helper()
	if !OnEmbedded() {
		return memory.New()
	}
	opened, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "storage", "baori.db"))
	if err != nil {
		t.Fatalf("opening the embedded test store: %v", err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	return opened
}

// OnEmbedded says whether the tests run on the embedded store.
func OnEmbedded() bool {
	return getenv(Variable) == Embedded
}
