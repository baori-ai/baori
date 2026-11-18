package embedded_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/claims"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/controls"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

// AC-1: the store conformance suite passes on the embedded store.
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

func TestAC62SignInConformanceOnTheEmbeddedStore(t *testing.T) {
	conformance.SignIns(t, conformance.SignInHarness{
		Fresh: func(t *testing.T) store.SignIns {
			t.Helper()
			made := open(t, pathIn(t))
			t.Cleanup(func() { _ = made.Close() })
			return made
		},
		Reopen: func(t *testing.T, s store.SignIns) store.SignIns {
			t.Helper()
			held, _ := s.(*embedded.Store)
			if err := held.Close(); err != nil {
				t.Fatalf("closing: %v", err)
			}
			return open(t, held.Path())
		},
	})
}

func TestAC121ClaimsConformanceOnTheEmbeddedStore(t *testing.T) {
	claims.Run(t, claims.Harness{Fresh: func(t *testing.T) store.Store {
		t.Helper()
		made := open(t, pathIn(t))
		t.Cleanup(func() { _ = made.Close() })
		return made
	}})
}

// AC-26: the controls conformance suite passes on the embedded store.
func TestAC26ControlsConformanceOnTheEmbeddedStore(t *testing.T) {
	controls.Run(t, controls.Harness{
		Fresh: func(t *testing.T) store.Store {
			t.Helper()
			made := open(t, pathIn(t))
			t.Cleanup(func() { _ = made.Close() })
			return made
		},
		StepDown: func(ctx context.Context, s store.Store) error {
			held, _ := s.(*embedded.Store)
			return held.StepDown(ctx)
		},
	})
}
