package gcp_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/gcp"
	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
)

func attachWith(t *testing.T, h *harness, settings map[string]string) drivers.EnvironmentRef {
	t.Helper()
	s := h.setup(t, h.trusted)
	s.Environment.Settings = settings
	return drivertest.Attach(t, s)
}

func envOfService(service doc) map[string]string {
	out := map[string]string{}
	for _, raw := range service["template"].(doc)["containers"].([]any)[0].(doc)["env"].([]any) {
		one := raw.(doc)
		out[one[fieldName].(string)] = one[fieldValue].(string)
	}
	return out
}

// @obligation AC-49
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC49AttachMakesTheServiceTheSmallDatabaseTheRegistryAndTheMinuteTickWithNoVPC(t *testing.T) {
	h := newHarness(t, drivertest.NewSigner(t))
	ref := attachWith(t, h, map[string]string{trustSetting: firstValue})
	service := h.fake.service(ref)
	template := service["template"].(doc)
	volume := template["volumes"].([]any)[0].(doc)["cloudSqlInstance"].(doc)["instances"].([]any)[0]
	want := project + ":" + region + ":" + ref.ID + "-db"
	if volume != want || template["timeout"] != "3600s" || template["vpcAccess"] != nil ||
		service["invokerIamDisabled"] != true || template["serviceAccount"] != account {
		t.Errorf("the service is %v, want the built-in Cloud SQL socket %q, no VPC and the key's account", service, want)
	}
	env := envOfService(service)
	if env[gcp.ConnectionSetting] != want || env[trustSetting] != firstValue ||
		env[gcp.UserSetting] != "baori@acme-project.iam" || env["BAORI_TARGET"] != "gcp" {
		t.Errorf("the settings are %v, want the socket, the IAM user and the trust policy", env)
	}
	instance := h.fake.instances[ref.ID+"-db"]["settings"].(doc)
	if instance["tier"] != "db-f1-micro" || instance["activationPolicy"] != policyAlways ||
		instance["deletionProtectionEnabled"] != true {
		t.Errorf("the Cloud SQL settings are %v, want the smallest shared-core, always on, delete-protected", instance)
	}
	if len(h.fake.ticks) != 1 || len(h.fake.jobs) != 2 || h.fake.repos[repoName()]["format"] != "DOCKER" {
		t.Errorf("there are %d ticks, %d jobs and the repository %v", len(h.fake.ticks), len(h.fake.jobs),
			h.fake.repos[repoName()])
	}
}

// @obligation AC-49
func TestAC49TheServiceRunsTheBootstrapAsItsCommandSoTheImagesLambdaEntrypointIsNeverUsed(t *testing.T) {
	h := newHarness(t, drivertest.NewSigner(t))
	ref := attachWith(t, h, map[string]string{trustSetting: firstValue})
	container := h.fake.service(ref)["template"].(doc)["containers"].([]any)[0].(doc)
	if strings.Join(toStrings(container["command"]), " ") != jobrun.Bootstrap || container["args"] != nil {
		t.Errorf("the service container is %v, want the bootstrap with no arguments", container)
	}
}

func repoName() string {
	return "projects/" + project + "/locations/" + region + "/repositories/" + gcp.RepositoryID
}

func TestAC49ALaterAttachChangesNoSettingAlreadySetAndMakesNoSecondResource(t *testing.T) {
	h := newHarness(t, drivertest.NewSigner(t))
	ref := attachWith(t, h, map[string]string{trustSetting: firstValue})
	again := attachWith(t, h, map[string]string{trustSetting: "second"})
	if again != ref || envOfService(h.fake.service(ref))[trustSetting] != firstValue ||
		len(h.fake.services) != 1 || len(h.fake.instances) != 1 {
		t.Errorf("the second attach gave %v with settings %v over %d services", again,
			envOfService(h.fake.service(ref)), len(h.fake.services))
	}
}

// @obligation AC-49
func TestAC49SleepAndWakeSetTheDatabaseNeverAndAlwaysAndNothingElseDoesItAutomatically(t *testing.T) {
	h, ref := ready(t)
	policy := func() string { return h.fake.instances[ref.ID+"-db"]["settings"].(doc)["activationPolicy"].(string) }
	h.deploy(t, ref, 1)
	_, _ = h.driver.Remove(t.Context(), ref)
	_ = h.driver.EmergencyStop(t.Context(), ref)
	if policy() != policyAlways {
		t.Fatalf("the database policy is %s after deploy, remove and a stop, want it left ALWAYS", policy())
	}
	if err := h.driver.Sleep(t.Context(), ref); err != nil || policy() != "NEVER" {
		t.Fatalf("Sleep gave %v and the policy %s, want NEVER", err, policy())
	}
	if err := h.driver.Wake(t.Context(), ref); err != nil || policy() != policyAlways {
		t.Fatalf("Wake gave %v and the policy %s, want ALWAYS", err, policy())
	}
}

func TestAC49EmergencyStopClosesTheServiceAndPausesTheTickAndWakeOpensThemAgain(t *testing.T) {
	h, ref := ready(t)
	if err := h.driver.EmergencyStop(t.Context(), ref); err != nil {
		t.Fatalf("EmergencyStop: %v", err)
	}
	tick := h.fake.tickOf(ref)
	if h.fake.service(ref)["ingress"] != "INGRESS_TRAFFIC_NONE" || tick["state"] != "PAUSED" {
		t.Errorf("after a stop the ingress is %v and the tick %v", h.fake.service(ref)["ingress"], tick["state"])
	}
	if err := h.driver.Wake(t.Context(), ref); err != nil {
		t.Fatalf("Wake: %v", err)
	}
	if h.fake.service(ref)["ingress"] != "INGRESS_TRAFFIC_ALL" || h.fake.tickOf(ref)["state"] != stateEnabled {
		t.Errorf("after a wake the ingress is %v", h.fake.service(ref)["ingress"])
	}
}

func (f *fakeGoogle) tickOf(ref drivers.EnvironmentRef) doc {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ticks["projects/"+project+"/locations/"+region+"/jobs/"+ref.ID+"-tick"]
}

// @obligation SV-84
// @obligation AC-50
func TestAC50RemoveStopsTheServiceAndTheTickDeletesNothingAndKeepsTheDatabaseAndImagesListed(t *testing.T) {
	h, ref := ready(t)
	h.deploy(t, ref, 1)
	removed, err := h.driver.Remove(t.Context(), ref)
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if deleted := h.fake.deleted(); len(deleted) != 0 {
		t.Errorf("Remove deleted %v, want nothing, for no DELETE is ever sent", deleted)
	}
	left, _ := h.driver.Inventory(t.Context(), ref.Location)
	listed := map[string]bool{}
	for _, item := range left {
		listed[item.Kind+" "+item.ID] = true
	}
	for _, kept := range removed.KeptData {
		if !listed[kept.Kind+" "+kept.ID] {
			t.Errorf("the kept %s %s is not in the inventory", kept.Kind, kept.ID)
		}
	}
	if len(removed.KeptData) != 2 || removed.KeptData[0].Kind != gcp.KindDatabase ||
		removed.KeptData[1].Kind != gcp.KindRepository || len(removed.Stopped) != 2 {
		t.Errorf("Remove stopped %v and kept %v, want the Cloud SQL instance and the registry kept", removed.Stopped,
			removed.KeptData)
	}
}

// @obligation AC-50
func TestAC50EveryEstimateIsLabelledAnEstimateFromTheDatedTableWithNoBillingCall(t *testing.T) {
	h, ref := ready(t)
	before := h.fake.count(allRequests)
	estimate, err := h.driver.EstimateCost(t.Context(), ref, drivers.Scaling{})
	if err != nil || h.fake.count(allRequests) != before {
		t.Fatalf("EstimateCost gave %v and sent %d requests, want none", err, h.fake.count(allRequests)-before)
	}
	if estimate.Label != drivers.EstimateLabel || estimate.Currency != "USD" || estimate.Monthly != 17.45 ||
		!strings.Contains(strings.Join(estimate.Basis, "|"), "28 November 2026") {
		t.Errorf("the estimate is %+v, want the labelled USD figure and its dated basis", estimate)
	}
	warm, _ := h.driver.EstimateCost(t.Context(), ref, drivers.Scaling{Reserved: 1, MemoryMB: 512})
	if warm.Monthly <= estimate.Monthly || warm.Label != drivers.EstimateLabel {
		t.Errorf("one warm copy costs %v against %v, want more", warm.Monthly, estimate.Monthly)
	}
}

// @obligation AC-50
func TestAC50NoKeyTokenOrAssertionReachesAnErrorARequestBodyOrAPrintedAuth(t *testing.T) {
	h, ref := ready(t)
	h.fake.failOn("/v2/", http.StatusForbidden)
	h.fake.failOn("/v1/", http.StatusServiceUnavailable)
	h.fake.failOn("/v3/", http.StatusForbidden)
	errs := []error{
		h.driver.Wake(t.Context(), ref), h.driver.Sleep(t.Context(), ref), h.driver.EmergencyStop(t.Context(), ref),
		h.driver.ApplyScaling(t.Context(), ref, drivers.Scaling{Lanes: 1}),
	}
	_, deploy := h.driver.Deploy(t.Context(), ref, h.trusted.Image(t, repository, drivertest.Digest(1)))
	_, access := h.driver.VerifyAccess(t.Context(), drivers.Credentials{})
	_, remove := h.driver.Remove(t.Context(), ref)
	errs = append(errs, deploy, access, remove)
	auth, _ := h.driver.RegistryLogin(t.Context(), region)
	shown := []string{auth.String(), auth.GoString()}
	shown = append(shown, strings.Fields(strings.Join([]string{formatAll(auth)}, " "))...)
	for _, err := range errs {
		shown = append(shown, errText(err))
	}
	for _, secret := range []string{makeKey(t).file, makeKey(t).pem, accessToken, h.fake.assertion} {
		for _, text := range append(shown, h.outputs()...) {
			if secret != "" && strings.Contains(text, secret) && !strings.HasPrefix(text, tokenPath) {
				t.Errorf("a secret value reached %q", text)
			}
		}
	}
	if auth.Password() != accessToken || auth.User != "oauth2accesstoken" {
		t.Errorf("the registry login is %v, want the token in memory for the push", auth.User)
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func formatAll(value any) string {
	text, _ := json.Marshal(value)
	return strings.Join([]string{string(text), sprint(value)}, " ")
}

// @obligation AC-50
func TestAnEstimateSaysThatLanesCapTheCopiesAndChangeNoPrice(t *testing.T) {
	h, ref := ready(t)
	one, _ := h.driver.EstimateCost(t.Context(), ref, drivers.Scaling{Lanes: 1})
	eight, err := h.driver.EstimateCost(t.Context(), ref, drivers.Scaling{Lanes: 8})
	if err != nil || one.Monthly != eight.Monthly ||
		!slices.Contains(eight.Basis, "lanes cap how many copies run at once and add no cost") {
		t.Fatalf("1 lane costs %v and 8 lanes %v (%v), on the basis %q", one.Monthly, eight.Monthly, err, eight.Basis)
	}
}
