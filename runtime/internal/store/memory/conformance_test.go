package memory_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/claims"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/controls"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func TestStoreConformanceOnTheMemoryStore(t *testing.T) {
	conformance.Store(t, conformance.Harness{Fresh: func(*testing.T) store.Store { return memory.New() }})
}

func TestAC121ClaimsConformanceOnTheMemoryStore(t *testing.T) {
	claims.Run(t, claims.Harness{
		Fresh:  func(*testing.T) store.Store { return memory.New() },
		Second: func(_ *testing.T, s store.Store) store.Store { return s },
	})
}

// AC-26: the controls conformance suite passes on the memory store.
func TestAC26ControlsConformanceOnTheMemoryStore(t *testing.T) {
	controls.Run(t, controls.Harness{Fresh: func(*testing.T) store.Store { return memory.New() }})
}
