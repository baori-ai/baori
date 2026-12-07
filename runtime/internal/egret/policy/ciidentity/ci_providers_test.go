package ciidentity

import (
	"encoding/json"
	"errors"
	"maps"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// The fixture CircleCI organisation, project and pipeline definition of a V3 token.
const (
	fixtureOrg        = "0b8f2d6a-1c3e-4f5a-9b7c-2d4e6f8a0b1c"
	fixtureProject    = "6c1a2b3d-4e5f-4a7b-8c9d-0e1f2a3b4c5d"
	fixtureDefinition = "9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a"
	fixtureIssuer     = "https://oidc.circleci.com/org/" + fixtureOrg
)

// circleCIToken is the claims of a fixture CircleCI V3 token requested with the audience sigstore.
func circleCIToken() map[string]any {
	return map[string]any{
		claimIssuer: fixtureIssuer, claimAudience: AudienceSigstore,
		"sub":                "org/" + fixtureOrg + "/project/" + fixtureProject + "/user/u",
		ClaimCircleCIProject: fixtureProject, ClaimCircleCIPipelineDefinition: fixtureDefinition,
		ClaimCircleCICheckoutSource: "github.com/acme/shop", ClaimCircleCICheckoutRef: "refs/heads/main",
		"oidc.circleci.com/context-ids": []string{"c1"},
	}
}

// buildkiteToken is the claims of a fixture Buildkite token requested with the audience sigstore.
func buildkiteToken() map[string]any {
	return map[string]any{
		claimIssuer: IssuerBuildkite, claimAudience: AudienceSigstore, ClaimBuildkiteOrganization: "acme",
		ClaimBuildkitePipeline: "refund-helper", ClaimBuildkiteBranch: "main", "build_commit": "54f0a084",
		"job_id": "j1", "agent_id": "a1",
	}
}

// tokenOf encodes token claims as an OIDC token's claim set reads, with an edit made to them.
func tokenOf(t *testing.T, claims map[string]any, edit func(map[string]any)) map[string]json.RawMessage {
	t.Helper()
	edited := maps.Clone(claims)
	edit(edited)
	out := map[string]json.RawMessage{}
	for name, value := range edited {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = raw
	}
	return out
}

func unchanged(map[string]any) {}

// @obligation AC-62
// TestAC62CircleCIAndBuildkiteTokensGetAStableID reads fixture CircleCI V3 and Buildkite tokens with the audience
// sigstore: each gets a stable id and the keyless identity a policy registers, which passes the policy rules and pins
// the subject Fulcio writes.
func TestAC62CircleCIAndBuildkiteTokensGetAStableID(t *testing.T) {
	cases := map[string]struct {
		token          map[string]any
		stableID, subj string
	}{
		"circleci": {
			circleCIToken(),
			"circleci:" + fixtureOrg + "/" + fixtureProject + "/" + fixtureDefinition +
				"@github.com/acme/shop#refs/heads/main",
			"https://circleci.com/api/v2/projects/" + fixtureProject + "/pipeline-definitions/" + fixtureDefinition,
		},
		"buildkite": {
			buildkiteToken(), "buildkite:acme/refund-helper@main", "https://buildkite.com/acme/refund-helper",
		},
	}
	for name, c := range cases {
		identity, pin, err := FromToken(tokenOf(t, c.token, unchanged))
		if err != nil || pin.StableID != c.stableID || pin.Subject != c.subj || identity.Provider != name {
			t.Fatalf("%s: got %+v %+v %v, want stable id %q", name, identity, pin, err, c.stableID)
		}
		if err := Check(contract.TrustPolicy{CIIdentities: []contract.TrustPolicyCIIdentitiesItem{identity}}); err != nil {
			t.Fatalf("%s: the registered identity breaks the policy rules: %v", name, err)
		}
		if again, err := KeylessOf(identity); err != nil || again != pin {
			t.Fatalf("%s: the registered identity pins %+v %v, want %+v", name, again, err, pin)
		}
	}
}

// @obligation AC-62
// TestAC62AnUnknownOrWildcardIssuerOrAnotherAudienceIsRefused refuses a token whose issuer is unknown, shared or a
// wildcard, whose audience is not sigstore alone, or whose stable id is missing or has a *.
func TestAC62AnUnknownOrWildcardIssuerOrAnotherAudienceIsRefused(t *testing.T) {
	set := func(name string, value any) func(map[string]any) {
		return func(claims map[string]any) { claims[name] = value }
	}
	drop := func(name string) func(map[string]any) {
		return func(claims map[string]any) { delete(claims, name) }
	}
	cases := []struct {
		name  string
		token map[string]any
		edit  func(map[string]any)
		want  error
	}{
		{"a wildcard CircleCI issuer", circleCIToken(), set(claimIssuer, issuerCircleCIOrg+"*"), ErrIssuerUnknown},
		{"the shared CircleCI issuer", circleCIToken(), set(claimIssuer, "https://oidc.circleci.com"), ErrIssuerUnknown},
		{
			"an upper-case organisation", circleCIToken(),
			set(claimIssuer, issuerCircleCIOrg+"0B8F2D6A-1C3E-4F5A-9B7C-2D4E6F8A0B1C"), ErrIssuerUnknown,
		},
		{"an unknown issuer", buildkiteToken(), set(claimIssuer, "https://agent.buildkite.example"), ErrIssuerUnknown},
		{"no issuer", buildkiteToken(), drop(claimIssuer), ErrIssuerUnknown},
		{"the organisation audience", circleCIToken(), set(claimAudience, fixtureOrg), ErrAudience},
		{"two audiences", buildkiteToken(), set(claimAudience, []string{AudienceSigstore, "baori"}), ErrAudience},
		{"no audience", buildkiteToken(), drop(claimAudience), ErrAudience},
		{"a V2 token", circleCIToken(), drop(ClaimCircleCICheckoutRef), ErrClaims},
		{"a starred branch", buildkiteToken(), set(ClaimBuildkiteBranch, "release/*"), ErrClaims},
		{"a slug with a slash", buildkiteToken(), set(ClaimBuildkitePipeline, "a/b"), ErrClaims},
	}
	for _, c := range cases {
		if _, _, err := FromToken(tokenOf(t, c.token, c.edit)); !errors.Is(err, c.want) {
			t.Fatalf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
}

// @obligation AC-62
// TestAC62APolicyNamesAKeylessCIIssuerExactly refuses, with policy-ci-name-only, a keyless CircleCI or Buildkite
// identity whose issuer is a wildcard or whose audience is not sigstore, and keeps a CircleCI identity that signs with
// a stored key matched on the same stable ids.
func TestAC62APolicyNamesAKeylessCIIssuerExactly(t *testing.T) {
	identity, _, err := FromToken(tokenOf(t, circleCIToken(), unchanged))
	if err != nil {
		t.Fatal(err)
	}
	wildcard := identity
	wildcard.Issuer = "https://oidc.circleci.com/org/*"
	audience := identity
	audience.Claims = maps.Clone(identity.Claims)
	audience.Claims[claimAudience] = json.RawMessage(`"` + fixtureOrg + `"`)
	stored := wildcard
	stored.Signing = "key"
	for name, one := range map[string]struct {
		identity contract.TrustPolicyCIIdentitiesItem
		code     string
	}{
		"a wildcard issuer": {wildcard, CodeNameOnly}, "another audience": {audience, CodeNameOnly},
		"a stored key": {stored, ""},
	} {
		err := Check(contract.TrustPolicy{CIIdentities: []contract.TrustPolicyCIIdentitiesItem{one.identity}})
		if got := codeOf(err); got != one.code {
			t.Fatalf("%s: got %v, want %q", name, err, one.code)
		}
	}
}
