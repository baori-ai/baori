package gcp_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/gcp"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

const (
	fieldPrivate = "private_key"
	fieldStatus  = "status"
	firstValue   = "first"
	fieldValue   = "value"
	fieldName    = "name"
	fieldMessage = "message"
	fieldLabels  = "labels"
	fieldError   = "error"
	fieldEmail   = "client_email"
	fieldInt64   = "int64Value"
	stateEnabled = "ENABLED"
	policyAlways = "ALWAYS"
	tokenPath    = "/token"
	pemType      = "PRIVATE KEY"
	fakeKeyID    = "fake-key-id"
	trustSetting = "BAORI_TRUST_POLICY_DIGEST"
	labelTrue    = "true"
	verbWake     = "wake"
	project      = "acme-project"
	region       = "europe-west1"
	company      = "acme"
	envName      = "production"
	account      = "baori@acme-project.iam.gserviceaccount.com"
	accessToken  = "fake-access-token"
	source       = "env:ACME_"
	repository   = "europe-west1-docker.pkg.dev/acme-project/baori/agent"
	baseImage    = "europe-west1-docker.pkg.dev/acme-project/baori/base@sha256:0"
)

type testKey struct {
	private *rsa.PrivateKey
	pem     string
	file    string
}

var (
	keyOnce sync.Once //nolint:gochecknoglobals // one key made once for every test
	theKey  testKey   //nolint:gochecknoglobals // the key keyOnce made
)

func makeKey(tb testing.TB) testKey {
	tb.Helper()
	keyOnce.Do(func() {
		private, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			tb.Fatalf("making a key: %v", err)
		}
		der, _ := x509.MarshalPKCS8PrivateKey(private)
		written := string(pem.EncodeToMemory(&pem.Block{Type: pemType, Bytes: der}))
		file, _ := json.Marshal(map[string]string{
			"type": "service_account", "project_id": project, "private_key_id": fakeKeyID,
			fieldPrivate: written, fieldEmail: account,
		})
		theKey = testKey{private: private, pem: written, file: string(file)}
	})
	return theKey
}

type instantClock struct {
	mu  sync.Mutex
	now time.Time
}

func newClock() *instantClock {
	return &instantClock{now: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
}

func (c *instantClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *instantClock) Sleep(_ context.Context, span time.Duration) error {
	c.advance(span)
	return nil
}

func (c *instantClock) advance(span time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(span)
}

type heldWakes struct {
	mu        sync.Mutex
	once      []wakes.Wake
	repeating []wakes.Wake
	cancelled []string
}

func (h *heldWakes) Once(_ context.Context, wake wakes.Wake) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.once = append(h.once, wake)
	return nil
}

func (h *heldWakes) Repeat(_ context.Context, wake wakes.Wake, _ entries.Schedule) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.repeating = append(h.repeating, wake)
	return nil
}

func (h *heldWakes) Cancel(_ context.Context, wake wakes.Wake) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cancelled = append(h.cancelled, wake.Name)
	return nil
}

type harness struct {
	fake    *fakeGoogle
	driver  *gcp.Driver
	clock   *instantClock
	held    *heldWakes
	mu      sync.Mutex
	pinned  map[string]bool
	trusted *drivertest.Signer
}

func envOf(endpoint, file string) func(string) string {
	values := map[string]string{gcp.EndpointKey: endpoint, "ACME_" + gcp.KeyEnv: file}
	return func(key string) string { return values[key] }
}

func newHarness(t drivertest.T, trusted *drivertest.Signer) *harness {
	t.Helper()
	return newHarnessWith(t, trusted, func(*gcp.Config) {})
}

func newHarnessWith(t drivertest.T, trusted *drivertest.Signer, change func(*gcp.Config)) *harness {
	t.Helper()
	inner := t.(*testing.T)
	key := makeKey(inner)
	h := &harness{
		fake: newFake(inner, &key.private.PublicKey), clock: newClock(), held: &heldWakes{}, pinned: map[string]bool{},
		trusted: trusted,
	}
	h.fake.grantAll()
	cfg := gcp.Config{
		Env: envOf(h.fake.server.URL, key.file), Credentials: drivers.Credentials{Source: source},
		Key: trusted.Public(), BaseImage: baseImage, Held: h.held,
		HTTP: &http.Client{Timeout: time.Minute}, Clock: h.clock, Pinned: h.pins,
		Retry: rest.Retry{Jitter: func(time.Duration) time.Duration { return 0 }},
	}
	change(&cfg)
	made, err := gcp.New(cfg)
	if err != nil {
		t.Fatalf("making the driver: %v", err)
	}
	h.driver = made
	return h
}

func ready(t *testing.T) (*harness, drivers.EnvironmentRef) {
	t.Helper()
	h := newHarness(t, drivertest.NewSigner(t))
	return h, h.attach(t)
}

func (h *harness) attach(t *testing.T) drivers.EnvironmentRef {
	t.Helper()
	s := h.setup(t, h.trusted)
	return drivertest.Attach(t, s)
}

func (h *harness) deploy(t *testing.T, ref drivers.EnvironmentRef, n int) drivers.Release {
	t.Helper()
	release, err := h.driver.Deploy(t.Context(), ref, h.trusted.Image(t, repository, drivertest.Digest(n)))
	if err != nil {
		t.Fatalf("deploying release %d: %v", n, err)
	}
	return release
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
	defer h.mu.Unlock()
	h.pinned[digest] = on
}

func isChange(one sentRequest) bool {
	return one.method != http.MethodGet && one.path != tokenPath && !strings.HasSuffix(one.path, ":testIamPermissions")
}

func (h *harness) outputs() []string {
	h.fake.mu.Lock()
	defer h.fake.mu.Unlock()
	out := []string{}
	for _, one := range h.fake.requests {
		out = append(out, one.path+"?"+one.query+" "+string(one.body))
	}
	return out
}

func (h *harness) setup(t drivertest.T, trusted *drivertest.Signer) drivertest.Setup {
	t.Helper()
	key := makeKey(t.(*testing.T))
	return drivertest.Setup{
		Driver:      h.driver,
		Location:    drivers.Location{Account: project, Region: region, Tags: map[string]string{"owner": company}},
		Environment: drivers.Environment{Name: envName, Company: company, Tags: map[string]string{"tier": "p"}},
		PresentID:   "baori-acme-production-93da21b6",
		Repository:  repository, Trusted: trusted, Other: drivertest.NewSigner(t),
		Pin:      func(digest string) { h.pin(digest, true) },
		Unpin:    func(digest string) { h.pin(digest, false) },
		Rollback: h.driver.Rollback,
		Current: func(environment drivers.EnvironmentRef) string {
			current, _ := h.driver.Current(t.Context(), environment)
			return current
		},
		Deleted:     h.fake.deleted,
		Changes:     func() int { return h.fake.count(isChange) },
		Secrets:     []string{key.file, key.pem, accessToken},
		Outputs:     h.outputs,
		Credentials: drivers.Credentials{Source: source},
	}
}

func (f *fakeGoogle) grantAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, one := range gcp.Permissions() {
		f.granted[one] = true
	}
}

func (f *fakeGoogle) deleted() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []string{}
	for _, one := range f.requests {
		if one.method == http.MethodDelete {
			out = append(out, one.path)
		}
	}
	return out
}

func sprint(value any) string { return fmt.Sprintf("%v %+v %#v %s", value, value, value, value) }

func tryAttach(t drivertest.T, s drivertest.Setup) (drivers.EnvironmentRef, error) {
	t.Helper()
	location, err := s.Driver.CreateLocation(t.Context(), s.Location)
	if err != nil {
		return drivers.EnvironmentRef{}, err
	}
	return s.Driver.AttachEnvironment(t.Context(), location, s.Environment)
}
