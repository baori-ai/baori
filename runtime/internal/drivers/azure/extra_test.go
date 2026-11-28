package azure_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

func bare(t *testing.T, f *fakeARM, config func(map[string]string)) *azure.Driver {
	t.Helper()
	values := map[string]string{}
	for _, key := range []string{
		azure.KeyEndpoint, azure.KeyLoginEndpoint, azure.KeyRegistryEndpoint,
		"ACME_" + azure.KeyTenant, "ACME_" + azure.KeyClient, "ACME_" + azure.KeySecret, "ACME_" + azure.KeySubscription,
	} {
		values[key] = envOf(f)(key)
	}
	config(values)
	made, err := azure.New(azure.Config{
		Env: func(key string) string { return values[key] }, Credentials: drivers.Credentials{Source: source},
		BaseImage: baseImage,
	})
	if err != nil {
		t.Fatal(err)
	}
	return made
}

// @obligation AC-45
// @obligation SV-74
func TestAC45ADriverWithNoEndpointSettingReachesForTheRealHostsAndATestRunRefusesThemNamingTheSetting(t *testing.T) {
	f := newFakeARM(t)
	location := newHarness(t, f).setup(t).Location
	for _, c := range []struct {
		clear string
		call  func(*azure.Driver) error
	}{
		{azure.KeyEndpoint, func(d *azure.Driver) error {
			_, err := d.Inventory(t.Context(), drivers.LocationRef{ID: subscription + ":" + region})
			return err
		}},
		{azure.KeyLoginEndpoint, func(d *azure.Driver) error {
			_, err := d.CreateLocation(t.Context(), location)
			return err
		}},
		{azure.KeyRegistryEndpoint, func(d *azure.Driver) error {
			_, err := d.RegistryLogin(t.Context(), drivers.LocationRef{ID: subscription + ":" + region})
			return err
		}},
	} {
		d := bare(t, f, func(values map[string]string) { delete(values, c.clear) })
		err := c.call(d)
		if err == nil || (c.clear != azure.KeyLoginEndpoint && !strings.Contains(err.Error(), c.clear)) {
			t.Errorf("with %s unset got %v, want a refusal naming it", c.clear, err)
		}
	}
}

// @obligation AC-41
// @obligation SV-71
func TestAC41ADriverWithNoSecretMakersOrClockMakesItsOwnRandomSecretsAndAttachesOnTheSystemClock(t *testing.T) {
	f := newFakeARM(t)
	d := bare(t, f, func(map[string]string) {})
	location, err := d.CreateLocation(t.Context(), newHarness(t, f).setup(t).Location)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := d.AttachEnvironment(t.Context(), location, drivers.Environment{})
	if err != nil {
		t.Fatal(err)
	}
	if health, err := d.Health(t.Context(), ref); err != nil || health.Code != azure.HealthNotDeployed {
		t.Fatalf("got %+v %v", health, err)
	}
	if d.Subscription() != subscription || !strings.HasPrefix(ref.ID, "baori-") || strings.Count(ref.ID, "-") != 1 {
		t.Fatalf("got subscription %q and environment %q", d.Subscription(), ref.ID)
	}
	for _, secret := range []string{dbPassword, memoryKey} {
		if len(f.bodiesWith(secret)) != 0 {
			t.Fatalf("a made-up secret %q was used", secret)
		}
	}
}

// @obligation AC-41
// @obligation SV-71
func TestAC41ASettingTheRuntimeNeedsIsAddedOnAttachAndABuiltInSettingIsNeverOverridden(t *testing.T) {
	h := newHarness(t, newFakeARM(t))
	setup := h.setup(t)
	setup.Environment.Settings = map[string]string{
		"BAORI_TRUST_POLICY_DIGEST": "sha256:" + strings.Repeat("a", 64), "BAORI_TARGET": "other",
	}
	ref := drivertest.Attach(t, setup)
	app := toJSON(h.fake.stored[strings.ToLower(pathOf(ref, "Microsoft.App/containerApps/"+ref.ID))])
	builtIn := `{"name":"BAORI_TARGET","value":"azure"}`
	if !strings.Contains(app, `"BAORI_TRUST_POLICY_DIGEST"`) || !strings.Contains(app, builtIn) ||
		strings.Contains(app, `"other"`) {
		t.Fatalf("the settings are wrong: %s", app)
	}
}

// @obligation AC-41
// @obligation SV-71
func TestAC41EveryMethodRefusesAReferenceItDidNotAttach(t *testing.T) {
	h := newHarness(t, newFakeARM(t))
	bad := drivers.EnvironmentRef{ID: "x"}
	image := h.signer.Image(t, "acme.azurecr.io/agent", drivertest.Digest(1))
	_, deployErr := h.driver.Deploy(t.Context(), bad, image)
	_, rollbackErr := h.driver.Rollback(t.Context(), bad)
	_, rollbackToErr := h.driver.RollbackTo(t.Context(), bad, drivertest.Digest(1))
	_, currentErr := h.driver.Current(t.Context(), bad)
	nowhere := drivers.LocationRef{ID: notOurs}
	_, attachErr := h.driver.AttachEnvironment(t.Context(), nowhere, drivers.Environment{})
	for name, err := range map[string]error{
		"deploy": deployErr, "rollback": rollbackErr, "rollbackTo": rollbackToErr, "current": currentErr,
		"scaling": h.driver.ApplyScaling(t.Context(), bad, drivers.Scaling{}), "attach": attachErr,
	} {
		if !errors.Is(err, azure.ErrLocation) {
			t.Errorf("%s: got %v, want ErrLocation", name, err)
		}
	}
}

// @obligation AC-41
// @obligation SV-71
func TestAC41ASecretMakerThatFailsStopsTheAttachBeforeTheDatabaseIsMade(t *testing.T) {
	f := newFakeARM(t)
	h := newHarness(t, f)
	setup := h.setup(t)
	location, err := h.driver.CreateLocation(t.Context(), setup.Location)
	if err != nil {
		t.Fatal(err)
	}
	broken := errors.New("no random bytes")
	for _, config := range []azure.Config{
		{Password: func() (string, error) { return "", broken }},
		{MemoryKey: func() (string, error) { return "", broken }},
	} {
		config.Env, config.Credentials, config.BaseImage = envOf(f), drivers.Credentials{Source: source}, baseImage
		d, _ := azure.New(config)
		if _, err := d.AttachEnvironment(t.Context(), location, setup.Environment); !errors.Is(err, broken) {
			t.Errorf("got %v, want the maker's error", err)
		}
	}
	if slices.ContainsFunc(f.revsKeys(), func(string) bool { return true }) {
		t.Fatal("an app was made though the secrets were not")
	}
}

func (f *fakeARM) revsKeys() []string {
	out := []string{}
	for key := range f.revs {
		out = append(out, key)
	}
	return out
}

// @obligation AC-43
// @obligation SV-73
func TestAC43ScalingAnAppWhoseTemplateHasNoContainerOrScaleStillSetsTheScale(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	app := strings.ToLower(pathOf(ref, "Microsoft.App/containerApps/"+ref.ID))
	h.fake.stored[app]["properties"].(map[string]any)["template"] = map[string]any{"containers": []any{}}
	if err := h.driver.ApplyScaling(t.Context(), ref, drivers.Scaling{Lanes: 3}); err != nil {
		t.Fatal(err)
	}
	if body := toJSON(h.fake.stored[app]); !strings.Contains(body, `"maxReplicas":3`) {
		t.Fatalf("the scale was not set: %s", body)
	}
}

// @obligation AC-43
// @obligation SV-73
func TestAC43AFrontDoorOnARevisionTheAppNoLongerListsReadsAsNoDigest(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	app := strings.ToLower(pathOf(ref, "Microsoft.App/containerApps/"+ref.ID))
	h.fake.stored[app]["properties"] = map[string]any{"configuration": map[string]any{"ingress": map[string]any{
		"traffic": []any{map[string]any{"revisionName": "ghost", "weight": 100}},
	}}}
	if current, err := h.driver.Current(t.Context(), ref); err != nil || current != "" {
		t.Fatalf("got %q %v", current, err)
	}
}

// @obligation AC-42
// @obligation SV-72
func TestAC42ActionPatternsWithStarsOnlyMatchWhenEveryFixedPartIsFoundInOrder(t *testing.T) {
	access, err := verify(t, permissions(map[string][]string{
		keyActions: {"Other.Provider/*", "Microsoft.App/*/zzz/*", "Microsoft.*.Foo/read", "*Containers/read"},
	}))
	if err != nil || len(access.Missing) != len(azure.Needed())+len(azure.NeededData()) {
		t.Fatalf("got %d missing %v", len(access.Missing), err)
	}
}
