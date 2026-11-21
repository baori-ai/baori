package driver_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

func attached(t *testing.T, fake *fakeAWS) (*harness, drivers.EnvironmentRef, error) {
	t.Helper()
	trusted := drivertest.NewSigner(t)
	h := newHarness(t, fake.url, trusted, scheduler.NewManualClock(noon()))
	ctx := context.Background()
	location, err := h.driver.CreateLocation(ctx, drivers.Location{
		Account: account, Region: region,
		Tags: map[string]string{"owner": company},
	})
	if err != nil {
		return h, drivers.EnvironmentRef{}, err
	}
	ref, err := h.driver.AttachEnvironment(ctx, location, drivers.Environment{Name: envName, Company: company})
	return h, ref, err
}

// @obligation AC-65
//
//nolint:gocyclo // one scenario, read top to bottom
func TestRetryOnlyThrottlingAnd5xx(t *testing.T) {
	fake := newFakeAWS(t)
	fake.answers["CreateTable"] = []int{http.StatusBadRequest, http.StatusServiceUnavailable}
	fake.answers["POST v2 apis"] = []int{http.StatusTooManyRequests}
	fake.lost["CreateSecret"] = 1
	_, _, err := attached(t, fake)
	if err != nil {
		t.Fatalf("an attach answered by throttling and server errors failed: %v", err)
	}
	if fake.calls["CreateTable"] != 3 || fake.calls["CreateSecret"] != 2 {
		t.Fatalf("CreateTable was sent %d times and CreateSecret %d, want 3 and 2", fake.calls["CreateTable"],
			fake.calls["CreateSecret"])
	}
	if len(fake.secrets) != 1 || fake.secrets["baori/"+envID()+"/BAORI_MEMORY_KEY"] != memoryKey {
		t.Fatalf("a retried create left %d secrets, want the one memory key", len(fake.secrets))
	}
	if len(fake.apis) != 2 || fake.groups[envID()] != 1 {
		t.Fatalf("a retried attach made %d APIs and the group %d times", len(fake.apis), fake.groups[envID()])
	}
	refused := newFakeAWS(t)
	refused.answers["CreateRole"] = []int{http.StatusForbidden, http.StatusForbidden}
	if _, _, err := attached(t, refused); !call.IsStatus(err, http.StatusForbidden) || refused.calls["CreateRole"] != 1 {
		t.Fatalf("a 4xx was retried: %v after %d calls", err, refused.calls["CreateRole"])
	}
	again := newFakeAWS(t)
	again.answers["CreateTable"] = []int{500, 500, 500, 500, 500}
	if _, _, err := attached(t, again); !call.Retried(err) || again.calls["CreateTable"] != call.DefaultAttempts {
		t.Fatalf("a server error was tried %d times, want %d: %v", again.calls["CreateTable"], call.DefaultAttempts, err)
	}
}

func envID() string {
	return driver.EnvironmentID(drivers.LocationRef{ID: account + ":" + region},
		drivers.Environment{Name: envName, Company: company})
}
