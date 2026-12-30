package location

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The names the tests use more than once.
const (
	fieldName  = "name"
	place      = "eu-main"
	staging    = "staging"
	qa         = "qa"
	person     = "person"
	strictBot  = "strict-bot"
	tester     = "tester"
	stranger   = "stranger"
	locations  = "/_baori/v1/locations/"
	attachPath = locations + place + "/environments/"
)

// now is the fixed clock every location test reads.
var now = time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // a fixed test clock

func clockNow() time.Time { return now }

// signerKey is one test key: its signer and its trust-policy entry.
type signerKey struct {
	signer dsse.Signer
	entry  contract.TrustPolicyKeysItem
}

// world is a trust policy with four keys, and the signers that verify under it as policyapi.Signers does: a person's
// strict presence key, a strict key with no presence, a test key and a key the policy does not list.
type world struct {
	keys   map[string]signerKey
	policy contract.TrustPolicy
}

func newWorld(t *testing.T) world {
	t.Helper()
	w := world{keys: map[string]signerKey{}}
	for name, shape := range map[string]struct {
		scope    []string
		presence bool
	}{
		person: {[]string{chain.ScopeStrict}, true}, strictBot: {[]string{chain.ScopeStrict}, false},
		tester: {[]string{chain.ScopeTest}, true}, stranger: {[]string{chain.ScopeStrict}, true},
	} {
		w.keys[name] = newKey(t, name, shape.scope, shape.presence)
	}
	w.policy = contract.TrustPolicy{
		Project: "P-01M89HTRXP29V1Q0SWGP814FR5",
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{
			staging: {Rules: "test"}, qa: {Rules: rulesStrict},
		},
	}
	for _, name := range []string{person, strictBot, tester} {
		w.policy.Keys = append(w.policy.Keys, w.keys[name].entry)
	}
	return w
}

func newKey(t *testing.T, name string, scope []string, presence bool) signerKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	id := chain.DigestOf(der)
	signer, err := dsse.NewSigner(id, dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatal(err)
	}
	return signerKey{signer: signer, entry: contract.TrustPolicyKeysItem{
		KeyID: contract.Digest(id), Algorithm: "ecdsa-p256-sha256", PublicKey: base64.StdEncoding.EncodeToString(der),
		Person: "01J000000000000000000" + strings.ToUpper(name[:1]) + "PRSN", Presence: presence, Scope: scope,
		Label: name,
	}}
}

// signers verifies a bundle under the strict and test keys of the policy and says who signed, as policyapi does.
func (w world) signers(_ context.Context, bundle []byte, pt dsse.PayloadType) (seams.SignedBy, error) {
	by := seams.SignedBy{Kind: seams.SignerTestKey, PolicyDigest: "sha256:" + strings.Repeat("2", 64), Policy: w.policy}
	for _, scope := range []string{chain.ScopeStrict, chain.ScopeTest} {
		keys, err := chain.KeySetOf(w.policy, scope)
		if err != nil {
			return seams.SignedBy{}, err
		}
		if _, verified, err := dsse.VerifyBundle(bundle, keys, string(pt)); err == nil {
			by.KeyIDs = append(by.KeyIDs, verified...)
		}
	}
	if len(by.KeyIDs) == 0 {
		return seams.SignedBy{}, chain.Refuse(chain.CodeSignerNotTrusted)
	}
	for _, key := range w.policy.Keys {
		if slices.Contains(by.KeyIDs, string(key.KeyID)) {
			by.Persons = append(by.Persons, key.Person)
		}
	}
	return by, nil
}

// request is a location request for staging and production, issued ten seconds ago and good for 200 seconds more.
func request(nonce string) map[string]any {
	return map[string]any{
		"location": place, "account": "123456789012", "region": roleRegion,
		"environments": []any{
			map[string]any{fieldName: staging, Production: false},
			map[string]any{fieldName: qa, Production: false},
			map[string]any{fieldName: Production, Production: true, "log_retention_days": 90},
		},
		"nonce": nonce, "issued_at": now.Add(-10 * time.Second).Format(time.RFC3339),
		"expires_at": now.Add(200 * time.Second).Format(time.RFC3339), "contract_version": "1",
	}
}

// only keeps the environments of a request with these names.
func only(doc map[string]any, names ...string) map[string]any {
	var kept []any
	for _, environment := range doc["environments"].([]any) {
		if slices.Contains(names, environment.(map[string]any)[fieldName].(string)) {
			kept = append(kept, environment)
		}
	}
	doc["environments"] = kept
	return doc
}

// bundle signs a document with a key as a Sigstore bundle v0.3 of the location-request payload type.
func (w world) bundle(t *testing.T, key string, doc any) []byte {
	t.Helper()
	payload, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := w.keys[key].signer.Sign(dsse.PayloadTypeLocationRequest, payload)
	if err != nil {
		t.Fatal(err)
	}
	return wrap(envelope)
}

func wrap(envelope []byte) []byte {
	raw, _ := json.Marshal(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": json.RawMessage(envelope)})
	return raw
}

// fakeDriver records the calls the gate makes and makes a memory key inside AttachEnvironment, as the AWS driver does.
// fail makes the next attach fail with an error that carries the memory key and an ARN holding it.
type fakeDriver struct {
	drivers.Driver
	mu        sync.Mutex
	locations []drivers.Location
	attached  []drivers.Environment
	keys      []string
	fail      bool
}

func (d *fakeDriver) CreateLocation(_ context.Context, location drivers.Location) (drivers.LocationRef, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.locations = append(d.locations, location)
	return drivers.LocationRef{ID: location.Account + ":" + location.Region}, nil
}

func (d *fakeDriver) AttachEnvironment(_ context.Context, location drivers.LocationRef, environment drivers.Environment,
) (drivers.EnvironmentRef, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	key := base64.StdEncoding.EncodeToString(raw)
	d.keys = append(d.keys, key)
	if d.fail {
		d.fail = false
		return drivers.EnvironmentRef{}, errors.New("CreateSecret failed for arn:aws:secretsmanager:eu-west-1:" +
			"123456789012:secret:baori/" + environment.Name + " with SecretString " + key)
	}
	d.attached = append(d.attached, environment)
	return drivers.EnvironmentRef{Location: location, ID: "baori-env-" + environment.Name}, nil
}

func (d *fakeDriver) calls() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.locations) + len(d.attached)
}

// rig is the two handlers on one mux, with their driver, replay folder and audit buffer.
type rig struct {
	mux    *http.ServeMux
	driver *fakeDriver
	audit  *bytes.Buffer
	dir    string
}

func newRig(t *testing.T, w world, names Namer) rig {
	t.Helper()
	return rigIn(t, w, names, t.TempDir(), &fakeDriver{})
}

func rigIn(t *testing.T, w world, names Namer, dir string, driver *fakeDriver) rig {
	t.Helper()
	audit := &bytes.Buffer{}
	o := Options{
		Signers: w.signers, Driver: driver, Nonces: &NonceFiles{Dir: dir}, Audit: &AuditLog{W: audit},
		Company: testCompany, Names: names, Now: clockNow,
		Limiter: &chain.Limiter{PerMinute: 1000, InFlight: 10, Clock: clock{now: clockNow}},
	}
	mux := http.NewServeMux()
	mux.Handle(chain.LocationPattern, NewCreateHandler(o))
	mux.Handle(chain.LocationEnvironmentPattern, NewAttachHandler(o))
	return rig{mux: mux, driver: driver, audit: audit, dir: dir}
}

// sent is what a handler answered, with the raw bytes.
type sent struct {
	status int
	code   string
	raw    []byte
	header http.Header
}

func (r rig) put(t *testing.T, path, contentType string, body []byte) sent {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPut, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	r.mux.ServeHTTP(w, req)
	raw, _ := io.ReadAll(w.Body)
	out := sent{status: w.Code, raw: raw, header: w.Header()}
	var refusal struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(raw, &refusal)
	out.code = refusal.Code
	return out
}

func (r rig) send(t *testing.T, path string, body []byte) sent {
	t.Helper()
	return r.put(t, path, dsse.BundleMediaType, body)
}

func (s sent) is(t *testing.T, status int, code string) {
	t.Helper()
	if s.status != status || s.code != code {
		t.Fatalf("got %d %q (%s), want %d %q", s.status, s.code, s.raw, status, code)
	}
}

// records reads the audit lines.
func (r rig) records(t *testing.T) []AuditRecord {
	t.Helper()
	var out []AuditRecord
	for line := range strings.SplitSeq(strings.TrimSpace(r.audit.String()), "\n") {
		var record AuditRecord
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("audit line %q: %v", line, err)
		}
		out = append(out, record)
	}
	return out
}

func nonce(n int) string {
	return "Zx8q2v7mF0xYp3LkT9wZb" + strings.Repeat(string("abcdefghij"[n]), 3)
}
