package policyapi

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// productionName is the strict environment of the CI key policies.
const productionName = "production"

// ciKeyWorld is a policy in force with two people's keys and a CircleCI identity that signs with a stored key.
type ciKeyWorld struct {
	first, second, ci testKey
	trust             contract.TrustPolicy
	store             *memoryStore
	signers           seams.PolicySigners
}

func newCIKeyWorld(t *testing.T, change func(*contract.TrustPolicyCIIdentitiesItem)) ciKeyWorld {
	t.Helper()
	w := ciKeyWorld{first: newTestKey(t), second: newTestKey(t), ci: newTestKey(t)}
	w.trust = policyOfKeys(3, chain.DigestOf([]byte("2")), w.first, w.second)
	w.trust.Environments[productionName] = contract.TrustPolicyEnvironmentsValue{Rules: chain.ScopeStrict}
	id, public := contract.Digest(w.ci.id), w.ci.spki
	identity := contract.TrustPolicyCIIdentitiesItem{
		Provider: "circleci", Issuer: "https://oidc.circleci.com/org/0b8f2d6a-1c3e-4f5a-9b7c-2d4e6f8a0b1c",
		Signing: "key", KeyID: &id, PublicKey: &public, Scope: []string{chain.ScopeTest}, Label: "CircleCI, main",
		AddedAt: "2026-11-27T08:00:00Z", Claims: map[string]json.RawMessage{
			"oidc.circleci.com/project-id":             json.RawMessage(`"6c1a2b3d-4e5f-4a7b-8c9d-0e1f2a3b4c5d"`),
			"oidc.circleci.com/pipeline-definition-id": json.RawMessage(`"9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a"`),
			"oidc.circleci.com/checkout-source":        json.RawMessage(`"github.com/acme/shop"`),
			"oidc.circleci.com/checkout-ref":           json.RawMessage(`"refs/heads/main"`),
		},
	}
	if change != nil {
		change(&identity)
	}
	w.trust.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{identity}
	w.store = &memoryStore{history: []chain.Signed{signedPolicy(t, w.trust, w.first)}}
	w.signers = WithCIKeys(w.store, Signers(w.store))
	return w
}

// desiredFor is a desired state of an environment signed by the keys given.
func (w ciKeyWorld) desiredFor(t *testing.T, environment string, keys ...testKey) []byte {
	t.Helper()
	return bundleOf(t, string(desiredPT), []byte(`{"environment":"`+environment+`"}`), keys...)
}

// wantRefused fails unless the signers refused with signer-not-trusted and named no key.
func (w ciKeyWorld) wantRefused(t *testing.T, name string, signed seams.SignedBy, err error) {
	t.Helper()
	if !notTrusted(err) || len(signed.KeyIDs) != 0 || strings.Contains(err.Error(), w.ci.spki) {
		t.Fatalf("%s: got %+v %v, want signer-not-trusted", name, signed, err)
	}
}

// @obligation AC-61
// TestAC61AStoredCIKeySignsADesiredStateForStaging proves a desired state for staging signed by a CI key the trust
// policy lists by the digest of its public key is accepted as the CI kind under the policy in force, while a person's
// key still signs as a person.
func TestAC61AStoredCIKeySignsADesiredStateForStaging(t *testing.T) {
	w := newCIKeyWorld(t, nil)
	ctx := context.Background()
	signed, err := w.signers(ctx, w.desiredFor(t, stagingName, w.ci), desiredPT)
	if err != nil || signed.Kind != seams.SignerCI || !slices.Equal(signed.KeyIDs, []string{w.ci.id}) ||
		signed.PolicyDigest != w.store.history[0].Digest || signed.PolicySequence != 3 || len(signed.Persons) != 0 {
		t.Fatalf("got %+v %v, want the CI kind under the stored key", signed, err)
	}
	person, err := w.signers(ctx, w.desiredFor(t, stagingName, w.first), desiredPT)
	if err != nil || person.Kind != seams.SignerPerson {
		t.Fatalf("got %+v %v, want a person's key to sign as a person", person, err)
	}
}

// @obligation AC-61
// TestAC61AStoredCIKeyNeverSignsForProductionOrAnythingElse proves the stored CI key signs for no strict
// environment, no other payload than a desired state, and nothing once listed under another id.
func TestAC61AStoredCIKeyNeverSignsForProductionOrAnythingElse(t *testing.T) {
	w := newCIKeyWorld(t, nil)
	ctx := context.Background()
	signed, err := w.signers(ctx, w.desiredFor(t, productionName, w.ci), desiredPT)
	w.wantRefused(t, "production", signed, err)
	signed, err = w.signers(ctx, w.desiredFor(t, "nowhere", w.ci), desiredPT)
	w.wantRefused(t, "an environment the policy does not name", signed, err)
	people := bundleOf(t, string(dsse.PayloadTypePeopleDocument), []byte(`{"environment":"staging"}`), w.ci)
	signed, err = w.signers(ctx, people, dsse.PayloadTypePeopleDocument)
	w.wantRefused(t, "a people document", signed, err)
	renamed := newCIKeyWorld(t, func(identity *contract.TrustPolicyCIIdentitiesItem) {
		other := contract.Digest(chain.DigestOf([]byte("another key")))
		identity.KeyID = &other
	})
	signed, err = renamed.signers(ctx, renamed.desiredFor(t, stagingName, renamed.ci), desiredPT)
	renamed.wantRefused(t, "a key listed under another id", signed, err)
	empty := WithCIKeys(&memoryStore{}, Signers(&memoryStore{}))
	if _, err := empty(ctx, w.desiredFor(t, stagingName, w.ci), desiredPT); codeOf(err) != chain.CodePolicyUnknown {
		t.Fatalf("got %v, want policy-unknown before the first policy", err)
	}
}

// @obligation AC-61
// TestAC61RemovingTheCIKeyFromThePolicyRevokesIt proves a later policy without the CI identity revokes its key at
// once: the same desired state is refused.
func TestAC61RemovingTheCIKeyFromThePolicyRevokesIt(t *testing.T) {
	w := newCIKeyWorld(t, nil)
	desired := w.desiredFor(t, stagingName, w.ci)
	if _, err := w.signers(context.Background(), desired, desiredPT); err != nil {
		t.Fatalf("got %v, want the listed key to sign", err)
	}
	later := w.trust
	later.Sequence, later.CIIdentities = 4, []contract.TrustPolicyCIIdentitiesItem{}
	w.store.history = append(w.store.history, signedPolicy(t, later, w.first))
	signed, err := w.signers(context.Background(), desired, desiredPT)
	w.wantRefused(t, "a removed key", signed, err)
}
