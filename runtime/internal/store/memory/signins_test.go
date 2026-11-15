package memory_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func TestAC62SignInConformanceOnTheMemoryStore(t *testing.T) {
	conformance.SignIns(t, conformance.SignInHarness{Fresh: func(*testing.T) store.SignIns { return memory.NewSignIns() }})
}
