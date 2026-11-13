package knowledgestep_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/conformance"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

func TestTheGuardChecksOfTheConformanceSuiteHoldOverThisStep(t *testing.T) {
	conformance.Guard(t, func() wire.Driver { return fake.New() })
}
