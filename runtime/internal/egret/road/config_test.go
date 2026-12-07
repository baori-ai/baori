package road

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
)

// The keys of the config tests' policy: the owner's strict presence key, another person's strict presence key, the
// owner's test-only presence key, the owner's silent strict key, and a key no policy holds.
const (
	keyOwner       = "owner-laptop"
	keyOther       = "other-laptop"
	keyOwnerTest   = "owner-test-laptop"
	keyOwnerSilent = "owner-silent"
	keyStranger    = "stranger"
	personOwner    = "01M9000000000000000000OWNR"
	personOther    = "01M9000000000000000000OTHR"
	prod           = "production"
	agentRefund    = "refund"
	stepRefund     = "issue_refund"
	releaseFixture = "../../../../packages/contract/conformance/release/pass/first-release.json"
	settingKey     = "key"
	rolesWord      = "roles"
	settingType    = "type"
	settingValue   = "value"
)

// configPolicy is the trust policy of the config tests: the four keys and one test environment, staging.
func configPolicy() contract.TrustPolicy {
	key := func(id, person string, presence bool, scope ...string) contract.TrustPolicyKeysItem {
		return contract.TrustPolicyKeysItem{KeyID: contract.Digest(id), Person: person, Presence: presence, Scope: scope}
	}
	policy := trustPolicy()
	policy.Keys = []contract.TrustPolicyKeysItem{
		key(keyOwner, personOwner, true, chain.ScopeStrict), key(keyOther, personOther, true, chain.ScopeStrict),
		key(keyOwnerTest, personOwner, true, chain.ScopeTest), key(keyOwnerSilent, personOwner, false, chain.ScopeStrict),
	}
	return policy
}

// configSigners answers as policyapi.Signers does for the config tests' policy: the key named by the envelope's
// signature signed, and a key the policy does not hold is signer-not-trusted.
func configSigners(_ context.Context, bundle []byte, _ dsse.PayloadType) (seams.SignedBy, error) {
	envelope, err := dsse.EnvelopeOfBundle(bundle)
	if err != nil || len(envelope.Signatures) != 1 || envelope.Signatures[0].KeyID == keyStranger {
		return seams.SignedBy{}, chain.Refuse(chain.CodeSignerNotTrusted)
	}
	return seams.SignedBy{
		KeyIDs: []string{envelope.Signatures[0].KeyID}, Kind: seams.SignerPerson, PolicyDigest: policyDigest,
		Policy: configPolicy(),
	}, nil
}

// owners writes an approvers.json whose owner entry names the owner's person id under the baori-key issuer with the
// operator mark, and whose other entry names the other person without it.
func owners(t *testing.T) settings.Owners {
	t.Helper()
	path := filepath.Join(t.TempDir(), "approvers.json")
	file := map[string]any{"format": 1, "people": map[string]any{
		"olivia": map[string]any{
			rolesWord: []string{}, "channels": map[string]string{}, "operator": true,
			"users": map[string]string{settings.OwnerIssuer: personOwner},
		},
		"sam": map[string]any{
			rolesWord: []string{}, "channels": map[string]string{},
			"users": map[string]string{settings.OwnerIssuer: personOther},
		},
	}}
	raw, _ := json.Marshal(file)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return settings.ApproversOwners(approvers.File{Path: path})
}

// refundCode is the code version settings of the refund agent: 5 euro cents a run, one approver, one host.
func refundCode(t *testing.T) CodeSettings {
	t.Helper()
	payload, err := os.ReadFile(releaseFixture)
	if err != nil {
		t.Fatal(err)
	}
	code, refusal := settings.CodeSettingsOf(payload, agentRefund)
	if refusal != nil {
		t.Fatal(refusal)
	}
	return func(_ context.Context, agent, _ string) (contract.CodeSettings, bool, error) {
		return code, agent == agentRefund, nil
	}
}

// road is one config route over a folder, with what it applied and refused.
type configRoad struct {
	handler http.Handler
	applied *settings.Store
	count   atomic.Int32
	mu      sync.Mutex
	refused []string
}

func newConfigRoad(t *testing.T, dir string) *configRoad {
	t.Helper()
	r := &configRoad{applied: &settings.Store{Dir: dir}}
	h := NewConfigHandler(ConfigOptions{
		Policies: policies{digest: policyDigest}, Signers: configSigners, Code: refundCode(t), Owners: owners(t),
		Sequences: &Sequences{Dir: dir}, Applied: r.applied, Now: clockNow, Limiter: roomy(),
		OnApply: func(settings.Applied) { r.count.Add(1) },
	})
	r.handler = WithOnRefuse(h, func(code, environment string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.refused = append(r.refused, code+"@"+environment)
	})
	return r
}

// version is a config version of the refund agent: its exact payload bytes.
type version []byte

func (v version) digest() string { return settings.DigestOf(v) }

// configDoc writes a config version for an environment at a sequence, naming a previous digest ("" for none).
func configDoc(t *testing.T, environment string, sequence int64, previous string, values ...map[string]any) version {
	t.Helper()
	doc := map[string]any{
		"schema_version": "1.0.0", "doc_type": "baori.config-version", "config_id": "01M8XC0000000000000000000A",
		"agent": agentRefund, keyEnvironment: environment, "sequence": sequence, "created_at": "2026-12-03T09:00:00Z",
		"made_for": "sha256:" + strings.Repeat("5e", 32), "values": values,
	}
	if values == nil {
		doc["values"] = []any{}
	}
	if previous != "" {
		doc["previous"] = previous
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func runBudget(minor int) map[string]any {
	return map[string]any{
		settingKey: settings.KeyBudgetRun, settingType: "money",
		settingValue: map[string]any{"amount_minor": minor, "currency": "EUR"},
	}
}

func approverRoles(roles ...string) map[string]any {
	return map[string]any{
		settingKey: settings.KeyApprovalRoles, "target": stepRefund, settingType: rolesWord, settingValue: roles,
	}
}

// signedBundle signs a payload as a Sigstore bundle under a key id and payload type.
func signedBundle(t *testing.T, keyID string, pt dsse.PayloadType, payload []byte) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := dsse.NewSigner(keyID, dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := signer.Sign(pt, payload)
	if err != nil {
		t.Fatal(err)
	}
	return bundleOf(envelope)
}

// put sends a bundle to the config route of a path environment.
func (r *configRoad) put(t *testing.T, environment string, body []byte, header ...string) sent {
	t.Helper()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPut,
		"/_baori/v1/environments/"+environment+"/config", bytes.NewReader(body))
	request.Header.Set("Content-Type", bundleType)
	for i := 0; i+1 < len(header); i += 2 {
		request.Header.Set(header[i], header[i+1])
	}
	mux := http.NewServeMux()
	mux.Handle(chain.ConfigPattern, r.handler)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, request)
	raw, _ := io.ReadAll(w.Body)
	out := sent{status: w.Code, header: w.Header(), body: map[string]any{}}
	_ = json.Unmarshal(raw, &out.body)
	out.code, _ = out.body["code"].(string)
	return out
}

// send signs a version under a key and sends it to the route of its environment.
func (r *configRoad) send(t *testing.T, environment, keyID string, v version) sent {
	t.Helper()
	return r.put(t, environment, signedBundle(t, keyID, dsse.PayloadTypeConfigVersion, v))
}

// appliedOK checks a 200 answer of the state wanted, for the version's sequence and digest.
func (s sent) appliedOK(t *testing.T, state string, sequence int64, digest string) {
	t.Helper()
	if s.status != http.StatusOK || s.body["state"] != state || s.body["sequence"] != float64(sequence) ||
		s.body["digest"] != digest || s.header.Get(PolicyDigestHeader) != policyDigest {
		t.Fatalf("got %d %v, want 200 %s at %d %s", s.status, s.body, state, sequence, digest)
	}
	raw, _ := json.Marshal(s.body)
	if !shaped("config-upload", "ConfigAnswer", raw) {
		t.Fatalf("the answer %s is not a ConfigAnswer", raw)
	}
}

// head is the applied version of the refund agent in an environment.
func (r *configRoad) head(t *testing.T, environment string) settings.Applied {
	t.Helper()
	applied, _, err := r.applied.Get(agentRefund, environment)
	if err != nil {
		t.Fatal(err)
	}
	return applied
}

// @obligation AC-10
// A sequence at or below the last applied is refused config-sequence-stale and nothing applies; another environment's
// sequence never counts, and the config stream never touches the desired-state counter.
func TestAC10AStaleSequenceIsRefusedAndEnvironmentsCountApart(t *testing.T) {
	dir := t.TempDir()
	r := newConfigRoad(t, dir)
	v1 := configDoc(t, prod, 1, "", runBudget(500))
	r.send(t, prod, keyOwner, v1).appliedOK(t, "applied", 1, v1.digest())
	v2 := configDoc(t, prod, 2, v1.digest(), runBudget(400))
	r.send(t, prod, keyOther, v2).appliedOK(t, "applied", 2, v2.digest())
	for _, stale := range []version{
		configDoc(t, prod, 2, v1.digest(), runBudget(300)), configDoc(t, prod, 1, "", runBudget(300)),
	} {
		r.send(t, prod, keyOwner, stale).is(t, http.StatusConflict, chain.CodeConfigSequenceStale)
	}
	if head := r.head(t, prod); head.Digest != v2.digest() || r.count.Load() != 2 {
		t.Fatalf("got head %d and %d applies, want version 2 kept", head.Sequence, r.count.Load())
	}
	staging1 := configDoc(t, staging, 1, "", runBudget(300))
	r.send(t, staging, keyOwner, staging1).appliedOK(t, "applied", 1, staging1.digest())
	raw, err := os.ReadFile(filepath.Join(dir, sequencesFile)) //nolint:gosec // the test folder
	if err != nil || !strings.Contains(string(raw), `"config/refund/production":2`) ||
		!strings.Contains(string(raw), `"config/refund/staging":1`) || strings.Contains(string(raw), "desired") {
		t.Fatalf("got %s %v, want one config stream per agent and environment", raw, err)
	}
	again := newConfigRoad(t, dir)
	again.send(t, prod, keyOwner, configDoc(t, prod, 2, v1.digest(), runBudget(300))).
		is(t, http.StatusConflict, chain.CodeConfigSequenceStale)
}
