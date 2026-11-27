package driver_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

func variablesOf(t *testing.T, fake *fakeAWS) map[string]any {
	t.Helper()
	if len(fake.functions) != 1 {
		t.Fatalf("the fake holds %d functions, want one", len(fake.functions))
	}
	for _, held := range fake.functions {
		environment, _ := held.config["Environment"].(map[string]any)
		variables, _ := environment["Variables"].(map[string]any)
		return variables
	}
	return nil
}

// @obligation AC-4 EF-04
func TestAC4EF04TheFunctionKeepsTheFirstTrustPolicySetting(t *testing.T) {
	fake := newFakeAWS(t)
	h := newHarness(t, fake.url, drivertest.NewSigner(t), scheduler.NewManualClock(noon()))
	ctx := context.Background()
	location, err := h.driver.CreateLocation(ctx, drivers.Location{Account: account, Region: region})
	if err != nil {
		t.Fatal(err)
	}
	for _, digest := range []string{drivertest.Digest(1), drivertest.Digest(2)} {
		if _, err := h.driver.AttachEnvironment(ctx, location, drivers.Environment{
			Name: envName, Company: company,
			Settings: map[string]string{"BAORI_TRUST_POLICY_DIGEST": digest, "BAORI_TARGET": "elsewhere"},
		}); err != nil {
			t.Fatal(err)
		}
	}
	variables := variablesOf(t, fake)
	if variables["BAORI_TRUST_POLICY_DIGEST"] != drivertest.Digest(1) || variables["BAORI_TARGET"] != "aws" {
		t.Fatalf("the function holds %v, want the first digest and the driver's own target", variables)
	}
}
