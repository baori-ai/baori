package azure_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
)

func (f *fakeARM) posted(suffix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, one := range f.calls {
		if one.method == http.MethodPost && strings.HasSuffix(one.path, suffix) {
			count++
		}
	}
	return count
}

// @obligation AC-45
// @obligation SV-74
func TestAC45WakeStartsAndSleepStopsTheDatabaseServerAndAServerAlreadyRunningCountsAsWoken(t *testing.T) {
	h, ref := attach(t)
	if err := h.driver.Sleep(t.Context(), ref); err != nil || h.fake.posted("-db/stop") != 1 {
		t.Fatalf("sleep gave %v with %d stops", err, h.fake.posted("-db/stop"))
	}
	if err := h.driver.Wake(t.Context(), ref); err != nil || h.fake.posted("-db/start") != 1 {
		t.Fatalf("wake gave %v with %d starts", err, h.fake.posted("-db/start"))
	}
	h.fake.running = true
	if err := h.driver.Wake(t.Context(), ref); err != nil {
		t.Fatalf("waking a running server gave %v", err)
	}
	if len(h.fake.deleted) != 0 {
		t.Fatalf("stopping the database deleted %v", h.fake.deleted)
	}
	bad := drivers.EnvironmentRef{ID: "x"}
	if h.driver.Wake(t.Context(), bad) == nil || h.driver.Sleep(t.Context(), bad) == nil {
		t.Error("a reference that is not ours was accepted")
	}
}

// @obligation AC-45
// @obligation SV-74
func TestAC45PauseAndStopSayNotSupportedAndEmergencyStopDeactivatesEveryRevisionAndParksTheDueJob(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	target := drivers.Target{Agent: "agent"}
	if !errors.Is(h.driver.Pause(t.Context(), ref, target), drivers.ErrNotSupported) ||
		!errors.Is(h.driver.Stop(t.Context(), ref, target), drivers.ErrNotSupported) {
		t.Fatal("pause or stop of one agent was not refused as not supported")
	}
	if err := h.driver.EmergencyStop(t.Context(), ref); err != nil {
		t.Fatal(err)
	}
	app := strings.ToLower(pathOf(ref, "Microsoft.App/containerApps/"+ref.ID))
	for _, one := range h.fake.revs[app] {
		if one.active {
			t.Errorf("the revision %s is still active", one.name)
		}
	}
	if !strings.Contains(h.job(ref, "-due"), `"cronExpression":"0 0 31 2 *"`) || len(h.fake.deleted) != 0 {
		t.Fatalf("the due job was not parked or something was deleted: %s %v", h.job(ref, "-due"), h.fake.deleted)
	}
	if h.driver.EmergencyStop(t.Context(), drivers.EnvironmentRef{ID: "x"}) == nil {
		t.Error("a reference that is not ours was accepted")
	}
}

// @obligation AC-45
// @obligation SV-74
func TestAC45HealthReadsTheAppWithoutStartingAnythingAndSaysWhenItIsFailedOrGone(t *testing.T) {
	h, ref := attach(t)
	if health, err := h.driver.Health(t.Context(), ref); err != nil || health.Code != azure.HealthNotDeployed {
		t.Fatalf("before a deploy: %+v %v", health, err)
	}
	h.deploy(t, ref, 1)
	health, err := h.driver.Health(t.Context(), ref)
	if err != nil || health.Code != azure.HealthLive || !health.LastSeen.Equal(h.clock.Now()) {
		t.Fatalf("after a deploy: %+v %v", health, err)
	}
	app := strings.ToLower(pathOf(ref, "Microsoft.App/containerApps/"+ref.ID))
	h.fake.stored[app]["properties"].(map[string]any)["provisioningState"] = "Failed"
	if health, _ := h.driver.Health(t.Context(), ref); health.Code != azure.HealthFailed {
		t.Fatalf("a failed app gave %+v", health)
	}
	if _, err := h.driver.Remove(t.Context(), ref); err != nil {
		t.Fatal(err)
	}
	if health, err := h.driver.Health(t.Context(), ref); err != nil || health.Code != azure.HealthMissing {
		t.Fatalf("after a remove: %+v %v", health, err)
	}
}

// @obligation AC-45
// @obligation SV-74
func TestAC45MetricsReadTheRevisionsAndTheScaleAndRefuseAReferenceThatIsNotOurs(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	metrics, err := h.driver.Metrics(t.Context(), ref)
	if err != nil || metrics["revisions_active"] < 1 || metrics["max_replicas"] != 8 || metrics["min_replicas"] != 0 {
		t.Fatalf("got %v %v", metrics, err)
	}
	if _, err := h.driver.Metrics(t.Context(), drivers.EnvironmentRef{ID: "x"}); err == nil {
		t.Error("a reference that is not ours was accepted")
	}
}

// @obligation AC-41
// @obligation SV-71
func TestAC41AnOperationThatKeepsAnswering202IsPolledAfterItsRetryAfterAndNeverSlept(t *testing.T) {
	h := newHarness(t, newFakeARM(t))
	h.fake.slow = 2
	if _, err := h.driver.CreateLocation(t.Context(), h.setup(t).Location); err != nil {
		t.Fatal(err)
	}
	if len(h.clock.waits) == 0 || h.clock.waits[0].Seconds() != 3 {
		t.Fatalf("the polls waited %v, want the provider's Retry-After of 3 seconds first", h.clock.waits)
	}
}
