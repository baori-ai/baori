package gcp_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// @obligation AC-47
func TestAC47TheGoogleCloudDriverPassesDrivertestOnFakesOfTheDocumentedShapes(t *testing.T) {
	drivertest.Run(t, func(t drivertest.T) drivertest.Setup {
		trusted := drivertest.NewSigner(t)
		return newHarness(t, trusted).setup(t, trusted)
	})
}
