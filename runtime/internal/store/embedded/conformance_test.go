package embedded_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func TestAC1StoreConformanceOnTheEmbeddedStore(t *testing.T) {
	conformance.Store(t, conformance.Harness{
		Fresh: func(t *testing.T) store.Store {
			t.Helper()
			return open(t, pathIn(t))
		},
		Reopen: func(t *testing.T, s store.Store) store.Store {
			t.Helper()
			held, _ := s.(*embedded.Store)
			if err := held.Close(); err != nil {
				t.Fatalf("closing: %v", err)
			}
			return open(t, held.Path())
		},
		Crash: func(t *testing.T, s store.Store) store.Store {
			t.Helper()
			held, _ := s.(*embedded.Store)
			held.Abandon()
			return open(t, held.Path())
		},
	})
}
