package policy

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

const (
	personA = "01M8A2B3C4D5E6F7G8H9J0K1M2"
	personB = "01M89HTRXP29V1Q0SWGP814FR5"
	personN = "01M8C0000000000000000000N0"
	project = "P-01M8A2B3C4D5E6F7G8H9J0K1M2"
)

func at(t *testing.T, text string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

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
	a, b, test, outside, n testKey
}

func newRing(t *testing.T) keyRing {
	t.Helper()
	return keyRing{
		a:       newKey(t, "laptop-a", personA, true, chain.ScopeTest, chain.ScopeStrict),
		b:       newKey(t, "hardware-b", personB, true, chain.ScopeTest, chain.ScopeStrict),
		test:    newKey(t, "test-key-a", personA, false, chain.ScopeTest),
		outside: newKey(t, "outside", personB, true, chain.ScopeTest, chain.ScopeStrict),
		n:       newKey(t, "break-glass-n", personN, true, chain.ScopeTest, chain.ScopeStrict),
	}
}

func entries(keys ...testKey) []contract.TrustPolicyKeysItem {
	out := make([]contract.TrustPolicyKeysItem, 0, len(keys))
	for _, key := range keys {
		out = append(out, key.entry)
	}
	return out
}

func basePolicy(ring keyRing) contract.TrustPolicy {
	previous := contract.Digest("sha256:" + "5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a5a")
	return contract.TrustPolicy{
		SchemaVersion: "1.0.0", DocType: "baori.trust-policy", Project: project, Sequence: 3, Previous: &previous,
		CreatedAt: addedAt, ExpiresAt: "2027-06-01T09:00:00Z", SignersRequired: 1,
		ReleasesFrom: roadBoth,
		Production:   contract.TrustPolicyProduction{MinPresenceKeys: 2, ApprovalExpiresAfterDays: 7},
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{
			"staging": {Rules: "test", MaxRunsPerDay: 1000, Reach: contract.TrustPolicyEnvironmentsValueReach{
				PeopleDocument: contract.Digest(chain.DigestOf([]byte("qa.lead@acme-shop.com"))),
				Domains:        []string{"acme-shop.com"},
				Systems:        []contract.TrustPolicyEnvironmentsValueReachSystemsItem{},
			}},
		},
		Keys:         entries(ring.a, ring.b, ring.test),
		CIIdentities: []contract.TrustPolicyCIIdentitiesItem{},
	}
}

func payloadOf(t *testing.T, policy contract.TrustPolicy) []byte {
	t.Helper()
	raw, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func bundleOf(t *testing.T, payload []byte, signers ...testKey) []byte {
	t.Helper()
	signed := dsse.PAE(PayloadType, payload)
	digest := sha256.Sum256(signed)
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
		PayloadType: PayloadType, Payload: base64.StdEncoding.EncodeToString(payload), Signatures: signatures,
	}
	raw, err := json.Marshal(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": envelope})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func currentOf(t *testing.T, policy contract.TrustPolicy, removed ...string) Current {
	t.Helper()
	payload := payloadOf(t, policy)
	signed := chain.Signed{Digest: chain.DigestOf(payload), Payload: payload}
	return Current{Signed: signed, Policy: policy, Removed: removed}
}

func nextOf(t *testing.T, current Current, change func(*contract.TrustPolicy)) contract.TrustPolicy {
	t.Helper()
	next := current.Policy
	next.Sequence++
	previous := contract.Digest(current.Signed.Digest)
	next.Previous = &previous
	next.CreatedAt, next.ExpiresAt = "2026-09-01T09:00:00Z", "2027-09-01T09:00:00Z"
	next.Environments = cloneEnvironments(current.Policy.Environments)
	next.Keys = slices.Clone(current.Policy.Keys)
	if change != nil {
		change(&next)
	}
	return next
}

func cloneEnvironments(in environments) environments {
	out := make(environments, len(in))
	for name, environment := range in {
		out[name] = environment
	}
	return out
}

func withPeople(people ...string) func(*contract.TrustPolicy) {
	return func(p *contract.TrustPolicy) {
		staging := p.Environments["staging"]
		if len(people) == 0 {
			staging.Reach.Domains = []string{}
		} else {
			staging.Reach.PeopleDocument = contract.Digest(chain.DigestOf([]byte(strings.Join(people, "\n"))))
		}
		p.Environments["staging"] = staging
	}
}

func refusedWith(t *testing.T, err error, code string) {
	t.Helper()
	var refusal egret.Refusal
	if !errors.As(err, &refusal) || refusal.Code != code {
		t.Fatalf("got %v, want the refusal %s", err, code)
	}
}

const (
	september       = "2026-09-01T10:00:00Z"
	addedAt         = "2026-06-01T09:00:00Z"
	claimRepository = "repository_id"
	claimWorkflow   = "job_workflow_ref"
	claimOwner      = "repository_owner_id"
	claimRef        = "ref"
	mainRef         = "refs/heads/main"
	notATime        = "soon"
	skippedSequence = "a skipped sequence"
)

type environments = map[string]contract.TrustPolicyEnvironmentsValue
