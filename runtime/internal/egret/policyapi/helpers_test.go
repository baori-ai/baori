package policyapi

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	crand "crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The made-up reach values of the canary test, +31 6 0000 0000 written as the schema takes it: observed state must
// carry neither.
const (
	canaryEmail  = "canary@example.test"
	canaryNumber = "+31600000000"
)

// missingFile is a path no test writes.
const missingFile = "/missing"

// stagingName is the one environment of the test policies.
const stagingName = "staging"

// testKey is one generated P-256 key and the key id the policy lists it under.
type testKey struct {
	id      string
	private *ecdsa.PrivateKey
	spki    string
}

func newTestKey(t *testing.T) testKey {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), crand.Reader)
	if err != nil {
		t.Fatalf("making a key: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(private.Public())
	if err != nil {
		t.Fatalf("encoding a key: %v", err)
	}
	return testKey{id: chain.DigestOf(der), private: private, spki: base64.StdEncoding.EncodeToString(der)}
}

func (k testKey) entry(person string) contract.TrustPolicyKeysItem {
	return contract.TrustPolicyKeysItem{
		AddedAt: "2026-11-24T16:00:00Z", Algorithm: "ecdsa-p256-sha256", KeyID: contract.Digest(k.id),
		Label: "Laptop", Person: contract.Ulid(person), Presence: true, PublicKey: k.spki,
		Scope: []string{chain.ScopeTest, chain.ScopeStrict}, Store: "secure-enclave",
	}
}

// policyOfKeys is a trust policy that passes the reader schema: the sequence, previous digest and two presence keys
// held by two people, with the canary values in the staging reach.
func policyOfKeys(sequence int64, previous string, first, second testKey) contract.TrustPolicy {
	policy := contract.TrustPolicy{
		DocType: "baori.trust-policy", SchemaVersion: "1.0.0", Project: "P-01M8A2B3C4D5E6F7G8H9J0K1M2",
		Sequence: sequence, CreatedAt: "2026-11-26T09:12:00Z", ExpiresAt: "2027-11-26T09:12:00Z",
		SignersRequired: 1, ReleasesFrom: "both",
		Production: contract.TrustPolicyProduction{ApprovalExpiresAfterDays: 7, MinPresenceKeys: 2},
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{stagingName: {
			Rules: "test", MaxRunsPerDay: 100,
			Reach: contract.TrustPolicyEnvironmentsValueReach{
				People: []string{canaryEmail, canaryNumber}, Domains: []string{"example.test"},
				Systems: []contract.TrustPolicyEnvironmentsValueReachSystemsItem{{Host: "crm.example.test", Data: "test"}},
			},
		}},
		Keys: []contract.TrustPolicyKeysItem{
			first.entry("01J8A2B3C4D5E6F7G8H9J0K1M2"), second.entry("01J8A2B3C4D5E6F7G8H9J0K1M3"),
		},
		CIIdentities: []contract.TrustPolicyCIIdentitiesItem{},
	}
	if previous != "" {
		digest := contract.Digest(previous)
		policy.Previous = &digest
	}
	return policy
}

func payloadOfPolicy(t *testing.T, policy contract.TrustPolicy) []byte {
	t.Helper()
	raw, err := json.Marshal(policy)
	if err != nil {
		t.Fatalf("encoding a policy: %v", err)
	}
	return raw
}

// bundleOf signs a payload with each key into a Sigstore bundle v0.3 holding one DSSE envelope.
func bundleOf(t *testing.T, payloadType string, payload []byte, keys ...testKey) []byte {
	t.Helper()
	env := dsse.Envelope{PayloadType: payloadType, Payload: base64.StdEncoding.EncodeToString(payload)}
	digest := sha256.Sum256(dsse.PAE(payloadType, payload))
	for _, key := range keys {
		sig, err := ecdsa.SignASN1(crand.Reader, key.private, digest[:])
		if err != nil {
			t.Fatalf("signing: %v", err)
		}
		env.Signatures = append(env.Signatures, dsse.Signature{KeyID: key.id, Sig: base64.StdEncoding.EncodeToString(sig)})
	}
	raw, err := json.Marshal(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": env})
	if err != nil {
		t.Fatalf("encoding a bundle: %v", err)
	}
	return raw
}

// signedPolicy is one signed policy: its payload, bundle and digest.
func signedPolicy(t *testing.T, policy contract.TrustPolicy, keys ...testKey) chain.Signed {
	t.Helper()
	payload := payloadOfPolicy(t, policy)
	bundle := bundleOf(t, string(dsse.PayloadTypeTrustPolicy), payload, keys...)
	signers := make([]string, 0, len(keys))
	for _, key := range keys {
		signers = append(signers, key.id)
	}
	return chain.Signed{Digest: chain.DigestOf(payload), Payload: payload, Bundle: bundle, Signers: signers}
}

// memoryStore is a policy store double that records every append; the real store is the chain package's.
type memoryStore struct {
	mu       sync.Mutex
	history  []chain.Signed
	failRead error
	failAdd  error
}

func (m *memoryStore) Current() (chain.Signed, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failRead != nil || len(m.history) == 0 {
		return chain.Signed{}, false, m.failRead
	}
	return m.history[len(m.history)-1], true, nil
}

func (m *memoryStore) Accepted(digest string) (chain.Signed, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, one := range m.history {
		if one.Digest == digest {
			return one, true, nil
		}
	}
	return chain.Signed{}, false, m.failRead
}

func (m *memoryStore) Append(policy chain.Signed) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failAdd != nil {
		return m.failAdd
	}
	m.history = append(m.history, policy)
	return nil
}

func (m *memoryStore) History() ([]chain.Signed, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]chain.Signed(nil), m.history...), nil
}

// fixedClock is a clock that stays at one time.
type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time                             { return c.now }
func (c fixedClock) Sleep(context.Context, time.Duration) error { return nil }

func testNow() time.Time { return time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC) }

// put sends one policy upload through the route as the connector serves it.
func put(handler http.Handler, digest, mediaType string, body []byte) *httptest.ResponseRecorder {
	return serve(handler, digest, mediaType, bytes.NewReader(body))
}

// serve sends one upload with any body reader.
func serve(handler http.Handler, digest, mediaType string, body io.Reader) *httptest.ResponseRecorder {
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPut, "/_baori/v1/policies/"+digest,
		body)
	request.Header.Set("Content-Type", mediaType)
	request.RemoteAddr = "192.0.2.1:4000"
	mux := http.NewServeMux()
	mux.Handle(chain.PolicyPattern, handler)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	return recorder
}

// refusalOf reads a refusal body.
func refusalOf(t *testing.T, recorder *httptest.ResponseRecorder) (string, string, string) {
	t.Helper()
	var body struct {
		Code      string `json:"code"`
		Sentence  string `json:"sentence"`
		ChainCode string `json:"chain_code"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("the refusal is not JSON: %q", recorder.Body.String())
	}
	return body.Code, body.Sentence, body.ChainCode
}

// mustPolicy reads a policy payload back.
func mustPolicy(t *testing.T, payload []byte) contract.TrustPolicy {
	t.Helper()
	policy, err := policyOf(payload)
	if err != nil {
		t.Fatalf("reading a policy: %v", err)
	}
	return policy
}
