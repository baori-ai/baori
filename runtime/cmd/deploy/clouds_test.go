package main

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
	"github.com/baori-ai/baori/runtime/internal/drivers/digitalocean"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/gcp"
)

// The literals the deploy tests share.
const (
	flagAccount     = "--account"
	appFlag         = "--application"
	ownerFlag       = "--owner"
	claimFlag       = "--claim-environment"
	printPinFlag    = "--print-pin"
	otherApp        = "desk"
	ownProject      = "acme-app"
	flagRegion      = "--region"
	flagCredentials = "--credentials"
	companyName     = "acme"
	envProduction   = "production"
	appLayer        = "sha256:app"
	jsonCode        = "code"
	jsonName        = "name"
	jsonStatus      = "status"
	jsonApp         = "app"
	jsonError       = "error"
)

const (
	prefix      = "ACME_"
	envPrefix   = "env:" + prefix
	azureSub    = "00000000-0000-4000-8000-000000000001"
	fakeSetting = "fake-setting"
)

// cloudArgs are the flags of a deploy to one of the three clouds, with credentials under the ACME_ prefix.
func cloudArgs(target string, more ...string) []string {
	args := map[string][]string{
		TargetAzure:        {flagRegion, "westeurope"},
		TargetGCP:          {flagRegion, "europe-west1", flagAccount, "acme-project-1"},
		TargetDigitalOcean: {flagRegion, "ams3", flagAccount, "acme"},
	}[target]
	return append(append([]string{targetFlag, target, "--company", companyName, flagCredentials, envPrefix}, args...),
		more...)
}

// cloudKeys are the credential keys each cloud reads under the prefix.
func cloudKeys() map[string][]string {
	return map[string][]string{
		TargetAzure:        {azure.KeyTenant, azure.KeyClient, azure.KeySecret, azure.KeySubscription},
		TargetGCP:          {gcp.KeyEnv},
		TargetDigitalOcean: {digitalocean.TokenKey},
	}
}

// countingBench registers a target for each cloud that only counts how often its driver is built.
func countingBench(t *testing.T) (*bench, map[string]int) {
	t.Helper()
	b := newBench(t)
	built := map[string]int{}
	for target := range cloudKeys() {
		b.deps.Targets[target] = func(Options) (drivers.Driver, error) {
			built[target]++
			return &awsFake{}, nil
		}
	}
	return b, built
}

// @obligation SV-98
// @obligation AC-60
// TestAC60TheGoDeployRegistersAzureGcpAndDigitaloceanEachBuildingItsDriverFromPrefixedCredentials proves the shipped
// deploy knows the three targets and each builds its own driver from an env:<PREFIX> credentials source.
func TestAC60TheGoDeployRegistersAzureGcpAndDigitaloceanEachBuildingItsDriverFromPrefixedCredentials(t *testing.T) {
	d := defaults()
	for _, target := range []string{TargetAzure, TargetGCP, TargetDigitalOcean} {
		build := d.Targets[target]
		if build == nil {
			t.Fatalf("AC-60 the %s target is not registered", target)
		}
		driver, err := build(Options{Flags: Flags{Target: target, Credentials: envPrefix}})
		if err != nil || driver == nil {
			t.Fatalf("AC-60 the %s target built %v, %v", target, driver, err)
		}
		if _, err := build(Options{Flags: Flags{Credentials: "file:/creds"}}); err == nil {
			t.Fatalf("AC-60 the %s target took a credentials source that is not env", target)
		}
	}
}

// @obligation SV-98
// @obligation AC-61
// TestAC61AMissingCredentialUnderThePrefixStopsTheDeployNamingExactlyThatKey proves each cloud's deploy stops before
// its driver is built, naming the one prefixed key that is not set.
func TestAC61AMissingCredentialUnderThePrefixStopsTheDeployNamingExactlyThatKey(t *testing.T) {
	for target, keys := range cloudKeys() {
		for _, gone := range keys {
			t.Run(target+" "+gone, func(t *testing.T) { missingKey(t, target, keys, gone) })
		}
	}
}

func missingKey(t *testing.T, target string, keys []string, gone string) {
	t.Helper()
	b, built := countingBench(t)
	for _, key := range keys {
		b.env[prefix+key] = fakeSetting
	}
	delete(b.env, prefix+gone)
	result, code, _ := b.run(t, cloudArgs(target))
	if code != exitRefused || result.Code != CodeAccess || result.Step != StepReach ||
		!strings.Contains(result.Message, prefix+gone) || !strings.Contains(result.Recover, "Set "+prefix+gone) {
		t.Fatalf("AC-61 got %d %+v", code, result)
	}
	if built[target] != 0 {
		t.Fatalf("AC-61 the %s driver was built before the setting was given", target)
	}
}

// @obligation AC-61
// TestAC61AMissingLocationStopsTheDeployNamingTheFlagToGive proves a deploy with no region, or no project on Google
// Cloud, stops before any driver is built and names the flag, while Azure takes its subscription from the credentials.
func TestAC61AMissingLocationStopsTheDeployNamingTheFlagToGive(t *testing.T) {
	b, built := countingBench(t)
	for _, keys := range cloudKeys() {
		for _, key := range keys {
			b.env[prefix+key] = fakeSetting
		}
	}
	noRegion := []string{targetFlag, TargetDigitalOcean, flagCredentials, envPrefix}
	if result, _, _ := b.run(t, noRegion); !strings.Contains(result.Message, flagRegion) ||
		!strings.Contains(result.Recover, flagRegion) {
		t.Fatalf("AC-61 no region gave %+v", result)
	}
	noProject := []string{targetFlag, TargetGCP, flagRegion, "europe-west1", flagCredentials, envPrefix}
	wantProject := "--account with the Google Cloud project id"
	if result, _, _ := b.run(t, noProject); !strings.Contains(result.Recover, wantProject) {
		t.Fatalf("AC-61 no project gave %+v", result)
	}
	if len(built) != 0 {
		t.Fatalf("AC-61 a driver was built before the location was named: %v", built)
	}
	b.env[prefix+azure.KeySubscription] = azureSub
	if result, code, _ := b.run(t, cloudArgs(TargetAzure, "--print-pin")); code != 0 || built[TargetAzure] == 0 {
		t.Fatalf("AC-61 Azure with its subscription in the credentials gave %d %+v", code, result)
	}
}

// @obligation AC-60
// TestAC60PrintPinGivesTheReleaseSignedPinBundleBesideThePin proves --print-pin prints the runtime pin's image,
// payload and signature, the bundle a release record keeps.
func TestAC60PrintPinGivesTheReleaseSignedPinBundleBesideThePin(t *testing.T) {
	b, _ := countingBench(t)
	b.env[prefix+digitalocean.TokenKey] = fakeSetting
	result, code, _ := b.run(t, cloudArgs(TargetDigitalOcean, "--print-pin"))
	pinned := b.pinOf(t, b.trusted, 1).Runtime
	if code != 0 || result.PinBundle == nil || result.PinBundle.Image != pinned.Image ||
		string(result.PinBundle.Payload) != string(pinned.Payload) || result.Pin != runtimeRef() {
		t.Fatalf("AC-60 got %d %+v", code, result)
	}
	if result.PinBundle.Image != runtimeRepo+"@"+drivertest.Digest(1) {
		t.Fatalf("AC-60 the bundle names %s", result.PinBundle.Image)
	}
}
