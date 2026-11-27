package erase_test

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
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/erase"
)

const (
	policyDigest = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
	caseDigest   = "sha256:3333333333333333333333333333333333333333333333333333333333333333"
	staging      = "staging"
	production   = "production"
	project      = "P-01M8A2B3C4D5E6F7G8H9J0K1M2"
	nonceA       = "nonce-aaaaaaaaaaaaaaaaaaaaaa"
	nonceB       = "nonce-bbbbbbbbbbbbbbbbbbbbbb"
)

func start() time.Time { return time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC) }

// key is one signing key and its trust policy entry; a strict key needs a person present.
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

// policies is a chain.PolicyStore holding one trust policy.
type policies struct{ payload []byte }

func (p policies) Current() (chain.Signed, bool, error) {
	return chain.Signed{Digest: policyDigest, Payload: p.payload}, true, nil
}
func (policies) Accepted(string) (chain.Signed, bool, error) { return chain.Signed{}, false, nil }
func (policies) Append(chain.Signed) error                   { return nil }
func (policies) History() ([]chain.Signed, error)            { return nil, nil }

// policyOf is the schema-valid first-policy fixture (staging is a test environment) with the given keys.
func policyOf(t *testing.T, keys ...key) policies {
	t.Helper()
	fixture, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packages", "contract", "conformance",
		"trust-policy", "pass", "first-policy.json"))
	if err != nil {
		t.Fatal(err)
	}
	var policy contract.TrustPolicy
	if err := json.Unmarshal(fixture, &policy); err != nil {
		t.Fatal(err)
	}
	policy.Keys = nil
	for _, k := range keys {
		policy.Keys = append(policy.Keys, k.entry)
	}
	raw, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	return policies{payload: raw}
}

// requestOf is a valid erase request of the case on an environment, issued at a time.
func requestOf(environment, nonce string, at time.Time) map[string]any {
	return map[string]any{
		"schema_version": "1.0.0", "doc_type": "baori.erase-request", "application": project,
		"environment": environment, "case_fingerprint": caseDigest, "policy_digest": policyDigest,
		"issued_at": at.UTC().Format(time.RFC3339), "nonce": nonce,
	}
}

// subjectKind is the kind of the person a subject erase names.
const subjectKind = "customer"

// subjectID is the made-up id of the person a subject erase names.
const subjectID = "c-42"

// subjectRequestOf is a valid erase request of one subject on an environment, issued at a time.
func subjectRequestOf(environment, nonce string, at time.Time) map[string]any {
	request := requestOf(environment, nonce, at)
	delete(request, "case_fingerprint")
	request["scope"], request["subject"] = erase.ScopeSubject, map[string]string{"kind": subjectKind, "id": subjectID}
	return request
}

// bundleOf signs a request with the key as a Sigstore bundle.
func bundleOf(t *testing.T, k key, request any) []byte {
	t.Helper()
	payload, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := k.signer.Sign(dsse.PayloadTypeEraseRequest, payload)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": json.RawMessage(envelope)})
	return raw
}

// tampered is a bundle whose payload changed after it was signed.
func tampered(t *testing.T, bundle []byte) []byte {
	t.Helper()
	var outer struct {
		MediaType    string         `json:"mediaType"`
		DSSEEnvelope map[string]any `json:"dsseEnvelope"`
	}
	if err := json.Unmarshal(bundle, &outer); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(requestOf(staging, nonceB, start()))
	outer.DSSEEnvelope["payload"] = base64.StdEncoding.EncodeToString(payload)
	raw, _ := json.Marshal(outer)
	return raw
}

// unsignedBundle is a bundle of a request with no signature at all.
func unsignedBundle(t *testing.T) []byte {
	t.Helper()
	payload, _ := json.Marshal(requestOf(staging, nonceA, start()))
	raw, _ := json.Marshal(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": map[string]any{
		"payloadType": string(dsse.PayloadTypeEraseRequest), "payload": base64.StdEncoding.EncodeToString(payload),
		"signatures": []any{},
	}})
	return raw
}

// countingPart is a part that counts how often it ran and removes a fixed number of records, or fails.
type countingPart struct {
	name    string
	removed int
	fail    bool
	runs    *int
	seen    *erase.Target
}

func (p countingPart) Name() string { return p.name }

func (p countingPart) Erase(_ context.Context, target erase.Target) (int, error) {
	*p.runs++
	*p.seen = target
	if p.fail {
		return 0, errors.New("the held message store is down")
	}
	return p.removed, nil
}

// registryDigest is the subject digest the stub registry gives back, as the guard keys the person.
const registryDigest = "hmac-sha256:0000000000000000000000000000000000000000000000000000000000000001"

// registry is the guard's subject registry as a stub: three memory records and one run log, or a failure.
type registry struct{ fail bool }

func (r registry) EraseSubject(context.Context, erase.Target) (erase.Reached, error) {
	if r.fail {
		return erase.Reached{}, errors.New("the guard is down")
	}
	return erase.Reached{Digest: registryDigest, Parts: []contract.EraseReceiptErasedPartDef{
		{Part: "memory_records", Erased: 3}, {Part: runLogs, Erased: 1},
	}}, nil
}

// releases is a holder of two signed releases and a backup.
type releases struct{ fail bool }

func (r releases) Held(context.Context, erase.Target, time.Time) ([]contract.EraseReceiptHeldCopyDef, error) {
	if r.fail {
		return nil, errors.New("the backup catalogue is down")
	}
	return []contract.EraseReceiptHeldCopyDef{
		{Where: "signed_release", Until: "2027-01-05T00:00:00Z"}, {Where: "backup", Until: "2027-01-12T00:00:00Z"},
	}, nil
}

// answered is what the route answered.
type answered struct {
	status      int
	code        string
	receipt     contract.EraseReceipt
	erasedCases []string
	body        []byte
}

func post(t *testing.T, h http.Handler, environment, scope, contentType string, body []byte) answered {
	t.Helper()
	path := "/_baori/v1/environments/" + environment + "/erase"
	if scope != "" {
		path += "/" + scope
	}
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, bytes.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	mux := http.NewServeMux()
	for _, pattern := range erase.Patterns() {
		mux.Handle(pattern, h)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	raw, _ := io.ReadAll(w.Body)
	got := answered{status: w.Code, body: raw}
	var refusal struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(raw, &refusal)
	got.code = refusal.Code
	var ran struct {
		Receipt     contract.EraseReceipt `json:"receipt"`
		ErasedCases []string              `json:"erased_cases"`
	}
	_ = json.Unmarshal(raw, &ran)
	got.receipt, got.erasedCases = ran.Receipt, ran.ErasedCases
	return got
}

func (a answered) is(t *testing.T, status int, code string) {
	t.Helper()
	if a.status != status || a.code != code {
		t.Fatalf("answered %d %q, want %d %q: %s", a.status, a.code, status, code, a.body)
	}
}

func timeOf(i int) time.Duration { return time.Duration(i) * time.Second }

func itoa(i int) string { return strconv.Itoa(i) }
