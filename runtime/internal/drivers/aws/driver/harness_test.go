package driver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/pins"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// memoryKey is a fake memory key: 32 bytes as 64 hex digits, built so no line holds a secret-looking value.
var memoryKey = strings.Repeat("5a", 32) //nolint:gochecknoglobals // one fixed fake key

const (
	customerSecret = "customer-secret-value-9f2"
	customerToken  = "customer-session-token-7c1"
	customerKey    = "AKIACUSTOMER"
	region         = "eu-west-1"
	account        = "123456789012"
)

// recorder is the transport every call of the driver goes through: it records what was sent, so the suite counts
// changes and deletes and reads every output.
type recorder struct {
	mu   sync.Mutex
	sent []sent
	base http.RoundTripper
}

type sent struct {
	method, path, query, target, action string
	body                                []byte
}

func (r *recorder) RoundTrip(request *http.Request) (*http.Response, error) {
	var body []byte
	if request.Body != nil {
		body, _ = io.ReadAll(request.Body)
		request.Body = io.NopCloser(bytes.NewReader(body))
	}
	form, _ := url.ParseQuery(string(body))
	r.mu.Lock()
	r.sent = append(r.sent, sent{
		method: request.Method, path: request.URL.Path, query: request.URL.RawQuery,
		target: request.Header.Get("X-Amz-Target"), action: form.Get("Action"), body: body,
	})
	r.mu.Unlock()
	return r.base.RoundTrip(request)
}

func reads() []string {
	return []string{
		"GetItem", opDescribeTable, "DescribeTimeToLive", "GetSecretValue", opDescribeSecret, "GetResources",
		"GetRole", opRoleTags, opCaller, opSimulate,
	}
}

func (s sent) change() bool {
	operation := s.target[strings.LastIndex(s.target, ".")+1:] + s.action
	if operation != "" {
		return !slices.Contains(reads(), operation)
	}
	return s.method != http.MethodGet && s.method != http.MethodHead && !strings.HasSuffix(s.path, "/invocations")
}

// deletion says whether the call deleted data: an object store, an object, a table, an item, a secret or a version.
func (s sent) deletion() bool {
	operation := s.target[strings.LastIndex(s.target, ".")+1:]
	if slices.Contains([]string{"DeleteTable", "DeleteItem", "DeleteSecret", "DeleteBucket"}, operation) {
		return true
	}
	segments := strings.Split(strings.Trim(s.path, "/"), "/")
	bucket := len(segments) == 1 && !strings.HasPrefix(s.path, "/schedule")
	version := strings.Contains(s.path, "/functions/") && strings.Contains(s.query, "Qualifier=") &&
		!strings.Contains(s.path, "provisioned") && !strings.Contains(s.path, "policy")
	return s.method == http.MethodDelete && (bucket || version)
}

func (r *recorder) count(match func(sent) bool) ([]string, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	found := []string{}
	for _, one := range r.sent {
		if match(one) {
			found = append(found, one.method+" "+one.path+" "+one.target)
		}
	}
	return found, len(found)
}

// outputs is everything sent but the one place the memory key must go, its own secret, and the memory keys sent.
func (r *recorder) outputs() ([]string, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out, keys := []string{}, []string{}
	for _, one := range r.sent {
		if strings.HasSuffix(one.target, "CreateSecret") {
			var created struct {
				SecretString string `json:"SecretString"`
			}
			_ = json.Unmarshal(one.body, &created)
			keys = append(keys, created.SecretString)
			continue
		}
		out = append(out, one.path+"?"+one.query+" "+string(one.body))
	}
	return out, keys
}

type harness struct {
	// starts is the reading of the pins during which a run starts, 0 for none.
	starts    int
	driver    *driver.Driver
	recorder  *recorder
	pinned    map[string]bool
	askedPins []string
	mu        sync.Mutex
	trusted   *drivertest.Signer
}

func env(endpoint string) func(string) string { return envKeyed(endpoint, customerKey) }

// envKeyed is env with the customer's access key id set to key.
// regionKey is the setting that names the region.
const regionKey = "AWS_REGION"

func envKeyed(endpoint, key string) func(string) string {
	values := map[string]string{
		"BAORI_DRIVERS_AWS_ENDPOINT": endpoint, "ACME_AWS_ACCESS_KEY_ID": key,
		"ACME_AWS_SECRET_ACCESS_KEY": customerSecret, "ACME_AWS_SESSION_TOKEN": customerToken, regionKey: region,
	}
	return func(key string) string { return values[key] }
}

func newHarness(t drivertest.T, endpoint string, trusted *drivertest.Signer, clock scheduler.Clock) *harness {
	t.Helper()
	return newHarnessOn(t, env(endpoint), trusted, clock)
}

// newHarnessOn is newHarness reading the settings and the customer's credentials from read.
func newHarnessOn(
	t drivertest.T, read func(string) string, trusted *drivertest.Signer, clock scheduler.Clock,
) *harness {
	t.Helper()
	h := &harness{recorder: &recorder{base: http.DefaultTransport}, pinned: map[string]bool{}, trusted: trusted}
	made, err := driver.New(driver.Config{
		Env: read, Credentials: drivers.Credentials{Source: source}, Key: trusted.Public(),
		BaseImage: "registry.example/baori-runtime:base", HTTP: &http.Client{Transport: h.recorder, Timeout: time.Minute},
		Clock: clock, Retry: call.Retry{Jitter: func(time.Duration) time.Duration { return 0 }},
		Pinned: h.pins, MemoryKey: func() (string, error) { return memoryKey, nil },
	})
	if err != nil {
		t.Fatalf("making the driver: %v", err)
	}
	h.driver = made
	return h
}

func (h *harness) pins(_ context.Context, ref drivers.EnvironmentRef) (contract.PinnedRuns, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.askedPins = append(h.askedPins, ref.ID)
	if h.starts == len(h.askedPins) {
		h.pinned[drivertest.Digest(1)] = true
	}
	held := pins.None()
	for digest, on := range h.pinned {
		if on {
			held.Releases = append(held.Releases, contract.PinnedRunsPinnedReleaseDef{
				ReleaseDigest: contract.Digest(digest), Runs: 1, OldestStartedAt: "2026-12-28T08:15:00Z",
			})
		}
	}
	return held, nil
}

func (h *harness) setup(t drivertest.T, trusted *drivertest.Signer, name string) drivertest.Setup {
	t.Helper()
	return drivertest.Setup{
		Driver:      h.driver,
		Location:    drivers.Location{Account: account, Region: region, Tags: map[string]string{"owner": company}},
		Environment: drivers.Environment{Name: envName, Company: name, Tags: map[string]string{"tier": "p"}},
		PresentID:   "baori-acme-production-bcf72b97",
		Repository:  "registry.example/acme/agent", Trusted: trusted, Other: drivertest.NewSigner(t),
		Pin:   func(digest string) { h.mu.Lock(); h.pinned[digest] = true; h.mu.Unlock() },
		Unpin: func(digest string) { h.mu.Lock(); h.pinned[digest] = false; h.mu.Unlock() },
		Rollback: func(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Release, error) {
			return h.driver.RollbackTo(ctx, environment, drivertest.Digest(1))
		},
		Current: func(environment drivers.EnvironmentRef) string {
			current, _ := h.driver.Current(t.Context(), environment)
			return current
		},
		Deleted: func() []string { found, _ := h.recorder.count(sent.deletion); return found },
		Changes: func() int { _, n := h.recorder.count(sent.change); return n },
		Secrets: []string{customerSecret, customerToken, memoryKey},
		Outputs: func() []string {
			out, _ := h.recorder.outputs()
			return out
		},
		Credentials: drivers.Credentials{Source: source},
	}
}
