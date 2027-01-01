package driver_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// @obligation AC-43
func TestAC43TwoApplicationsShareNoRoleQueueStoreOrSecretsPath(t *testing.T) {
	h := newHarness(t, newFakeAWS(t).url, drivertest.NewSigner(t), scheduler.NewManualClock(noon()))
	location, err := h.driver.CreateLocation(t.Context(), drivers.Location{
		Account: account, Region: region, Tags: map[string]string{drivercommon.TagOwner: "whoever made the location"},
	})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[driver.Resource]string{}
	for _, application := range []string{"shop", "desk"} {
		ref, err := h.driver.AttachEnvironment(t.Context(), location, drivers.Environment{
			Name: envName, Company: company, Application: application,
		})
		if err != nil {
			t.Fatalf("AC-43 attaching %s: %v", application, err)
		}
		resources, err := driver.Resources(ref)
		if err != nil || len(resources) != 10 {
			t.Fatalf("AC-43 %s has the resources %v (%v)", application, resources, err)
		}
		for _, resource := range resources {
			if other := seen[resource]; other != "" {
				t.Errorf("AC-43 %s and %s share the %s %s", other, application, resource.Kind, resource.Name)
			}
			seen[resource] = application
		}
		checkOwnerTag(t, h, ref, application)
	}
}

func checkOwnerTag(t *testing.T, h *harness, ref drivers.EnvironmentRef, owner string) {
	t.Helper()
	items, err := h.driver.Inventory(t.Context(), ref.Location)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Tags[driver.TagEnvironment] == ref.ID && item.Tags[drivercommon.TagOwner] != owner {
			t.Errorf("AC-43 %s names the owner %q, want %s", item.ID, item.Tags[drivercommon.TagOwner], owner)
		}
	}
}

// @obligation AC-44
func TestAC44AnOwnerThatCannotBeReadStopsTheAttach(t *testing.T) {
	fake := newFakeAWS(t)
	h := newHarness(t, fake.url, drivertest.NewSigner(t), scheduler.NewManualClock(noon()))
	place := drivers.Location{Account: account, Region: region}
	kept := drivers.Environment{Name: envName, Attached: foreignID}
	if err := h.driver.CheckOwner(t.Context(), place, kept); !errors.Is(err, driver.ErrLocation) {
		t.Errorf("AC-44 a kept id this driver never made gave %v", err)
	}
	if err := h.driver.CheckOwner(t.Context(), drivers.Location{}, kept); !errors.Is(err, driver.ErrLocation) {
		t.Errorf("AC-44 no location gave %v", err)
	}
	if got := h.setup(t, h.trusted, company).Changes(); got != 0 {
		t.Errorf("AC-44 the refusals made %d changes", got)
	}
}
