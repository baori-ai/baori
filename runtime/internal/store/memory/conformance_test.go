package memory_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func TestStoreConformanceOnTheMemoryStore(t *testing.T) {
	conformance.Store(t, conformance.Harness{Fresh: func(*testing.T) store.Store { return memory.New() }})
}
