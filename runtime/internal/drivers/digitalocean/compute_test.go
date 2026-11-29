package digitalocean_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/digitalocean"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

func service(f *fake) map[string]any {
	return f.apps[0].spec["services"].([]any)[0].(map[string]any)
}

func envOfService(f *fake) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, one := range service(f)["envs"].([]any) {
		entry := one.(map[string]any)
		out[entry["key"].(string)] = entry
	}
	return out
}

func TestAttachMakesTheSmallestPostgresAndAnAppPinnedByDigestWithTLSAndATrustedSource(t *testing.T) {
	h, _, _ := attached(t)
	f := h.fake
	database := f.databases[0]
	if database["engine"] != "pg" || database["size"] != "db-s-1vcpu-1gb" || database["num_nodes"] != float64(1) {
		t.Fatalf("the database is %v, want the smallest single node PostgreSQL", database)
	}
	image := service(f)["image"].(map[string]any)
	if image["registry_type"] != "DOCR" || image["digest"] != drivertest.Digest(0) || image["tag"] != nil ||
		image["deploy_on_push"] != nil || service(f)["instance_count"] != float64(1) {
		t.Fatalf("the service is %v, want DOCR by digest, no tag, no deploy on push, one instance", service(f))
	}
}

// @obligation AC-55
func TestAC55AttachSetsTLSTheDatabaseBindVariableTheTargetTheSettingsAndTheTrustedSource(t *testing.T) {
	h, _, _ := attached(t)
	f := h.fake
	database := f.databases[0]
	envs := envOfService(f)
	if envs["PGSSLMODE"]["value"] != "verify-full" || envs["BAORI_DATABASE_CA"]["value"] != "${desk.CA_CERT}" ||
		envs["BAORI_DATABASE_URL"]["value"] != "${desk.DATABASE_URL}" ||
		envs["BAORI_TARGET"]["value"] != "digitalocean" {
		t.Fatalf("the variables are %v, want TLS required and the database as a bind variable", envs)
	}
	if envs["BAORI_TRUST_POLICY_DIGEST"]["value"] != policyValue {
		t.Fatalf("the setting is %v", envs["BAORI_TRUST_POLICY_DIGEST"])
	}
	rules := f.rules[database["id"].(string)]
	if len(rules) != 1 || rules[0]["type"] != typeApp || rules[0]["value"] != f.apps[0].id {
		t.Fatalf("the firewall is %v, want the app as the one trusted source", rules)
	}
	if len(f.resources[f.apps[0].project]) != 2 {
		t.Fatalf("the project holds %v, want the app and the database", f.resources)
	}
}

func TestAttachSecretsAreEncryptedByDigitalOceanAndAReattachChangesNothing(t *testing.T) {
	h, s, environment := attached(t)
	f := h.fake
	if v := envOfService(f)["BAORI_MEMORY_KEY"]; v["type"] != "SECRET" || !strings.HasPrefix(v["value"].(string), "EV[") {
		t.Fatalf("the memory key is %v, want a SECRET variable holding the encrypted value", v)
	}
	before := h.changes()
	again, err := h.driver.AttachEnvironment(t.Context(), environment.Location, s.Environment)
	if err != nil || again != environment || h.changes() != before {
		t.Fatalf("a second attach gave %v, %v with %d more changes, want the same and none", again, err,
			h.changes()-before)
	}
}

func TestAttachNeverChangesASettingAlreadySetAndAddsANewOne(t *testing.T) {
	h, s, environment := attached(t)
	s.Environment.Settings = map[string]string{"BAORI_TRUST_POLICY_DIGEST": "sha256:other", "BAORI_NEW": "one"}
	if _, err := h.driver.AttachEnvironment(t.Context(), environment.Location, s.Environment); err != nil {
		t.Fatal(err)
	}
	envs := envOfService(h.fake)
	if envs["BAORI_TRUST_POLICY_DIGEST"]["value"] != policyValue || envs["BAORI_NEW"]["value"] != "one" {
		t.Fatalf("the settings are %v, want the first kept and the new one added", envs)
	}
	if h.fake.plain != 0 {
		t.Fatalf("a plain secret was sent again %d times", h.fake.plain)
	}
}

func TestAttachRefusesABaseImageNamedByTag(t *testing.T) {
	h, s := fresh(t)
	h.config.BaseImage = repository + ":latest"
	h.build(t)
	location, _ := h.driver.CreateLocation(t.Context(), s.Location)
	_, err := h.driver.AttachEnvironment(t.Context(), location, s.Environment)
	if !errors.Is(err, digitalocean.ErrBaseImage) {
		t.Fatalf("got %v, want ErrBaseImage", err)
	}
}

func TestAttachRefusesAnEnvironmentWithNoName(t *testing.T) {
	h, s := fresh(t)
	location, _ := h.driver.CreateLocation(t.Context(), s.Location)
	_, err := h.driver.AttachEnvironment(t.Context(), location, drivers.Environment{})
	if !errors.Is(err, digitalocean.ErrLocation) {
		t.Fatalf("got %v, want ErrLocation", err)
	}
}

func TestListingsFollowEveryPageOfTheAnswer(t *testing.T) {
	h, s := fresh(t)
	h.fake.pageSize = 1
	if _, err := h.driver.CreateLocation(t.Context(), drivers.Location{Account: otherName, Region: "ams3"}); err != nil {
		t.Fatal(err)
	}
	environment := drivertest.Attach(t, s)
	drivertest.Deploy(t, s, environment, 1)
	items, err := h.driver.Inventory(t.Context(), environment.Location)
	if err != nil || len(items) != 2 {
		t.Fatalf("got %d items, %v, want the app and the database across pages", len(items), err)
	}
}

// @obligation SV-93
// @obligation AC-54
func TestDeployIsByDigestAfterTheSignatureCheckAndAnUnsignedImageSendsNothing(t *testing.T) {
	h, s, environment := attached(t)
	unsigned := s.Trusted.Image(t, s.Repository, drivertest.Digest(1))
	unsigned.Signature = nil
	before := len(h.fake.sent)
	if _, err := h.driver.Deploy(t.Context(), environment, unsigned); err == nil {
		t.Fatal("an unsigned image was deployed")
	}
	if len(h.fake.sent) != before {
		t.Fatalf("a refused image sent %d calls, want none", len(h.fake.sent)-before)
	}
	drivertest.Deploy(t, s, environment, 1)
	image := service(h.fake)["image"].(map[string]any)
	if image["digest"] != drivertest.Digest(1) || image["tag"] != nil || image["repository"] != "agent" ||
		image["deploy_on_push"] != nil {
		t.Fatalf("the image is %v, want repository agent by the new digest only", image)
	}
}

// @obligation SV-93
// @obligation AC-54
func TestDeployResendsTheEncryptedSecretAndNeverThePlainValue(t *testing.T) {
	h, s, environment := attached(t)
	drivertest.Deploy(t, s, environment, 1)
	if h.fake.plain != 0 {
		t.Fatalf("a plain secret was sent again %d times", h.fake.plain)
	}
	for _, one := range h.fake.sent {
		update := one.method == http.MethodPut && strings.HasPrefix(one.path, "/v2/apps/")
		if update && (strings.Contains(string(one.body), memoryKey) || !strings.Contains(string(one.body), "EV[")) {
			t.Fatalf("the update body %s must carry the encrypted value only", one.body)
		}
	}
}

func TestDeployingTheRunningDigestAgainSendsNoUpdate(t *testing.T) {
	h, s, environment := attached(t)
	drivertest.Deploy(t, s, environment, 1)
	drivertest.Deploy(t, s, environment, 1)
	if n := h.fake.count(http.MethodPut, "/v2/apps/"); n != 1 {
		t.Fatalf("sent %d updates, want one", n)
	}
}

func TestDeployRefusesAnImageOutsideTheRegistryAndAnEnvironmentNotAttached(t *testing.T) {
	h, s, environment := attached(t)
	elsewhere := s.Trusted.Image(t, "ghcr.io/acme/agent", drivertest.Digest(1))
	if _, err := h.driver.Deploy(t.Context(), environment, elsewhere); !errors.Is(err, digitalocean.ErrRegistry) {
		t.Fatalf("got %v, want ErrRegistry", err)
	}
	short := s.Trusted.Image(t, registry+"/acme", drivertest.Digest(1))
	if _, err := h.driver.Deploy(t.Context(), environment, short); !errors.Is(err, digitalocean.ErrRegistry) {
		t.Fatalf("got %v, want ErrRegistry for a name with no repository", err)
	}
	h.fake.apps = nil
	_, err := h.driver.Deploy(t.Context(), environment, s.Trusted.Image(t, s.Repository, drivertest.Digest(1)))
	if !errors.Is(err, digitalocean.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestADeploymentThatFailsIsReportedByItsStateOnly(t *testing.T) {
	h, s, environment := attached(t)
	h.fake.failPhase = "ERROR"
	_, err := h.driver.Deploy(t.Context(), environment, s.Trusted.Image(t, s.Repository, drivertest.Digest(1)))
	var failed *rest.OperationError
	if !errors.As(err, &failed) || failed.State != "ERROR" {
		t.Fatalf("got %v, want an operation error in state ERROR", err)
	}
}

func TestDeployListsOnlyPinnedEarlierReleasesStillInTheKeptDeployments(t *testing.T) {
	h, s, environment := attached(t)
	first := drivertest.Deploy(t, s, environment, 1)
	h.pin(first.Digest, true)
	h.pin(drivertest.Digest(99), true)
	second := drivertest.Deploy(t, s, environment, 2)
	if len(second.Kept) != 1 || second.Kept[0] != first.Digest {
		t.Fatalf("kept %v, want only %s", second.Kept, first.Digest)
	}
}

// @obligation AC-52
// @obligation AC-55
func TestAC52TheAppServiceRunsTheBootstrapServeFormInPlaceOfTheLambdaEntrypoint(t *testing.T) {
	h, _, _ := attached(t)
	if got := service(h.fake)["run_command"]; got != "/var/task/bootstrap serve" {
		t.Fatalf("the service's run_command is %v, want the bootstrap serve form", got)
	}
}
