package runlog

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

const policyDigest = "sha256:2222222222222222222222222222222222222222222222222222222222222222"

// key is one signing key and its trust policy entry.
type key struct {
	signer dsse.Signer
	entry  contract.TrustPolicyKeysItem
}

func newKey(t *testing.T, scope string) key {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	id := chain.DigestOf(der)
	signer, err := dsse.NewSigner(id, dsse.SchemeECDSAP256SHA256, private)
	if err != nil {
		t.Fatal(err)
	}
	return key{signer: signer, entry: contract.TrustPolicyKeysItem{
		KeyID: contract.Digest(id), Algorithm: "ecdsa-p256-sha256", PublicKey: base64.StdEncoding.EncodeToString(der),
		Scope: []string{scope}, Person: "01J0000000000000000000000P", Presence: scope == chain.ScopeStrict,
		Store: "software", Label: "test key", AddedAt: "2026-11-24T16:00:00Z",
	}}
}

// policies is a chain.PolicyStore holding one trust policy, or none.
type policies struct {
	payload []byte
	found   bool
}

func (p policies) Current() (chain.Signed, bool, error) {
	return chain.Signed{Digest: policyDigest, Payload: p.payload}, p.found, nil
}
func (policies) Accepted(string) (chain.Signed, bool, error) { return chain.Signed{}, false, nil }
func (policies) Append(chain.Signed) error                   { return nil }
func (policies) History() ([]chain.Signed, error)            { return nil, nil }

// policyOf is the schema-valid first-policy fixture with the keys and one test environment; production is never an
// environment, so a fixture that names it fails the writer schema here.
func policyOf(t *testing.T, keys ...key) policies {
	t.Helper()
	fixture, err := os.ReadFile(filepath.Join("..", "..", "..", "packages", "contract", "conformance", "trust-policy",
		"pass", "first-policy.json"))
	if err != nil {
		t.Fatal(err)
	}
	var policy contract.TrustPolicy
	if err := json.Unmarshal(fixture, &policy); err != nil {
		t.Fatal(err)
	}
	environment := policy.Environments[envStage]
	environment.Rules = chain.ScopeTest
	policy.Environments = map[string]contract.TrustPolicyEnvironmentsValue{TestEnvironment: environment}
	policy.Keys = nil
	for _, k := range keys {
		policy.Keys = append(policy.Keys, k.entry)
	}
	raw, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	c, err := contract.New(contract.Writer)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.CheckBytes("trust-policy", "", raw); err != nil {
		t.Fatalf("the test policy fails the trust-policy schema: %v", err)
	}
	return policies{payload: raw, found: true}
}

// readClaims is a valid run-log read of an environment, issued now and expiring in four minutes.
func readClaims(environment, nonce string, now time.Time) map[string]any {
	return map[string]any{
		"environment": environment, "limit": 10, "issued_at": utc(now), "expires_at": utc(now.Add(4 * time.Minute)),
		"nonce": nonce, "policy_digest": policyDigest, "contract_version": "1",
	}
}

// bundleOf signs claims with the key as a Sigstore bundle.
func bundleOf(t *testing.T, k key, claims any) []byte {
	t.Helper()
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := k.signer.Sign(dsse.PayloadTypeRunLogRead, payload)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{fieldMT: dsse.BundleMediaType, fieldEnv: json.RawMessage(envelope)})
	return raw
}

// answered is what the handler answered.
type answered struct {
	status int
	code   string
	body   []byte
}

func post(t *testing.T, h http.Handler, environment, contentType string, body []byte) answered {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		"/_baori/v1/environments/"+environment+"/run-log", bytes.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	mux := http.NewServeMux()
	mux.Handle(chain.RunLogPattern, h)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	raw, _ := io.ReadAll(w.Body)
	var refusal struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(raw, &refusal)
	return answered{status: w.Code, code: refusal.Code, body: raw}
}

func (a answered) is(t *testing.T, status int, code string) {
	t.Helper()
	if a.status != status || a.code != code {
		t.Fatalf("got %d %q (%s), want %d %q", a.status, a.code, a.body, status, code)
	}
}

// roomy is a per-caller limiter wide enough for a test that sends many requests from one address.
func roomy(now func() time.Time) *chain.Limiter {
	return &chain.Limiter{PerMinute: 1000, InFlight: 10, Clock: clock{now: now}}
}
