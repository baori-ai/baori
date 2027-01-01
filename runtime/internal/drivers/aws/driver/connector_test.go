package driver_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

const (
	runtimeRepository   = "registry.example/baori/runtime"
	connectorRepository = "registry.example/baori/connector"
	opAddress           = "GET 2021-10-31 functions url"
	opPutAlias          = "PUT 2015-03-31 functions aliases"
)

// pair is a runtime and a connector environment attached side by side, the runtime deployed at release 1.
type pair struct {
	fake               *fakeAWS
	h                  *harness
	runtime, connector drivers.EnvironmentRef
}

func newPair(t *testing.T) pair {
	t.Helper()
	fake := newFakeAWS(t)
	trusted := drivertest.NewSigner(t)
	h := newHarness(t, fake.url, trusted, scheduler.NewManualClock(noon()))
	ctx := context.Background()
	location, err := h.driver.CreateLocation(ctx, drivers.Location{Account: account, Region: region})
	if err != nil {
		t.Fatal(err)
	}
	p := pair{fake: fake, h: h}
	for name, ref := range map[string]*drivers.EnvironmentRef{envName: &p.runtime, envName + "-connector": &p.connector} {
		*ref, err = h.driver.AttachEnvironment(ctx, location, drivers.Environment{Name: name, Company: company})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.driver.Deploy(ctx, p.runtime, trusted.Image(t, runtimeRepository, drivertest.Digest(1))); err != nil {
		t.Fatal(err)
	}
	return p
}

func (p pair) connectorImage(t *testing.T, n int) drivers.ImageRef {
	t.Helper()
	return p.h.trusted.Image(t, connectorRepository, drivertest.Digest(n))
}

func (p pair) live(t *testing.T, ref drivers.EnvironmentRef) string {
	t.Helper()
	current, err := p.h.driver.Current(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	return current
}

// @obligation AC-17
func TestAC17TheConnectorIsInstalledBesideTheRuntimeAfterTheSameSignatureCheck(t *testing.T) {
	p := newPair(t)
	ctx := context.Background()
	release, err := p.h.driver.InstallConnector(ctx, p.connector, p.connectorImage(t, 101))
	if err != nil || release.Digest != drivertest.Digest(101) || p.live(t, p.connector) != drivertest.Digest(101) {
		t.Fatalf("the connector install gave %+v, %v, want the pinned connector live", release, err)
	}
	if p.live(t, p.runtime) != drivertest.Digest(1) {
		t.Fatal("the connector install changed the runtime")
	}
	forged := drivertest.NewSigner(t).Image(t, connectorRepository, drivertest.Digest(102))
	before := p.fake.calls["PUT 2015-03-31 functions code"]
	if _, err := p.h.driver.InstallConnector(ctx, p.connector, forged); !errors.Is(err, imagesig.ErrWrongKey) ||
		!errors.Is(err, driver.ErrConnector) {
		t.Fatalf("a connector signed with another key gave %v, want a wrong key", err)
	}
	if p.fake.calls["PUT 2015-03-31 functions code"] != before || p.live(t, p.connector) != drivertest.Digest(101) {
		t.Fatal("a connector with a bad signature reached the function")
	}
}

// The connector's image answers no question of waiting runs, so asking it logs a warning at every deploy.
func TestAC103AConnectorInstallAsksNothingOfWaitingRuns(t *testing.T) {
	p := newPair(t)
	for _, release := range []int{101, 102} {
		image := p.connectorImage(t, release)
		if _, err := p.h.driver.InstallConnector(context.Background(), p.connector, image); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Contains(p.h.askedPins, p.runtime.ID) || slices.Contains(p.h.askedPins, p.connector.ID) {
		t.Fatalf("the environments asked for their waiting runs are %v, want the runtime's alone", p.h.askedPins)
	}
}

// @obligation AC-18
func TestAC18AFailedConnectorInstallRollsBackAndLeavesTheRuntime(t *testing.T) {
	p := newPair(t)
	ctx := context.Background()
	if _, err := p.h.driver.InstallConnector(ctx, p.connector, p.connectorImage(t, 101)); err != nil {
		t.Fatal(err)
	}
	runtimeVersions := len(p.fake.functions[p.runtime.ID].versions)
	p.fake.answers[opAddress] = []int{http.StatusForbidden}
	moves := p.fake.calls[opPutAlias]
	_, err := p.h.driver.InstallConnector(ctx, p.connector, p.connectorImage(t, 102))
	if !errors.Is(err, driver.ErrConnector) || p.fake.calls[opPutAlias] != moves+2 {
		t.Fatalf("a failed connector install gave %v and %d alias moves, want ErrConnector after the new connector "+
			"went live and was put back", err, p.fake.calls[opPutAlias]-moves)
	}
	if got := p.live(t, p.connector); got != drivertest.Digest(101) {
		t.Fatalf("after the failure the connector serves %s, want the earlier %s", got, drivertest.Digest(101))
	}
	if p.live(t, p.runtime) != drivertest.Digest(1) || len(p.fake.functions[p.runtime.ID].versions) != runtimeVersions {
		t.Fatal("the failed connector install touched the runtime")
	}
	if _, err := p.h.driver.InstallConnector(ctx, p.connector, p.connectorImage(t, 102)); err != nil ||
		p.live(t, p.connector) != drivertest.Digest(102) {
		t.Fatalf("the retry gave %v, want the new connector live", err)
	}
	if len(p.fake.functions[p.runtime.ID].versions) != runtimeVersions {
		t.Fatal("the retry installed the runtime again")
	}
}

// @obligation AC-18
func TestAC18AFirstConnectorInstallThatFailsHasNothingToPutBack(t *testing.T) {
	p := newPair(t)
	p.fake.answers["PUT 2015-03-31 functions code"] = []int{http.StatusForbidden}
	_, err := p.h.driver.InstallConnector(context.Background(), p.connector, p.connectorImage(t, 101))
	if !errors.Is(err, driver.ErrConnector) || p.live(t, p.connector) != "" {
		t.Fatalf("a failed first connector install gave %v, want ErrConnector and nothing live", err)
	}
}
