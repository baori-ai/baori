package road

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/policy/ciidentity"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The fixture CircleCI organisation, project and pipeline definition the CI identities of these tests name.
const (
	circleOrgIssuer = "https://oidc.circleci.com/org/0b8f2d6a-1c3e-4f5a-9b7c-2d4e6f8a0b1c"
	circleProject   = "6c1a2b3d-4e5f-4a7b-8c9d-0e1f2a3b4c5d"
	circleDef       = "9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a"
)

// circleIdentity is a test-scoped CircleCI identity matched on its stable ids, signing as given.
func circleIdentity(signing string) contract.TrustPolicyCIIdentitiesItem {
	claims := map[string]json.RawMessage{}
	for name, value := range map[string]string{
		ciidentity.ClaimCircleCIProject: circleProject, ciidentity.ClaimCircleCIPipelineDefinition: circleDef,
		ciidentity.ClaimCircleCICheckoutSource: "github.com/acme/shop", ciidentity.ClaimCircleCICheckoutRef: "main",
		"aud": ciidentity.AudienceSigstore,
	} {
		claims[name], _ = json.Marshal(value)
	}
	return contract.TrustPolicyCIIdentitiesItem{
		Provider: ciidentity.ProviderCircleCI, Issuer: circleOrgIssuer, Signing: signing, Claims: claims,
		Scope: []string{chain.ScopeTest}, Label: "CircleCI, main", AddedAt: "2026-11-01T00:00:00Z",
	}
}

// ciKeyStore is a policy store holding the road's trust policy with the CI identities given, staging under rules.
func ciKeyStore(t *testing.T, rules string, identities ...contract.TrustPolicyCIIdentitiesItem) keylessPolicies {
	t.Helper()
	policy := trustPolicy()
	policy.Sequence = 3
	policy.Environments[staging] = contract.TrustPolicyEnvironmentsValue{Rules: rules}
	policy.CIIdentities = identities
	payload, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	return keylessPolicies{payload: payload}
}

// ciKey is a CI job's stored key and the CircleCI identity that lists it by the digest of its public key.
type ciKey struct {
	private  *ecdsa.PrivateKey
	id       string
	identity contract.TrustPolicyCIIdentitiesItem
}

func newCIKey(t *testing.T) ciKey {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(private.Public())
	if err != nil {
		t.Fatal(err)
	}
	id, public := contract.Digest(chain.DigestOf(der)), base64.StdEncoding.EncodeToString(der)
	identity := circleIdentity("key")
	identity.KeyID, identity.PublicKey = &id, &public
	return ciKey{private: private, id: string(id), identity: identity}
}

// upload is a desired upload for staging whose envelope the CI key signed.
func (k ciKey) upload(t *testing.T) []byte {
	t.Helper()
	signer, err := dsse.NewSigner(k.id, dsse.SchemeECDSAP256SHA256, k.private)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(desiredDoc(staging, 1))
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := signer.Sign(dsse.PayloadTypeC9DesiredState, payload)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(struct {
		Desired       json.RawMessage `json:"desired"`
		ReleaseBundle string          `json:"release_bundle"`
	}{envelope, base64.StdEncoding.EncodeToString([]byte("release bundle"))})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// ciKeyRig is the real desired route with the policy signers and CI keys over a policy store.
func ciKeyRig(t *testing.T, store keylessPolicies) *desiredRig {
	t.Helper()
	rig := newDesiredRig(t)
	rig.options.Policies = store
	rig.options.Signers = policyapi.WithCIKeys(store, policyapi.Signers(store))
	return rig
}

// @obligation AC-61
// TestAC61ADesiredStateSignedByAStoredCIKeyReachesStaging sends a desired state a CircleCI job signed with its stored
// key through the real road: the runner gets it as signed by CI while the policy lists the key; a staging under
// strict rules, a policy that no longer lists the key, or one listing it under another id refuses it before it runs.
func TestAC61ADesiredStateSignedByAStoredCIKeyReachesStaging(t *testing.T) {
	key := newCIKey(t)
	rig := ciKeyRig(t, ciKeyStore(t, chain.ScopeTest, key.identity))
	rig.put(t, staging, key.upload(t)).is(t, http.StatusCreated, "")
	runs := rig.runner.Runs()
	if len(runs) != 1 || runs[0].Signed.Kind != seams.SignerCI || !slices.Equal(runs[0].Signed.KeyIDs, []string{key.id}) {
		t.Fatalf("the runner got %+v, want one upload signed by the CI key", runs)
	}
	renamed := key.identity
	other := contract.Digest(chain.DigestOf([]byte("another key")))
	renamed.KeyID = &other
	for name, store := range map[string]keylessPolicies{
		"strict staging":         ciKeyStore(t, chain.ScopeStrict, key.identity),
		"a removed key":          ciKeyStore(t, chain.ScopeTest),
		"a key under another id": ciKeyStore(t, chain.ScopeTest, renamed),
	} {
		refused := ciKeyRig(t, store)
		got := refused.put(t, staging, key.upload(t))
		if got.code != chain.CodeDesiredOutsidePolicy || len(refused.runner.Runs()) != 0 {
			t.Fatalf("%s: got %d %q, want %s before anything runs", name, got.status, got.code,
				chain.CodeDesiredOutsidePolicy)
		}
	}
}

// fakeCIVerifier verifies a keyless bundle only under one pinned issuer and subject, giving the desired payload.
type fakeCIVerifier struct {
	pin     keyless.Identity
	issuer  string
	subject string
	payload []byte
}

func (f fakeCIVerifier) Verify([]byte, dsse.PayloadType) ([]byte, error) {
	if f.pin.Issuer != f.issuer || f.pin.SubjectURI != f.subject {
		return nil, dsse.Refuse(dsse.CodeIdentityMismatch)
	}
	return f.payload, nil
}

// @obligation AC-62
// TestAC62AKeylessCircleCIDesiredStateVerifiesUnderItsPin sends a keyless desired state through the real road with
// a pinned CircleCI identity: it verifies under the organisation's issuer and the subject Fulcio writes from the
// project and pipeline definition ids, and runs as signed by CI. A policy naming the wildcard issuer pins nothing.
func TestAC62AKeylessCircleCIDesiredStateVerifiesUnderItsPin(t *testing.T) {
	body := desiredUpload(t, desiredDoc(staging, 1))
	var upload map[string]any
	if err := json.Unmarshal(body, &upload); err != nil {
		t.Fatal(err)
	}
	envelope, _ := upload["desired"].(map[string]any)
	encoded, _ := envelope["payload"].(string)
	payload, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	subject := "https://circleci.com/api/v2/projects/" + circleProject + "/pipeline-definitions/" + circleDef
	verifier := func(pin keyless.Identity) gate.Keyless {
		return fakeCIVerifier{pin: pin, issuer: circleOrgIssuer, subject: subject, payload: payload}
	}
	upload["desired_bundle"] = base64.StdEncoding.EncodeToString([]byte(`{"bundle":"keyless"}`))
	body, _ = json.Marshal(upload)
	wildcard := circleIdentity("keyless")
	wildcard.Issuer = "https://oidc.circleci.com/org/*"
	for name, c := range map[string]struct {
		identity contract.TrustPolicyCIIdentitiesItem
		status   int
		code     string
	}{
		"the pinned organisation": {circleIdentity("keyless"), http.StatusCreated, ""},
		"a wildcard issuer":       {wildcard, http.StatusForbidden, CodeDesiredCIIdentityMissing},
	} {
		rig := newDesiredRig(t)
		rig.options.Policies, rig.options.Keyless = ciKeyStore(t, chain.ScopeTest, c.identity), verifier
		rig.put(t, staging, body).is(t, c.status, c.code)
		runs := rig.runner.Runs()
		if c.code == "" && (len(runs) != 1 || runs[0].Signed.Kind != seams.SignerCI ||
			!slices.Equal(runs[0].Signed.KeyIDs, []string{subject})) {
			t.Fatalf("%s: the runner got %+v, want one upload signed by the CircleCI identity", name, runs)
		}
	}
}
