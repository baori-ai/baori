package fake_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/conformance"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

func fresh() wire.Driver {
	return fake.New()
}

func TestKnowledgeConformanceDriverChecksOnTheFake(t *testing.T) {
	conformance.Driver(t, conformance.Harness{Fresh: fresh})
}

func TestKnowledgeConformanceGuardChecksOnTheFake(t *testing.T) {
	conformance.Guard(t, fresh)
}
