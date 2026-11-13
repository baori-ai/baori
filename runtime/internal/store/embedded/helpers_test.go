package embedded_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func pathIn(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "storage", "baori.db")
}

func open(t *testing.T, path string) *embedded.Store {
	t.Helper()
	s, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("opening the store: %v", err)
	}
	return s
}
