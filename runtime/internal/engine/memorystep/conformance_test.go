package memorystep_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory/conformance"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

func TestTheGuardChecksOfTheConformanceSuiteHoldOverThisStep(t *testing.T) {
	conformance.Guard(t, func() wire.Driver { return fake.New() })
}
