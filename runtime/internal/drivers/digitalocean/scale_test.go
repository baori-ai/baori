package digitalocean_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/digitalocean"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

func TestApplyScalingPicksTheSmallestSizeThatHoldsTheMemoryAndKeepsOneInstance(t *testing.T) {
	h, _, environment := attached(t)
	scaling := drivers.Scaling{Lanes: 4, Reserved: 1, MemoryMB: 1500}
	if err := h.driver.ApplyScaling(t.Context(), environment, scaling); err != nil {
		t.Fatal(err)
	}
	if got := service(h.fake); got["instance_size_slug"] != "apps-s-1vcpu-2gb" || got["instance_count"] != float64(1) {
		t.Fatalf("the service is %v, want the 2 GB size and one instance", got)
	}
	before := h.changes()
	err := h.driver.ApplyScaling(t.Context(), environment, drivers.Scaling{Lanes: 4})
	if err != nil || h.changes() != before {
		t.Fatalf("a scaling with no memory gave %v and %d changes, want none", err, h.changes()-before)
	}
}

func TestApplyScalingRefusesWhatItCannotApply(t *testing.T) {
	h, _, environment := attached(t)
	for _, scaling := range []drivers.Scaling{{Lanes: -1}, {Lanes: 1, Reserved: 2}, {MemoryMB: 1 << 20}} {
		if err := h.driver.ApplyScaling(t.Context(), environment, scaling); !errors.Is(err, digitalocean.ErrScaling) {
			t.Fatalf("got %v for %+v, want ErrScaling", err, scaling)
		}
	}
}

func TestEmergencyStopPutsTheAppInMaintenanceAndApplyScalingLiftsIt(t *testing.T) {
	h, s, environment := attached(t)
	drivertest.Deploy(t, s, environment, 1)
	if err := h.driver.EmergencyStop(t.Context(), environment); err != nil {
		t.Fatal(err)
	}
	if code, _ := h.driver.Health(t.Context(), environment); code.Code != digitalocean.HealthStopped {
		t.Fatalf("the health is %v, want stopped", code)
	}
	drivertest.Deploy(t, s, environment, 2)
	if h.fake.apps[0].spec["maintenance"] == nil {
		t.Fatal("a deploy lifted the emergency stop")
	}
	if err := h.driver.ApplyScaling(t.Context(), environment, drivers.Scaling{Lanes: 1}); err != nil {
		t.Fatal(err)
	}
	if h.fake.apps[0].spec["maintenance"] != nil {
		t.Fatal("applying scaling left maintenance mode on")
	}
}

func TestHealthTellsLiveFromNotDeployedAndMissing(t *testing.T) {
	h, _, environment := attached(t)
	got, err := h.driver.Health(t.Context(), environment)
	if err != nil || got.Code != digitalocean.HealthLive || got.LastSeen.IsZero() {
		t.Fatalf("got %+v, %v, want live", got, err)
	}
	h.fake.apps[0].deployments = nil
	if got, _ := h.driver.Health(t.Context(), environment); got.Code != digitalocean.HealthNotDeployed {
		t.Fatalf("got %v, want not deployed", got)
	}
	h.fake.apps[0].deployments = []map[string]any{{"id": "d", "phase": phaseBuilding, "spec": h.fake.apps[0].spec}}
	if got, _ := h.driver.Health(t.Context(), environment); got.Code != digitalocean.HealthDeploying {
		t.Fatalf("got %v, want deploying", got)
	}
	h.fake.apps = nil
	if got, _ := h.driver.Health(t.Context(), environment); got.Code != digitalocean.HealthMissing {
		t.Fatalf("got %v, want missing", got)
	}
}

func TestMetricsReadTheSizeAndTheLastCPUAndMemoryReadings(t *testing.T) {
	h, _, environment := attached(t)
	got, err := h.driver.Metrics(t.Context(), environment)
	if err != nil || got["memory_mb"] != 512 || got["cpu_percentage"] != 12.5 || got["memory_percentage"] != 40 ||
		got["instance_count"] != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	h.fake.forbidden["/v2/monitoring"] = true
	if _, err := h.driver.Metrics(t.Context(), environment); err == nil {
		t.Fatal("a refused monitoring read gave no error")
	}
	h.fake.apps = nil
	if got, err := h.driver.Metrics(t.Context(), environment); err != nil || len(got) != 0 {
		t.Fatalf("a missing app gave %v, %v, want none", got, err)
	}
}

func TestInventoryListsTheProjectResourcesWithTheLocationTags(t *testing.T) {
	h, s, environment := attached(t)
	items, err := h.driver.Inventory(t.Context(), environment.Location)
	if err != nil || len(items) != 2 {
		t.Fatalf("got %v, %v, want the app and the database", items, err)
	}
	kinds := map[string]bool{}
	for _, item := range items {
		kinds[item.Kind] = true
		if item.Tags["owner"] != s.Location.Tags["owner"] || item.Tags[digitalocean.TagManaged] != "true" {
			t.Fatalf("the item %v lacks the location tags", item)
		}
	}
	if !kinds["app"] || !kinds["dbaas"] {
		t.Fatalf("the kinds are %v", kinds)
	}
}
