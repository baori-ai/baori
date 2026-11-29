package gcp_test

import (
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// fakeGoogle plays the Google Cloud APIs the driver calls, in the shapes the official pages document, read on
// 28 November 2026:
//   - OAuth 2.0 JWT bearer grant: https://docs.cloud.google.com/iam/docs/keys-create-delete and
//     https://developers.google.com/identity/protocols/oauth2/service-account
//   - Cloud Run Admin API v2 services, revisions, jobs and operations:
//     https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services
//   - Cloud SQL Admin API v1 instances, users and operations:
//     https://docs.cloud.google.com/sql/docs/postgres/admin-api/rest/v1/instances
//   - Artifact Registry v1 repositories:
//     https://docs.cloud.google.com/artifact-registry/docs/reference/rest/v1/projects.locations.repositories/create
//   - Cloud Scheduler v1 jobs: https://docs.cloud.google.com/scheduler/docs/reference/rest/v1/projects.locations.jobs
//   - Cloud Resource Manager v3 testIamPermissions:
//     https://docs.cloud.google.com/resource-manager/reference/rest/v3/projects/testIamPermissions
//   - Cloud Monitoring v3 timeSeries.list:
//     https://docs.cloud.google.com/monitoring/api/ref_v3/rest/v3/projects.timeSeries/list
//
// It serves every host on one address, told apart by path, and it checks what Google checks: a signed assertion, a
// bearer token, an etag on a Cloud Run patch, and a unique name on every create.
type fakeGoogle struct {
	t      *testing.T
	server *httptest.Server
	public *rsa.PublicKey

	mu        sync.Mutex
	requests  []sentRequest
	tokens    int
	granted   map[string]bool
	repos     map[string]doc
	instances map[string]doc
	services  map[string]doc
	revisions map[string][]doc
	jobs      map[string]doc
	ticks     map[string]doc
	runs      []doc
	ops       map[string]int
	opSeq     int
	failures  map[string]*failure
	series    []any
	assertion string
	claims    []byte
	pageSize  int
	asked     []string
	opError   bool
	noOpName  bool
	instant   bool
	sqlFails  bool
	lastOp    string
}

type doc = map[string]any

type sentRequest struct {
	method, path, query, auth string
	body                      []byte
}

func newFake(t *testing.T, public *rsa.PublicKey) *fakeGoogle {
	t.Helper()
	f := &fakeGoogle{
		t: t, public: public, granted: map[string]bool{}, repos: map[string]doc{}, instances: map[string]doc{},
		services: map[string]doc{}, revisions: map[string][]doc{}, jobs: map[string]doc{}, ticks: map[string]doc{},
		ops: map[string]int{}, failures: map[string]*failure{}, pageSize: 2,
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

type failure struct {
	status int
	left   int
}

func (f *fakeGoogle) failOn(match string, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures[match] = &failure{status: status, left: -1}
}

func (f *fakeGoogle) failTimes(match string, status, times int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures[match] = &failure{status: status, left: times}
}

func (f *fakeGoogle) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, sentRequest{
		method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, auth: r.Header.Get("Authorization"), body: body,
	})
	for match, one := range f.failures {
		if one.left != 0 && strings.Contains(r.Method+" "+r.URL.Path, match) {
			one.left--
			reply(w, one.status, doc{fieldError: doc{fieldStatus: "FAKE_REFUSAL", fieldMessage: "secret-looking message"}})
			return
		}
	}
	if r.URL.Path == tokenPath {
		f.token(w, body)
		return
	}
	if r.Header.Get("Authorization") != "Bearer fake-access-token" {
		reply(w, http.StatusUnauthorized, doc{fieldError: doc{fieldStatus: "UNAUTHENTICATED"}})
		return
	}
	f.route(w, r, body)
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func refuse(w http.ResponseWriter, status int, code string) {
	reply(w, status, doc{fieldError: doc{fieldStatus: code}})
}

func (f *fakeGoogle) token(w http.ResponseWriter, body []byte) {
	form := parseForm(string(body))
	f.assertion = form["assertion"]
	if form["grant_type"] != "urn:ietf:params:oauth:grant-type:jwt-bearer" || !f.signedByKey(form["assertion"]) {
		reply(w, http.StatusBadRequest, doc{fieldError: "invalid_grant", "error_description": "bad assertion"})
		return
	}
	f.tokens++
	reply(w, http.StatusOK, doc{"access_token": "fake-access-token", "expires_in": 3600, "token_type": "Bearer"})
}

func parseForm(raw string) map[string]string {
	out := map[string]string{}
	for _, pair := range strings.Split(raw, "&") {
		key, value, _ := strings.Cut(pair, "=")
		out[key] = strings.NewReplacer("%3A", ":", "%2F", "/", "%2E", ".").Replace(value)
	}
	return out
}

func (f *fakeGoogle) signedByKey(assertion string) bool {
	payload, _, err := signing.VerifyJWT(assertion, func(string) (signing.JWK, error) {
		return signing.JWK{Public: f.public}, nil
	})
	f.claims = payload
	return err == nil
}

func (f *fakeGoogle) count(match func(sentRequest) bool) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	total := 0
	for _, one := range f.requests {
		if match(one) {
			total++
		}
	}
	return total
}

func (f *fakeGoogle) newOp(prefix string) string {
	if f.noOpName {
		return ""
	}
	f.opSeq++
	name := fmt.Sprintf("%s/operations/op-%d", prefix, f.opSeq)
	f.ops[name] = 0
	f.lastOp = name
	return name
}

func (f *fakeGoogle) sqlOpName() string {
	if f.noOpName {
		return ""
	}
	f.opSeq++
	name := fmt.Sprintf("sqlop-%d", f.opSeq)
	f.ops[name] = 0
	return name
}

func (f *fakeGoogle) opState(w http.ResponseWriter, name string) {
	f.ops[name]++
	done := doc{fieldName: name, "done": f.ops[name] > 1 || f.instant}
	if f.opError && f.ops[name] > 1 {
		done[fieldError] = doc{"code": 9, fieldMessage: "secret-looking operation message"}
	}
	reply(w, http.StatusOK, done)
}

func stamp(n int) string {
	return time.Date(2026, 11, 28, 12, 0, n, 0, time.UTC).Format(time.RFC3339Nano)
}

func (f *fakeGoogle) revoke(names ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, one := range names {
		delete(f.granted, one)
	}
}

func (f *fakeGoogle) lastAsked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked
}

func (f *fakeGoogle) lastOpPolls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ops[f.lastOp]
}

func (f *fakeGoogle) revisionsOf(ref drivers.EnvironmentRef) []doc {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.revisions[serviceName(ref)]
}

func (f *fakeGoogle) edit(change func(*fakeGoogle)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

func (f *fakeGoogle) sent(method, contains string) []sentRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []sentRequest{}
	for _, one := range f.requests {
		if one.method == method && strings.Contains(one.path, contains) {
			out = append(out, one)
		}
	}
	return out
}
