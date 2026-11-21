//go:build dockerproofs

package driver_test

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// emulatorKey names the layer 2 emulator's address, set once docker/compose.aws.yaml is up.
const emulatorKey = "BAORI_TEST_AWS_EMULATOR"

// @obligation AC-69
func TestAwsDriverPassesDrivertestOnTheEmulator(t *testing.T) {
	endpoint := os.Getenv(emulatorKey)
	if endpoint == "" {
		t.Fatal(emulatorKey + " is not set; bring up docker/compose.aws.yaml to run this proof")
	}
	drivertest.Run(t, func(t drivertest.T) drivertest.Setup {
		trusted := drivertest.NewSigner(t)
		suffix := make([]byte, 3)
		_, _ = rand.Read(suffix)
		return newHarness(t, endpoint, trusted, nil).setup(t, trusted, "acme"+hex.EncodeToString(suffix))
	})
}
