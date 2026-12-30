package driver_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls/capacity"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

func TestTheCredentialsAreCheckedAndTheMissingRightsListed(t *testing.T) {
	fake := newFakeAWS(t)
	h, _, _ := attached(t, fake)
	access, err := h.driver.VerifyAccess(context.Background(), drivers.Credentials{Source: source})
	if err != nil || len(access.Missing) != len(driver.Needed())-1 {
		t.Fatalf("the access check gave %d missing of %d: %v", len(access.Missing), len(driver.Needed()), err)
	}
	if _, err := h.driver.VerifyAccess(context.Background(), drivers.Credentials{Source: "AKIA"}); err == nil {
		t.Fatal("a credentials source that is a value was read")
	}
	for _, failing := range []string{opCaller, opSimulate} {
		fake.answers[failing] = []int{http.StatusForbidden}
		if _, err := h.driver.VerifyAccess(context.Background(), drivers.Credentials{Source: "env"}); err == nil {
			t.Fatalf("a refused %s went unnoticed", failing)
		}
	}
	if _, err := driver.New(driver.Config{Credentials: drivers.Credentials{Source: "file:x"}}); err == nil {
		t.Fatal("a driver was made over an unreadable source")
	}
	if made, err := driver.New(driver.Config{}); err != nil || made == nil {
		t.Fatalf("the default driver: %v", err)
	}
}

//nolint:gocyclo // one scenario, read top to bottom
func TestAnUnknownLocationOrEnvironmentIsRefusedBeforeAnyCall(t *testing.T) {
	fake := newFakeAWS(t)
	h, _, _ := attached(t, fake)
	d, ctx := h.driver, context.Background()
	bad := drivers.EnvironmentRef{Location: drivers.LocationRef{ID: "nope"}, ID: "x"}
	foreign := drivers.EnvironmentRef{Location: drivers.LocationRef{ID: account + ":" + region}, ID: foreignID}
	for _, ref := range []drivers.EnvironmentRef{bad, foreign} {
		_, deployErr := d.Deploy(ctx, ref, drivertest.NewSigner(t).Image(t, "r", drivertest.Digest(1)))
		_, healthErr := d.Health(ctx, ref)
		_, metricsErr := d.Metrics(ctx, ref)
		_, removeErr := d.Remove(ctx, ref)
		_, rollbackErr := d.Rollback(ctx, ref)
		_, currentErr := d.Current(ctx, ref)
		_, attachErr := d.AttachEnvironment(ctx, ref.Location, drivers.Environment{})
		for _, err := range []error{
			deployErr, healthErr, metricsErr, removeErr, rollbackErr, currentErr, d.ApplyScaling(ctx, ref, drivers.Scaling{}),
			d.Wake(ctx, ref), d.Sleep(ctx, ref), d.EmergencyStop(ctx, ref), d.Unschedule(ctx, ref, "w"),
			d.Schedule(ctx, ref, drivers.Wake{ID: "w", Kind: drivers.WakeOnce}),
		} {
			if !errors.Is(err, driver.ErrLocation) && !errors.Is(err, imagesig.ErrWrongKey) {
				t.Fatalf("the reference %+v gave %v", ref, err)
			}
		}
		if ref == bad && !errors.Is(attachErr, driver.ErrLocation) {
			t.Fatalf("attaching under a bad location gave %v", attachErr)
		}
	}
	if _, err := d.Inventory(ctx, drivers.LocationRef{ID: "1:2"}); !errors.Is(err, driver.ErrLocation) {
		t.Fatalf("a bad location's inventory gave %v", err)
	}
	if _, err := d.CreateLocation(ctx, drivers.Location{Account: "12", Region: "mars"}); !errors.Is(err,
		driver.ErrLocation) {
		t.Fatalf("a bad location was created: %v", err)
	}
	if !errors.Is(d.Pause(ctx, foreign, drivers.Target{}), drivers.ErrNotSupported) ||
		!errors.Is(d.Stop(ctx, foreign, drivers.Target{}), drivers.ErrNotSupported) {
		t.Fatal("pause and stop of one agent are not left to the console")
	}
}

func deployed(t *testing.T) (*fakeAWS, *harness, drivers.EnvironmentRef) {
	t.Helper()
	fake := newFakeAWS(t)
	trusted := drivertest.NewSigner(t)
	h := newHarness(t, fake.url, trusted, scheduler.NewManualClock(noon()))
	setup := h.setup(t, trusted, company)
	ref := drivertest.Attach(t, setup)
	drivertest.Deploy(t, setup, ref, 1)
	return fake, h, ref
}

// @obligation AC-90
//
//nolint:gocognit,gocyclo,funlen // one scenario, read top to bottom
func TestScalingWakeSleepAndTheEmergencyStop(t *testing.T) {
	fake, h, ref := deployed(t)
	d, ctx := h.driver, context.Background()
	if err := d.ApplyScaling(ctx, ref, drivers.Scaling{Lanes: 40, Reserved: 1, MemoryMB: 2048}); err != nil {
		t.Fatal(err)
	}
	held := fake.functions[ref.ID]
	if *held.lanes != 40 || held.config["MemorySize"] != float64(2048) {
		t.Fatalf("the scaling left lanes %d and memory %v", *held.lanes, held.config["MemorySize"])
	}
	for _, refused := range []drivers.Scaling{{Lanes: -1}, {Lanes: 1, Reserved: 2}, {MemoryMB: -5}} {
		if err := d.ApplyScaling(ctx, ref, refused); !errors.Is(err, driver.ErrScaling) {
			t.Fatalf("the scaling %+v gave %v", refused, err)
		}
	}
	if err := d.Wake(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if err := d.Sleep(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if err := d.EmergencyStop(ctx, ref); err != nil || *held.lanes != capacity.ConsoleLanes {
		t.Fatalf("the emergency stop left lanes %d: %v", *held.lanes, err)
	}
	metrics, err := d.Metrics(ctx, ref)
	if err != nil || metrics["lanes"] != capacity.ConsoleLanes || metrics["memory_mb"] != 2048 {
		t.Fatalf("the metrics are %v %v", metrics, err)
	}
	held.lanes = nil
	if metrics, _ := d.Metrics(ctx, ref); metrics["lanes"] != -1 {
		t.Fatalf("no cap reads %v", metrics["lanes"])
	}
	for _, failing := range []string{
		"PUT 2017-10-31 functions concurrency", "PUT 2015-03-31 functions configuration",
		"PUT 2019-09-30 functions provisioned-concurrency",
	} {
		fake.answers[failing] = []int{http.StatusForbidden}
		if err := d.ApplyScaling(ctx, ref, drivers.Scaling{Lanes: 2, Reserved: 1, MemoryMB: 512}); err == nil {
			t.Fatalf("a refused %s went unnoticed", failing)
		}
	}
	fake.answers["PUT 2017-10-31 functions concurrency"] = []int{http.StatusForbidden}
	if err := d.EmergencyStop(ctx, ref); err == nil {
		t.Fatal("a refused emergency stop went unnoticed")
	}
}

// granted lists each right a policy document grants with the resources it grants it on.
func granted(t *testing.T, document string, rights []string) []string {
	t.Helper()
	var policy struct {
		Statement []struct {
			Action   any `json:"Action"`
			Resource any `json:"Resource"`
		} `json:"Statement"`
	}
	if err := json.Unmarshal([]byte(document), &policy); err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, statement := range policy.Statement {
		for _, right := range rights {
			if strings.Contains(fmt.Sprint(statement.Action), right) {
				found = append(found, right+" "+fmt.Sprint(statement.Resource))
			}
		}
	}
	return found
}

// @obligation AC-90
func TestAC90TheTwoCapacityRightsAreOnTheFunctionsOwnARNAndNowhereElse(t *testing.T) {
	fake, _, ref := deployed(t)
	rights := []string{"lambda:PutFunctionConcurrency", "lambda:DeleteFunctionConcurrency"}
	own := "arn:aws:lambda:" + region + ":" + account + ":function:" + ref.ID
	boundary, err := driver.BoundaryPolicy(account)
	if err != nil {
		t.Fatal(err)
	}
	for name, document := range fake.policies {
		want := []string(nil)
		if name == ref.ID+"-role" {
			want = []string{rights[0] + " [" + own + "]", rights[1] + " [" + own + "]"}
		}
		if got := granted(t, document, rights); !slices.Equal(got, want) {
			t.Errorf("AC-90 the policy %s grants %v, want %v", name, got, want)
		}
	}
	if fake.policies[ref.ID+"-role"] == "" {
		t.Error("AC-90 the environment's role has no policy")
	}
	bounded := " [arn:aws:lambda:*:" + account + ":function:baori-*]"
	if got := granted(t, boundary, rights); !slices.Equal(got, []string{rights[0] + bounded, rights[1] + bounded}) {
		t.Errorf("AC-90 the boundary grants %v", got)
	}
}

func TestHealthReadsWithoutWakingAnything(t *testing.T) {
	fake, h, ref := deployed(t)
	d, ctx := h.driver, context.Background()
	health, err := d.Health(ctx, ref)
	if err != nil || health.Code != driver.HealthLive || health.LastSeen.IsZero() ||
		fake.calls["POST 2015-03-31 functions invocations"] != 0 {
		t.Fatalf("the health is %+v %v after %d invocations", health, err,
			fake.calls["POST 2015-03-31 functions invocations"])
	}
	fake.functions[ref.ID].alias = ""
	if health, _ := d.Health(ctx, ref); health.Code != driver.HealthNotDeployed {
		t.Fatalf("an undeployed function reads %s", health.Code)
	}
	fake.answers["GET 2015-03-31 functions aliases"] = []int{http.StatusForbidden}
	if _, err := d.Health(ctx, ref); err == nil {
		t.Fatal("a refused alias read went unnoticed")
	}
	delete(fake.functions, ref.ID)
	if health, _ := d.Health(ctx, ref); health.Code != driver.HealthMissing {
		t.Fatalf("a missing function reads %s", health.Code)
	}
	if metrics, err := d.Metrics(ctx, ref); err != nil || len(metrics) != 0 {
		t.Fatalf("a missing function's metrics are %v %v", metrics, err)
	}
}

func TestRepeatingWakesAreArmedOnTheirCadence(t *testing.T) {
	fake, h, ref := deployed(t)
	d, ctx := h.driver, context.Background()
	for _, every := range []time.Duration{15 * time.Minute, time.Hour, 24 * time.Hour} {
		wake := drivers.Wake{ID: "route-abc", Kind: drivers.WakeEvery, At: noon(), Every: every}
		if err := d.Schedule(ctx, ref, wake); err != nil {
			t.Fatalf("every %v: %v", every, err)
		}
	}
	if len(fake.schedules) != 1 {
		t.Fatalf("one route made %d schedules", len(fake.schedules))
	}
	for _, refused := range []drivers.Wake{
		{ID: "w", Kind: drivers.WakeEvery, Every: 7 * time.Minute},
		{ID: "w", Kind: drivers.WakeEvery, Every: 90 * time.Second},
		{ID: "w", Kind: drivers.WakeEvery, Every: 3 * time.Hour},
		{ID: "w", Kind: "sometimes"},
	} {
		if err := d.Schedule(ctx, ref, refused); !errors.Is(err, driver.ErrWake) {
			t.Fatalf("the wake %+v gave %v", refused, err)
		}
	}
	local := newHarness(t, "https://scheduler.example", drivertest.NewSigner(t), nil)
	if err := local.driver.Schedule(ctx, ref, drivers.Wake{ID: "w", Kind: drivers.WakeOnce}); err == nil {
		t.Fatal("a test run armed a wake on a host that is not local")
	}
	if err := local.driver.Unschedule(ctx, ref, "w"); err == nil {
		t.Fatal("a test run cancelled a wake on a host that is not local")
	}
}

func TestADeployIsRefusedWithNoKeyAndARollbackWithNothingKept(t *testing.T) {
	fake, h, ref := deployed(t)
	ctx := context.Background()
	if _, err := h.driver.Rollback(ctx, ref); !errors.Is(err, driver.ErrNothingKept) {
		t.Fatalf("a rollback with nothing kept gave %v", err)
	}
	unkeyed, _ := driver.New(driver.Config{Env: env(fake.url)})
	if _, err := unkeyed.Deploy(ctx, ref, drivers.ImageRef{}); !errors.Is(err, imagesig.ErrNoKey) {
		t.Fatalf("a driver with no key deployed: %v", err)
	}
	for _, failing := range []string{
		"GET 2015-03-31 functions versions", "PUT 2015-03-31 functions code",
		"POST 2015-03-31 functions versions", opPostAlias, opListAPIs,
		"POST 2015-03-31 functions policy",
	} {
		fake.answers[failing] = []int{http.StatusForbidden}
		h.pinned[drivertest.Digest(1)] = true
		_, err := h.driver.Deploy(ctx, ref, h.trusted.Image(t, "registry.example/acme/agent", drivertest.Digest(5)))
		if err == nil && failing != opPostAlias {
			t.Fatalf("a refused %s went unnoticed", failing)
		}
	}
}

func TestTheRootUserHoldsEveryRightBeyondTheNeed(t *testing.T) {
	fake := newFakeAWS(t)
	fake.root = true
	h, _, _ := attached(t, fake)
	access, err := h.driver.VerifyAccess(context.Background(), drivers.Credentials{Source: "env"})
	if err != nil || len(access.Missing) != 0 || len(access.Extra) != 1 || access.Extra[0] != driver.RootRights {
		t.Fatalf("the root user's access is %+v %v", access, err)
	}
}

// @obligation AC-10
func TestAC10EveryDeployLeavesTheLiveAliasItsStreamingAddressSignedWithIAMAndOpensItToNobodyElse(t *testing.T) {
	fake, h, ref := deployed(t)
	held := fake.functions[envID()]
	if held.address["AuthType"] != "AWS_IAM" || held.address["InvokeMode"] != "RESPONSE_STREAM" {
		t.Fatalf("the first deploy left the address %v", held.address)
	}
	held.address["AuthType"], held.address["InvokeMode"] = "NONE", "BUFFERED"
	if _, err := h.driver.Deploy(context.Background(), ref,
		h.trusted.Image(t, "registry.example/acme/agent", drivertest.Digest(2))); err != nil {
		t.Fatal(err)
	}
	if held.address["AuthType"] != "AWS_IAM" || held.address["InvokeMode"] != "RESPONSE_STREAM" {
		t.Fatalf("a deploy kept an address set wrong: %v", held.address)
	}
	for _, statement := range fake.permissions {
		if statement["Action"] == "lambda:InvokeFunctionUrl" || statement["Principal"] == "*" {
			t.Fatalf("a deploy opened the function to others: %v", statement)
		}
	}
}
