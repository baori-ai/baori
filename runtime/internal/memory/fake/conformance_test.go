package fake_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory/conformance"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

func fresh() wire.Driver {
	return fake.New()
}

func TestMemoryConformanceDriverChecksOnTheFake(t *testing.T) {
	conformance.Driver(t, conformance.Harness{Fresh: fresh})
}

func TestMemoryConformanceGuardChecksOnTheFake(t *testing.T) {
	conformance.Guard(t, fresh)
}
