package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	crand "crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
)

// The made-up reach address observed state must never carry, and the people of the test policies.
const (
	canaryReach = "canary.reach@example.test"
	auditFile   = "audit.jsonl"
	stagingEnv  = "staging"
	dirSetting  = "BAORI_CONNECTOR_DIR"
	docSetting  = "BAORI_EGRET_" + "DOCUMENT_KEY"
	personOne   = "01J8A2B3C4D5E6F7G8H9J0K1M2"
	personTwo   = "01J8A2B3C4D5E6F7G8H9J0K1M3"
)

// testNow is the time the chain tests read, cut to the hour: a policy dated from it and the clock that judges it later
// never drift apart, and a real clock is never behind it.
func testNow() time.Time { return time.Now().UTC().Truncate(time.Hour) }

type chainClock struct{}

func (chainClock) Now() time.Time                             { return testNow() }
func (chainClock) Sleep(context.Context, time.Duration) error { return nil }

// signingKey is a generated P-256 presence key and the id a policy lists it under.
type signingKey struct {
	id      string
	private *ecdsa.PrivateKey
	spki    string
}

func newSigningKey(t *testing.T) signingKey {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), crand.Reader)
	if err != nil {
		t.Fatalf("making a key: %v", err)
	}
	der, _ := x509.MarshalPKIXPublicKey(private.Public())
	return signingKey{id: chain.DigestOf(der), private: private, spki: base64.StdEncoding.EncodeToString(der)}
}

// policyWith is a trust policy at sequence with the keys listed, one per person in turn, and the canary reach.
func policyWith(sequence int64, previous string, keys ...signingKey) contract.TrustPolicy {
	people := []string{personOne, personTwo}
	entries := make([]contract.TrustPolicyKeysItem, 0, len(keys))
	for i, key := range keys {
		entries = append(entries, contract.TrustPolicyKeysItem{
			AddedAt: "2026-11-24T16:00:00Z", Algorithm: "ecdsa-p256-sha256", KeyID: contract.Digest(key.id),
			Label: "Laptop", Person: people[i%2], Presence: true, PublicKey: key.spki,
			Scope: []string{chain.ScopeTest, chain.ScopeStrict}, Store: "secure-enclave",
		})
	}
	now := testNow()
	policy := contract.TrustPolicy{
		DocType: "baori.trust-policy", SchemaVersion: "1.0.0", Project: "P-01M8A2B3C4D5E6F7G8H9J0K1M2",
		Sequence: sequence, CreatedAt: contract.UtcTime(now.Format(time.RFC3339)),
		ExpiresAt:       contract.UtcTime(now.AddDate(0, 6, 0).Format(time.RFC3339)),
		SignersRequired: 1, ReleasesFrom: "both", Keys: entries, CIIdentities: []contract.TrustPolicyCIIdentitiesItem{},
		Production: contract.TrustPolicyProduction{ApprovalExpiresAfterDays: 7, MinPresenceKeys: 2},
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{stagingEnv: {
			Rules: "test", MaxRunsPerDay: 100, Reach: contract.TrustPolicyEnvironmentsValueReach{
				PeopleDocument: contract.Digest(chain.DigestOf(peoplePayload())), Domains: []string{"example.test"},
				Systems: []contract.TrustPolicyEnvironmentsValueReachSystemsItem{},
			},
		}},
	}
	if previous != "" {
		digest := contract.Digest(previous)
		policy.Previous = &digest
	}
	return policy
}

// peoplePayload is the people document of staging every test policy names: the canary reach address alone.
func peoplePayload() []byte {
	raw, _ := json.Marshal(contract.PeopleDocument{
		ContractVersion: "1", Project: "P-01M8A2B3C4D5E6F7G8H9J0K1M2", Environment: stagingEnv,
		IssuedAt: "2026-11-24T16:00:00Z", People: []string{canaryReach},
	})
	return raw
}

// putPeople sends the people document of staging, signed by key, to the wired road and gives the status.
func (c wiredChain) putPeople(t *testing.T, key signingKey) int {
	t.Helper()
	payload := peoplePayload()
	url := "http://" + c.public + "/_baori/v1/people/" + chain.DigestOf(payload)
	request, _ := http.NewRequestWithContext(t.Context(), http.MethodPut, url,
		bytes.NewReader(bundleOf(dsse.PayloadTypePeopleDocument, payload, key)))
	request.Header.Set("Content-Type", dsse.BundleMediaType)
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("sending the people document: %v", err)
	}
	_ = answer.Body.Close()
	return answer.StatusCode
}

// signed is a policy's exact bytes, its Sigstore bundle signed by keys, and its digest.
func signed(t *testing.T, policy contract.TrustPolicy, keys ...signingKey) chain.Signed {
	t.Helper()
	payload, _ := json.Marshal(policy)
	return chain.Signed{Digest: chain.DigestOf(payload), Payload: payload, Bundle: bundleOver(payload, keys...)}
}

// bundleOver is a Sigstore bundle of a trust-policy DSSE envelope over payload, signed by each key.
func bundleOver(payload []byte, keys ...signingKey) []byte {
	return bundleOf(dsse.PayloadTypeTrustPolicy, payload, keys...)
}

// bundleOf is a Sigstore bundle v0.3 of a DSSE envelope of kind over payload, signed by each key, with the first
// key's id as the public-key hint the laptop's reader asks for.
func bundleOf(kind dsse.PayloadType, payload []byte, keys ...signingKey) []byte {
	env := dsse.Envelope{PayloadType: string(kind), Payload: base64.StdEncoding.EncodeToString(payload)}
	digest := sha256.Sum256(dsse.PAE(string(kind), payload))
	hint := ""
	for _, key := range keys {
		sig, _ := ecdsa.SignASN1(crand.Reader, key.private, digest[:])
		env.Signatures = append(env.Signatures, dsse.Signature{KeyID: key.id, Sig: base64.StdEncoding.EncodeToString(sig)})
		hint = cmp.Or(hint, key.id)
	}
	bundle, _ := json.Marshal(map[string]any{
		"mediaType": dsse.BundleMediaType, "dsseEnvelope": env,
		"verificationMaterial": map[string]any{"publicKey": map[string]string{"hint": hint}},
	})
	return bundle
}

// writeFiles writes a signed policy and its bundle where the install command or break glass reads them.
func writeFiles(t *testing.T, policy chain.Signed) (string, string) {
	t.Helper()
	dir := t.TempDir()
	file, bundle := filepath.Join(dir, "policy.json"), filepath.Join(dir, "policy.sigstore.json")
	if os.WriteFile(file, policy.Payload, 0o600) != nil || os.WriteFile(bundle, policy.Bundle, 0o600) != nil {
		t.Fatal("writing the policy files")
	}
	return file, bundle
}

// wiredChain is a connector wired for real against a stand-in Egret address, with the first policy files set and
// the public routes on a loopback port.
type wiredChain struct {
	parts  egret.Parts
	public string
	dir    string
	env    map[string]string
}

func wireChain(t *testing.T, first chain.Signed) wiredChain {
	t.Helper()
	return wireChainWith(t, first, nil, &egret.MemoryStore{})
}

// wireChainWith wires the chain with extra settings laid over the environment and the connector's state store.
func wireChainWith(t *testing.T, first chain.Signed, extra map[string]string, store egret.Store) wiredChain {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(server.Close)
	file, bundle := writeFiles(t, first)
	values := connectorEnv(t, server, map[string]string{
		publicAddr: "127.0.0.1:0", policyapi.EnvPolicyFile: file, policyapi.EnvBundleFile: bundle,
		"BAORI_BUILDER_REGISTRY": "registry.npmjs.org:443",
	})
	maps.Copy(values, extra)
	var public string
	listen := func(addr string) (net.Listener, error) {
		listener, err := listenTCP(addr)
		if err == nil {
			t.Cleanup(func() { _ = listener.Close() })
			public = listener.Addr().String()
		}
		return listener, err
	}
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, ctx: t.Context(), listen: listen}
	parts, err := w.wire(egret.Settings{Env: envFrom(values), Store: store, Environment: stagingEnv})
	if err != nil || parts.FirstPolicy == nil {
		t.Fatalf("the chain was not wired: %v", err)
	}
	return wiredChain{parts: parts, public: public, dir: filepath.Dir(values["BAORI_CONNECTOR_STATE"]), env: values}
}

// put sends a policy bundle to the wired public route and gives the status.
func (c wiredChain) put(t *testing.T, policy chain.Signed) int {
	t.Helper()
	url := "http://" + c.public + "/_baori/v1/policies/" + policy.Digest
	request, _ := http.NewRequestWithContext(t.Context(), http.MethodPut, url, bytes.NewReader(policy.Bundle))
	request.Header.Set("Content-Type", dsse.BundleMediaType)
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("sending the policy: %v", err)
	}
	_ = answer.Body.Close()
	return answer.StatusCode
}

// folder is every policy file of the policies folder with its bytes; the audit log beside them is left out.
func (c wiredChain) folder(t *testing.T) map[string]string {
	t.Helper()
	held := map[string]string{}
	entries, _ := os.ReadDir(filepath.Join(c.dir, "policies"))
	for _, entry := range entries {
		if entry.Name() == auditFile {
			continue
		}
		raw, _ := os.ReadFile(filepath.Join(c.dir, "policies", entry.Name()))
		held[entry.Name()] = string(raw)
	}
	return held
}
