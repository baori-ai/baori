package azure_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

// Fake customer values: obviously fake, and the only place they are written.
//
//nolint:gosec // fake values for a fake server
const (
	notOurs      = "nope"
	runID        = "run_1"
	keyActions   = "actions"
	keyValue     = "value"
	keyData      = "dataActions"
	keyNot       = "notActions"
	keyCode      = "code"
	notFound     = "ResourceNotFound"
	clientSecret = "fake-client-secret"
	dbPassword   = "fake-db-password"
	memoryKey    = "fake-memory-key"
	subscription = "11111111-2222-3333-4444-555555555555"
	region       = "westeurope"
	company      = "acme"
	source       = "env:ACME_"
	baseImage    = "registry.example/baori-runtime:base"
)

// fastClock never sleeps: it records the waits it was asked for and moves its own time on by them.
type fastClock struct {
	mu    sync.Mutex
	now   time.Time
	waits []time.Duration
}

func (c *fastClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fastClock) Sleep(_ context.Context, wait time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.waits = append(c.waits, wait)
	c.now = c.now.Add(wait)
	return nil
}

func envOf(f *fakeARM) func(string) string {
	values := map[string]string{
		azure.KeyEndpoint: f.server.URL, azure.KeyLoginEndpoint: f.server.URL, azure.KeyRegistryEndpoint: f.server.URL,
		"ACME_" + azure.KeyTenant: "fake-tenant", "ACME_" + azure.KeyClient: "fake-client",
		"ACME_" + azure.KeySecret: clientSecret, "ACME_" + azure.KeySubscription: subscription,
	}
	return func(key string) string { return values[key] }
}

type harness struct {
	driver *azure.Driver
	fake   *fakeARM
	clock  *fastClock
	logs   *bytes.Buffer
	signer *drivertest.Signer
	mu     sync.Mutex
	pinned map[string]bool
	held   *recordedHeld
	pinErr error
}

func newHarness(t drivertest.T, f *fakeARM) *harness {
	t.Helper()
	h := &harness{
		fake: f, clock: &fastClock{now: baseTime()}, logs: &bytes.Buffer{}, signer: drivertest.NewSigner(t),
		pinned: map[string]bool{}, held: &recordedHeld{},
	}
	made, err := azure.New(azure.Config{
		Env: envOf(f), Credentials: drivers.Credentials{Source: source}, Key: h.signer.Public(), BaseImage: baseImage,
		Pinned: h.pins, Held: h.held, MemoryKey: func() (string, error) { return memoryKey, nil },
		Password: func() (string, error) { return dbPassword, nil }, Log: slog.New(slog.NewTextHandler(h.logs, nil)),
		HTTP: &http.Client{Timeout: time.Minute}, Clock: h.clock,
		Retry: rest.Retry{Jitter: func(time.Duration) time.Duration { return 0 }},
	})
	if err != nil {
		t.Fatalf("making the driver: %v", err)
	}
	h.driver = made
	return h
}

func (h *harness) pins(context.Context, drivers.EnvironmentRef) ([]string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pinErr != nil {
		return nil, h.pinErr
	}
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
	defer h.mu.Unlock()
	h.pinned[digest] = on
}

// isData says a request deleted something holding data: anything but the app and its two jobs.
func isData(path string) bool {
	lower := strings.ToLower(path)
	return !strings.Contains(lower, "/containerapps/") && !strings.Contains(lower, "/jobs/")
}

func (h *harness) setup(t drivertest.T) drivertest.Setup {
	t.Helper()
	return drivertest.Setup{
		Driver:      h.driver,
		Location:    drivers.Location{Account: subscription, Region: region, Tags: map[string]string{"owner": company}},
		Environment: drivers.Environment{Name: "prod", Company: company, Tags: map[string]string{"tier": "p"}},
		PresentID:   "baori-acme-produc-77fe5159",
		Repository:  "acme.azurecr.io/agent", Trusted: h.signer, Other: drivertest.NewSigner(t),
		Pin: func(digest string) { h.pin(digest, true) }, Unpin: func(digest string) { h.pin(digest, false) },
		Rollback: h.driver.Rollback,
		Current: func(environment drivers.EnvironmentRef) string {
			current, _ := h.driver.Current(t.Context(), environment)
			return current
		},
		Deleted:     h.fake.dataDeletions,
		Changes:     h.fake.changes,
		Secrets:     []string{clientSecret, fakeToken, dbPassword, memoryKey, fakeRefresh, fakeAccess},
		Outputs:     func() []string { return append(h.fake.outputs(), h.logs.String()) },
		Credentials: drivers.Credentials{Source: source},
	}
}

func (f *fakeARM) dataDeletions() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []string{}
	for _, path := range f.deleted {
		if isData(path) {
			out = append(out, path)
		}
	}
	return out
}

// changes counts the writes the driver made: every call that is not a read, a token request or an operation poll.
func (f *fakeARM) changes() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, one := range f.calls {
		if one.method != http.MethodGet && !strings.Contains(one.path, "oauth2") {
			count++
		}
	}
	return count
}

// outputs is everything sent but the bodies that must carry a secret to do their work: the token requests carry the
// client secret, and the app, job and server writes carry the database password and memory key as secrets Azure
// never reads back. Bearer tokens travel in a header, which is not an output.
func (f *fakeARM) outputs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []string{}
	for _, one := range f.calls {
		carrier := strings.Contains(one.path, "oauth2") || (one.method != http.MethodGet && one.body != "")
		out = append(out, one.path+"?"+one.query)
		if !carrier {
			out = append(out, one.body)
		}
	}
	return out
}

func pathOf(ref drivers.EnvironmentRef, tail string) string {
	where := strings.Split(ref.Location.ID, ":")
	return "/subscriptions/" + where[0] + "/resourceGroups/baori-" + where[1] + "/providers/" + tail
}

func toJSON(value any) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}
