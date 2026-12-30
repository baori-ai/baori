package digitalocean_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/digitalocean"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

const (
	memoryKey  = "fake-memory-key-value-0001"
	registry   = "registry.example"
	repository = registry + "/acme/agent"
	company    = "acme"
	envName    = "production"

	phaseActive   = "ACTIVE"
	phaseBuilding = "BUILDING"
	typeApp       = "app"
	policyValue   = "sha256:fake"
	otherName     = "other"
	keyValues     = "values"
	keySpec       = "spec"
	keyStatus     = "status"
	keyMessage    = "message"
)

type harness struct {
	fake    *fake
	driver  *digitalocean.Driver
	trusted *drivertest.Signer
	logs    *bytes.Buffer
	pinned  map[string]bool
	mu      sync.Mutex
	config  digitalocean.Config
	t       *testing.T
}

func envOf(f *fake) func(string) string {
	values := map[string]string{
		digitalocean.EndpointKey: f.srv.URL, "ACME_" + digitalocean.TokenKey: fakeAccess,
	}
	return func(key string) string { return values[key] }
}

func newHarness(t drivertest.T, f *fake, trusted *drivertest.Signer) *harness {
	t.Helper()
	typed, _ := t.(*testing.T)
	h := &harness{t: typed, fake: f, trusted: trusted, logs: &bytes.Buffer{}, pinned: map[string]bool{}}
	h.config = digitalocean.Config{
		Env: envOf(f), Credentials: drivers.Credentials{Source: "env:ACME_"}, Key: trusted.Public(),
		BaseImage: repository + "@" + drivertest.Digest(0), RegistryHost: registry,
		Pinned: h.pins, MemoryKey: func() (string, error) { return memoryKey, nil },
		Log:   slog.New(slog.NewTextHandler(h.logs, nil)),
		Retry: rest.Retry{Jitter: func(time.Duration) time.Duration { return 0 }},
		Poll:  rest.Poll{Every: time.Millisecond},
	}
	return h.build(t)
}

func (h *harness) build(t drivertest.T) *harness {
	t.Helper()
	made, err := digitalocean.New(h.config)
	if err != nil {
		t.Fatalf("making the driver: %v", err)
	}
	h.driver = made
	return h
}

func (h *harness) pins(context.Context, drivers.EnvironmentRef) ([]string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := []string{}
	for digest, on := range h.pinned {
		if on {
			list = append(list, digest)
		}
	}
	return list, nil
}

func (h *harness) pin(digest string, on bool) {
	h.mu.Lock()
	h.pinned[digest] = on
	h.mu.Unlock()
}

func (h *harness) deleted() []string {
	h.fake.mu.Lock()
	defer h.fake.mu.Unlock()
	found := []string{}
	for _, one := range h.fake.sent {
		if one.method == http.MethodDelete && !strings.HasPrefix(one.path, "/v2/apps/") {
			found = append(found, one.method+" "+one.path)
		}
	}
	return found
}

func (h *harness) changes() int {
	h.fake.mu.Lock()
	defer h.fake.mu.Unlock()
	n := 0
	for _, one := range h.fake.sent {
		if one.method != http.MethodGet && !strings.HasSuffix(one.path, "/validate") {
			n++
		}
	}
	return n
}

func (h *harness) outputs() []string {
	h.fake.mu.Lock()
	defer h.fake.mu.Unlock()
	out := []string{h.logs.String()}
	for _, one := range h.fake.sent {
		if one.method == http.MethodPost && one.path == "/v2/apps" {
			continue
		}
		out = append(out, one.path+"?"+one.query+" "+string(one.body))
	}
	return out
}

func (h *harness) setup(t drivertest.T) drivertest.Setup {
	t.Helper()
	return drivertest.Setup{
		Driver:   h.driver,
		Location: drivers.Location{Account: "acme-team", Region: "fra1", Tags: map[string]string{"owner": company}},
		Environment: drivers.Environment{
			Name: envName, Company: company, Settings: map[string]string{"BAORI_TRUST_POLICY_DIGEST": policyValue},
		},
		PresentID:  "baori-acme-produc-53a28f36",
		Repository: repository, Trusted: h.trusted, Other: drivertest.NewSigner(t),
		Pin:      func(digest string) { h.pin(digest, true) },
		Unpin:    func(digest string) { h.pin(digest, false) },
		Rollback: h.driver.Rollback,
		Current: func(environment drivers.EnvironmentRef) string {
			current, _ := h.driver.Current(t.Context(), environment)
			return current
		},
		Deleted: h.deleted, Changes: h.changes, Secrets: []string{fakeAccess, memoryKey}, Outputs: h.outputs,
		Credentials: drivers.Credentials{Source: "env:ACME_"},
	}
}

func fresh(t *testing.T) (*harness, drivertest.Setup) {
	t.Helper()
	h := newHarness(t, newFake(t), drivertest.NewSigner(t))
	return h, h.setup(t)
}

func attached(t *testing.T) (*harness, drivertest.Setup, drivers.EnvironmentRef) {
	t.Helper()
	h, s := fresh(t)
	return h, s, drivertest.Attach(t, s)
}

func (h *harness) ctx() context.Context { return h.t.Context() }
