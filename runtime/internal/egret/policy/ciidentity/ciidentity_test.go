package ciidentity

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// identityOf is a test-scoped CI identity of a provider with the claims given.
func identityOf(provider string, claims map[string]string) contract.TrustPolicyCIIdentitiesItem {
	raw := map[string]json.RawMessage{}
	for name, value := range claims {
		quoted, _ := json.Marshal(value)
		raw[name] = quoted
	}
	return contract.TrustPolicyCIIdentitiesItem{Provider: provider, Claims: raw, Scope: []string{chain.ScopeTest}}
}

// gitHubClaims are the stable ids of a GitHub workflow with the branch claim given.
func gitHubClaims(ref string) map[string]string {
	return map[string]string{
		"repository_id": "1", "repository_owner_id": "2", "job_workflow_ref": "acme/shop/release.yml@refs/heads/main",
		"ref": ref,
	}
}

// codeOf is the refusal code of an error, empty for none.
func codeOf(err error) string {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	return ""
}

// @obligation AC-2
// TestCIIdentitiesAreTestScopedAndMatchedOnStableIDs proves a CI identity is kept only test-scoped and matched
// exactly on its provider's stable ids, with one trailing * on a branch claim alone, and that a provider without a
// fixed list names at least two id claims.
func TestCIIdentitiesAreTestScopedAndMatchedOnStableIDs(t *testing.T) {
	strict := identityOf("github", gitHubClaims("refs/heads/main"))
	strict.Scope = []string{chain.ScopeStrict}
	cases := map[string]struct {
		identity contract.TrustPolicyCIIdentitiesItem
		code     string
	}{
		"github by ids":          {identity: identityOf("github", gitHubClaims("refs/heads/main"))},
		"a branch prefix":        {identity: identityOf("github", gitHubClaims("refs/heads/release/*"))},
		"a strict identity":      {identity: strict, code: CodeNotStaging},
		"a star inside a branch": {identity: identityOf("github", gitHubClaims("refs/*/main")), code: CodeNameOnly},
		"two stars on a branch":  {identity: identityOf("github", gitHubClaims("refs/heads/**")), code: CodeNameOnly},
		"a star on a stable id": {identity: identityOf("github", map[string]string{
			"repository_id": "1*", "repository_owner_id": "2", "job_workflow_ref": "w",
		}), code: CodeNameOnly},
		"bitbucket by names": {identity: identityOf("bitbucket", map[string]string{
			"repository": "acme/shop", "branchName": "main",
		}), code: CodeNameOnly},
		"another provider by ids": {identity: identityOf("azure-devops", map[string]string{
			"project_id": "1", "pipeline_id": "2",
		})},
		"another provider by names": {identity: identityOf("other", map[string]string{
			"project": "shop", "pipeline_id": "2",
		}), code: CodeNameOnly},
	}
	for name, one := range cases {
		err := Check(contract.TrustPolicy{CIIdentities: []contract.TrustPolicyCIIdentitiesItem{one.identity}})
		if got := codeOf(err); got != one.code || (one.code == "" && err != nil) {
			t.Fatalf("%s: got %v, want %q", name, err, one.code)
		}
	}
}

// TestClaimsOfAnyShapeAreRead reads a claim listing several values and refuses one that is neither a string nor a
// list of strings.
func TestClaimsOfAnyShapeAreRead(t *testing.T) {
	identity := identityOf("github", gitHubClaims("refs/heads/main"))
	identity.Claims["event_name"] = json.RawMessage(`["push","workflow_dispatch"]`)
	if !exactClaims(identity.Claims) {
		t.Fatal("got a list of exact values refused")
	}
	identity.Claims["event_name"] = json.RawMessage(`{"push":true}`)
	if exactClaims(identity.Claims) {
		t.Fatal("got a claim of another shape kept")
	}
}
