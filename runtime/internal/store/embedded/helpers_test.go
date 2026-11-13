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

// drivers opens a fresh embedded store per driver of a kind, and a restart closes it and opens the same file again.
func drivers[D comparable](t *testing.T, of func(*embedded.Store) D) (fresh func() D, restart func(D) D) {
	t.Helper()
	held := map[D]*embedded.Store{}
	opened := func(path string) D {
		s := open(t, path)
		t.Cleanup(func() { _ = s.Close() })
		driver := of(s)
		held[driver] = s
		return driver
	}
	restart = func(d D) D {
		s := held[d]
		if err := s.Close(); err != nil {
			t.Fatalf("closing: %v", err)
		}
		return opened(s.Path())
	}
	return func() D { return opened(pathIn(t)) }, restart
}
