package gate

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate/projection"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
)

const (
	personA     = "01M8A2B3C4D5E6F7G8H9J0K1M2"
	personB     = "01M89HTRXP29V1Q0SWGP814FR5"
	personC     = "01M8C0000000000000000000C0"
	application = "P-01M8A2B3C4D5E6F7G8H9J0K1M2"
	staging     = "staging"
	addedAt     = "2026-06-01T09:00:00Z"
	imageA      = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	sourceA     = "sha256:5050505050505050505050505050505050505050505050505050505050505050"
	builtImage  = "sha256:b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"
)

const (
	admitted        = "admitted"
	bankSandbox     = "bank-sandbox"
	earlier         = "2026-09-01T09:00:00Z"
	claimRepository = "repository_id"
	claimWorkflow   = "job_workflow_ref"
	claimOwner      = "repository_owner_id"
	envelopeField   = "dsseEnvelope"
	mediaField      = "mediaType"
)

type testKey struct {
	private *ecdsa.PrivateKey
	entry   contract.TrustPolicyKeysItem
}

func newKey(t *testing.T, label, person string, presence bool, scope ...string) testKey {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(private.Public())
	if err != nil {
		t.Fatal(err)
	}
	return testKey{private: private, entry: contract.TrustPolicyKeysItem{
		KeyID: contract.Digest(chain.DigestOf(der)), Algorithm: "ecdsa-p256-sha256",
		PublicKey: base64.StdEncoding.EncodeToString(der), Store: "secure-enclave", Label: label,
		AddedAt: addedAt, Scope: scope, Presence: presence, Person: person,
	}}
}

type keyRing struct {
	a, b, c, test, outside, ci testKey
}

func newRing(t *testing.T) keyRing {
	t.Helper()
	return keyRing{
		a:       newKey(t, "laptop-a", personA, true, chain.ScopeTest, chain.ScopeStrict),
		b:       newKey(t, "hardware-b", personB, true, chain.ScopeTest, chain.ScopeStrict),
		c:       newKey(t, "laptop-c", personC, true, chain.ScopeTest, chain.ScopeStrict),
		test:    newKey(t, "test-key-a", personA, false, chain.ScopeTest),
		outside: newKey(t, "outside", personB, true, chain.ScopeTest, chain.ScopeStrict),
		ci:      newKey(t, "ci", personA, false, chain.ScopeTest),
	}
}

func basePolicy(ring keyRing) contract.TrustPolicy {
	ciKeyID, ciPublic := ring.ci.entry.KeyID, ring.ci.entry.PublicKey
	return contract.TrustPolicy{
		SchemaVersion: "1.0.0", DocType: "baori.trust-policy", Project: application, Sequence: 1,
		CreatedAt: addedAt, ExpiresAt: "2027-06-01T09:00:00Z", SignersRequired: 1, ReleasesFrom: "both",
		Production: contract.TrustPolicyProduction{MinPresenceKeys: 2, ApprovalExpiresAfterDays: 7},
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{
			staging:     {Rules: rulesTest, MaxRunsPerDay: 1000, Reach: reach()},
			bankSandbox: {Rules: rulesStrict, MaxRunsPerDay: 1000, Reach: reach()},
		},
		Keys: []contract.TrustPolicyKeysItem{ring.a.entry, ring.b.entry, ring.c.entry, ring.test.entry},
		CIIdentities: []contract.TrustPolicyCIIdentitiesItem{{
			Provider: "github", Issuer: "https://token.actions.githubusercontent.com", Label: "release workflow",
			AddedAt: addedAt, Scope: []string{chain.ScopeTest}, Signing: signingKey, KeyID: &ciKeyID,
			PublicKey: &ciPublic, Claims: map[string]json.RawMessage{
				claimRepository: json.RawMessage(`"1"`), claimOwner: json.RawMessage(`"2"`),
				claimWorkflow: json.RawMessage(`"acme/shop/.github/workflows/release.yml@refs/heads/main"`),
			},
		}},
	}
}

func reach() contract.TrustPolicyEnvironmentsValueReach {
	return contract.TrustPolicyEnvironmentsValueReach{
		PeopleDocument: contract.Digest("sha256:" + strings.Repeat("1", 64)), Domains: []string{},
		Systems: []contract.TrustPolicyEnvironmentsValueReachSystemsItem{},
	}
}

func signedPolicy(t *testing.T, policy contract.TrustPolicy) chain.Signed {
	t.Helper()
	raw, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	return chain.Signed{Digest: chain.DigestOf(raw), Payload: raw}
}

func bundleOf(t *testing.T, pt dsse.PayloadType, payload []byte, signers ...testKey) []byte {
	t.Helper()
	digest := sha256.Sum256(dsse.PAE(string(pt), payload))
	signatures := make([]dsse.Signature, 0, len(signers))
	for _, signer := range signers {
		sig, err := ecdsa.SignASN1(rand.Reader, signer.private, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		signatures = append(signatures, dsse.Signature{
			KeyID: string(signer.entry.KeyID), Sig: base64.StdEncoding.EncodeToString(sig),
		})
	}
	envelope := dsse.Envelope{
		PayloadType: string(pt), Payload: base64.StdEncoding.EncodeToString(payload), Signatures: signatures,
	}
	raw, err := json.Marshal(map[string]any{mediaField: dsse.BundleMediaType, envelopeField: envelope})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type memStore struct {
	history []chain.Signed
	fail    error
	pins    map[string]string
}

// Admits answers as policy.Store does: the current policy, or the one the sequence is pinned to.
func (m *memStore) Admits(environment string, sequence int64, named string) (bool, error) {
	current, ok, err := m.Current()
	if err != nil || !ok {
		return false, err
	}
	return named == current.Digest || m.pins[pinKey(environment, sequence)] == named, nil
}

// Pin answers as policy.Store does: the first policy a sequence is pinned to stays.
func (m *memStore) Pin(environment string, sequence int64, digest string) error {
	if m.pins == nil {
		m.pins = map[string]string{}
	}
	key := pinKey(environment, sequence)
	if held, ok := m.pins[key]; ok && held != digest {
		return policy.ErrPinned
	}
	m.pins[key] = digest
	return m.fail
}

func pinKey(environment string, sequence int64) string {
	return fmt.Sprintf("%s-%d", environment, sequence)
}

func (m *memStore) Current() (chain.Signed, bool, error) {
	if len(m.history) == 0 {
		return chain.Signed{}, false, m.fail
	}
	return m.history[len(m.history)-1], true, m.fail
}

func (m *memStore) Accepted(digest string) (chain.Signed, bool, error) {
	for _, one := range m.history {
		if one.Digest == digest {
			return one, true, m.fail
		}
	}
	return chain.Signed{}, false, m.fail
}

func (m *memStore) Append(policy chain.Signed) error {
	m.history = append(m.history, policy)
	return m.fail
}

func (m *memStore) History() ([]chain.Signed, error) {
	return m.history, m.fail
}

type fakeBuilder struct {
	built    int
	buildErr error
	live     egret.LiveResult
	liveErr  error
}

func (f *fakeBuilder) Build(_ context.Context, release chain.Signed, source string) (chain.BuildResult, error) {
	f.built++
	if f.buildErr != nil {
		return chain.BuildResult{}, f.buildErr
	}
	return chain.BuildResult{Image: builtImage, ReleaseDigest: release.Digest + source[:0]}, nil
}

func (f *fakeBuilder) Verify(_ context.Context, _ string) (chain.LiveResult, error) {
	return f.live, f.liveErr
}

type fakeLayout struct {
	files map[string][]byte
	err   error
	read  []string
}

func (f *fakeLayout) Read(_ context.Context, image string) (chain.Layout, error) {
	f.read = append(f.read, image)
	return chain.Layout{Files: f.files}, f.err
}

func emptyLayout() *fakeLayout {
	return &fakeLayout{files: map[string][]byte{projection.EntriesFile: []byte(`{}`), projection.ToolsFile: []byte(`{}`)}}
}

func at(t *testing.T, text string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func codeOfErr(err error) string {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	if err != nil {
		return "error: " + err.Error()
	}
	return admitted
}

func auditLines(t *testing.T, buffer *bytes.Buffer) []chain.AuditRecord {
	t.Helper()
	var out []chain.AuditRecord
	for _, line := range bytes.Split(bytes.TrimSpace(buffer.Bytes()), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var record chain.AuditRecord
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatal(err)
		}
		out = append(out, record)
	}
	return out
}
