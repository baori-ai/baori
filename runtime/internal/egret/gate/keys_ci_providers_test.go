package gate

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy/ciidentity"
)

// The fixture CircleCI organisation, project and pipeline definition, as a CircleCI V3 token names them.
const (
	circleOrg        = "0b8f2d6a-1c3e-4f5a-9b7c-2d4e6f8a0b1c"
	circleProject    = "6c1a2b3d-4e5f-4a7b-8c9d-0e1f2a3b4c5d"
	circleDefinition = "9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a"
	circleIssuer     = "https://oidc.circleci.com/org/" + circleOrg
	circleSubject    = "https://circleci.com/api/v2/projects/" + circleProject + "/pipeline-definitions/" +
		circleDefinition
)

// circleCIClaims are the stable ids of the fixture CircleCI V3 token, with the audience sigstore.
func circleCIClaims() map[string]string {
	return map[string]string{
		ciidentity.ClaimCircleCIProject: circleProject, ciidentity.ClaimCircleCIPipelineDefinition: circleDefinition,
		ciidentity.ClaimCircleCICheckoutSource: "github.com/acme/shop",
		ciidentity.ClaimCircleCICheckoutRef:    "refs/heads/main",
		"aud":                                  ciidentity.AudienceSigstore,
	}
}

// buildkiteClaims are the stable ids of the fixture Buildkite token, with the audience sigstore.
func buildkiteClaims() map[string]string {
	return map[string]string{
		ciidentity.ClaimBuildkiteOrganization: "acme", ciidentity.ClaimBuildkitePipeline: "refund-helper",
		ciidentity.ClaimBuildkiteBranch: "main", "aud": ciidentity.AudienceSigstore,
	}
}

// providerCI is a keyless CI identity of a provider with its issuer and claims.
func providerCI(provider, issuer string, claims map[string]string) contract.TrustPolicyCIIdentitiesItem {
	identity := keylessCI(provider, claims)
	identity.Issuer = issuer
	return identity
}

// @obligation AC-62
// TestAC62CircleCIAndBuildkiteKeylessIdentitiesArePinnedExactly proves the gate pins a keyless CircleCI identity on
// the issuer of its one organisation and the subject Fulcio writes from its project and pipeline definition ids, and a
// Buildkite identity on https://agent.buildkite.com and the subject of its organisation and pipeline. An unknown,
// shared or wildcard issuer, another audience, or a stable id with a * gives no pin.
func TestAC62CircleCIAndBuildkiteKeylessIdentitiesArePinnedExactly(t *testing.T) {
	circle, ok := identityOf(providerCI(ciidentity.ProviderCircleCI, circleIssuer, circleCIClaims()))
	want := keyless.Identity{
		Issuer: circleIssuer, SubjectURI: circleSubject, Claims: map[string]string{oidBuildSignerURI: circleSubject},
		SubjectPinsIDs: true,
	}
	if !ok || !reflect.DeepEqual(circle, want) {
		t.Fatalf("got %+v %v, want the CircleCI pin %+v", circle, ok, want)
	}
	buildkite, ok := KeylessIdentityOf(providerCI(ciidentity.ProviderBuildkite, ciidentity.IssuerBuildkite,
		buildkiteClaims()))
	want = keyless.Identity{
		Issuer: ciidentity.IssuerBuildkite, SubjectURI: "https://buildkite.com/acme/refund-helper",
		Claims: map[string]string{}, SubjectPinsIDs: true,
	}
	if !ok || !reflect.DeepEqual(buildkite, want) {
		t.Fatalf("got %+v %v, want the Buildkite pin %+v", buildkite, ok, want)
	}
	otherAudience, starredRef := circleCIClaims(), buildkiteClaims()
	otherAudience["aud"] = circleOrg
	starredRef[ciidentity.ClaimBuildkiteBranch] = "release/*"
	noPin := map[string]contract.TrustPolicyCIIdentitiesItem{
		"a wildcard CircleCI issuer": providerCI(ciidentity.ProviderCircleCI, "https://oidc.circleci.com/org/*",
			circleCIClaims()),
		"the shared CircleCI issuer": providerCI(ciidentity.ProviderCircleCI, "https://oidc.circleci.com",
			circleCIClaims()),
		"an unknown Buildkite issuer": providerCI(ciidentity.ProviderBuildkite, "https://agent.buildkite.example",
			buildkiteClaims()),
		"another audience":     providerCI(ciidentity.ProviderCircleCI, circleIssuer, otherAudience),
		"a starred branch":     providerCI(ciidentity.ProviderBuildkite, ciidentity.IssuerBuildkite, starredRef),
		"a CircleCI key":       {Provider: ciidentity.ProviderCircleCI, Issuer: circleIssuer, Signing: signingKey},
		"Buildkite by its ids": keylessCI(ciidentity.ProviderBuildkite, map[string]string{"organization_id": "1"}),
	}
	for name, identity := range noPin {
		if _, ok := identityOf(identity); ok {
			t.Fatalf("%s: got a keyless pin", name)
		}
	}
}

// @obligation AC-62
// TestAC62OnlyCircleCIAndBuildkitePinsLetTheSubjectStandInForIds proves the gate sets SubjectPinsIDs on CircleCI and
// Buildkite pins only: a GitLab pin still names 1.15 and 1.17.
func TestAC62OnlyCircleCIAndBuildkitePinsLetTheSubjectStandInForIds(t *testing.T) {
	gitlab, ok := identityOf(keylessCI("gitlab", map[string]string{
		"project_id": "1", "namespace_id": "2", "ci_config_ref_uri": "gitlab.com/acme/shop//.gitlab-ci.yml@refs/heads/main",
	}))
	if !ok || gitlab.SubjectPinsIDs {
		t.Fatalf("AC-62: got %+v %v, want a GitLab pin that still names 1.15 and 1.17", gitlab, ok)
	}
}

// @obligation AC-62
// TestAC62AKeylessCircleCIReleaseReachesStagingUnderItsPin proves a release signed keylessly by a pinned CircleCI
// identity reaches staging under releases_from ci, verified against exactly the CircleCI pin.
func TestAC62AKeylessCircleCIReleaseReachesStagingUnderItsPin(t *testing.T) {
	identity := providerCI(ciidentity.ProviderCircleCI, circleIssuer, circleCIClaims())
	w := newWorld(t, staging, func(p *contract.TrustPolicy) {
		p.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{identity}
		p.ReleasesFrom = roadCI
	})
	var pins []keyless.Identity
	w.gate.opts.Keyless = func(id keyless.Identity) Keyless {
		pins = append(pins, id)
		return pinnedKeyless{ok: id.Issuer == circleIssuer && id.SubjectURI == circleSubject}
	}
	wantCode(t, "a keyless CircleCI release", w.admit(w.release(rel{}), imageA, nil, w.ring.outside), admitted)
	if len(pins) == 0 || pins[0].Issuer != circleIssuer {
		t.Fatalf("pinned %+v, want the CircleCI organisation's issuer", pins)
	}
}

// storedCircleCI turns the policy's stored-key CI identity into a CircleCI one, matched on its stable ids.
func storedCircleCI(p *contract.TrustPolicy) {
	identity := &p.CIIdentities[0]
	identity.Provider, identity.Issuer = ciidentity.ProviderCircleCI, circleIssuer
	identity.Claims = map[string]json.RawMessage{}
	for name, value := range circleCIClaims() {
		identity.Claims[name], _ = json.Marshal(value)
	}
	p.ReleasesFrom = roadCI
}

// @obligation AC-61
// TestAC61AStoredCIKeyReleasesToStagingOnlyWhileListed proves a release signed by a CircleCI stored key the trust
// policy lists by the digest of its public key reaches staging, never a strict environment or production without a
// person, and that a later policy without the key revokes it.
func TestAC61AStoredCIKeyReleasesToStagingOnlyWhileListed(t *testing.T) {
	stage := newWorld(t, staging, storedCircleCI)
	wantCode(t, "a stored CI key in staging", stage.admit(stage.release(rel{}), imageA, nil, stage.ring.ci), admitted)
	strict := newWorld(t, bankSandbox, storedCircleCI)
	wantCode(t, "a stored CI key in a strict environment", strict.admit(strict.release(rel{}), imageA, nil,
		strict.ring.ci), CodeTestKeyScope)
	prod := newWorld(t, Production, storedCircleCI)
	wantCode(t, "a stored CI key in production", prod.admit(prod.release(rel{}), imageA, nil, prod.ring.ci),
		CodeNoCosignature)
	renamed := newWorld(t, staging, func(p *contract.TrustPolicy) {
		storedCircleCI(p)
		other := contract.Digest(chain.DigestOf([]byte("another key")))
		p.CIIdentities[0].KeyID = &other
	})
	wantCode(t, "a stored CI key under another id", renamed.admit(renamed.release(rel{}), imageA, nil,
		renamed.ring.ci), CodeOutsidePolicy)
	revoked := newWorld(t, staging, storedCircleCI)
	named := revoked.currentDigest()
	later := revoked.policy
	later.Sequence, later.CIIdentities = 2, []contract.TrustPolicyCIIdentitiesItem{}
	revoked.store.history = append(revoked.store.history, signedPolicy(t, later))
	wantCode(t, "a stored CI key the policy removed", revoked.admit(revoked.release(rel{policy: named}), imageA, nil,
		revoked.ring.ci), CodeOutsidePolicy)
	if set, err := CIKeySetOf(later); err != nil || set == nil {
		t.Fatalf("got %v, want an empty CI key set for a policy without CI keys", err)
	}
}
