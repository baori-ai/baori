package policy

import (
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

func ciOf(provider string, claims map[string]string) contract.TrustPolicyCIIdentitiesItem {
	identity := gitHub(claims)
	identity.Provider = provider
	return identity
}

func withCI(identities ...contract.TrustPolicyCIIdentitiesItem) func(*contract.TrustPolicy) {
	return func(p *contract.TrustPolicy) {
		p.CIIdentities = append([]contract.TrustPolicyCIIdentitiesItem{}, identities...)
	}
}

const branchMain = "main"

func githubClaims(ref string) map[string]string {
	return map[string]string{
		claimRepository: "1", claimOwner: "2", claimWorkflow: "acme/shop/release.yml@refs/heads/main",
		claimRef: ref,
	}
}

// TestShapeRules holds a policy to the rules any policy keeps: people bound, strict keys with presence, enough
// presence keys, CI identities test-scoped and matched on stable ids with one trailing * on branch claims only, and no
// public webmail domain.
//
// @obligation AC-2
func TestShapeRules(t *testing.T) {
	ring := newRing(t)
	for _, one := range append(keyShapeCases(), ciShapeCases()...) {
		t.Run(one.name, func(t *testing.T) {
			policy := basePolicy(ring)
			policy.Keys = entries(ring.a, ring.b, ring.test)
			policy.Environments = cloneEnvironments(policy.Environments)
			one.change(&policy)
			err := Check(policy)
			if one.code == "" && err != nil {
				t.Fatalf("got %v, want the policy kept", err)
			}
			if one.code != "" {
				refusedWith(t, err, one.code)
			}
		})
	}
}

type shapeCase struct {
	name   string
	change func(*contract.TrustPolicy)
	code   string
}

func keyShapeCases() []shapeCase {
	return []shapeCase{
		{name: "the base policy", change: func(*contract.TrustPolicy) {}},
		{name: "a key bound to an email", code: codePersonUnbound, change: func(p *contract.TrustPolicy) {
			p.Keys[0].Person = "someone@acme-shop.com"
		}},
		{name: "a key listed twice", code: codePersonUnbound, change: func(p *contract.TrustPolicy) {
			p.Keys = append(p.Keys, p.Keys[0])
		}},
		{name: "a strict key without presence", code: codeStrictWithoutPresence, change: func(p *contract.TrustPolicy) {
			p.Keys[2].Scope = []string{chain.ScopeStrict}
		}},
		{name: "more signatures than presence keys", code: codePresenceKeysShort, change: func(p *contract.TrustPolicy) {
			p.SignersRequired = 3
		}},
		{name: "a webmail domain", code: codeWebmailDomain, change: func(p *contract.TrustPolicy) {
			staging := p.Environments["staging"]
			staging.Reach.Domains = []string{"acme-shop.com", "Gmail.com"}
			p.Environments["staging"] = staging
		}},
		{name: "a webmail address", change: withPeople("qa.lead@gmail.com")},
	}
}

func ciShapeCases() []shapeCase {
	return []shapeCase{
		{name: "a strict CI identity", code: codeCINotStaging, change: func(p *contract.TrustPolicy) {
			identity := gitHub(githubClaims(mainRef))
			identity.Scope = []string{chain.ScopeStrict}
			p.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{identity}
		}},
		{name: "a branch prefix", change: withCI(gitHub(githubClaims("refs/heads/release/*")))},
		{name: "a star inside a branch", code: codeCINameOnly, change: withCI(gitHub(githubClaims("refs/*/main")))},
		{name: "two stars on a branch", code: codeCINameOnly, change: withCI(gitHub(githubClaims("refs/heads/**")))},
		{name: "a star on a stable id", code: codeCINameOnly, change: withCI(gitHub(map[string]string{
			claimRepository: "1*", claimOwner: "2", claimWorkflow: "w", claimRef: mainRef,
		}))},
		{name: "a star on another claim", code: codeCINameOnly, change: withCI(gitHub(map[string]string{
			claimRepository: "1", claimOwner: "2", claimWorkflow: "w", "event_name": "pu*",
		}))},
		{name: "gitlab by ids", change: withCI(ciOf("gitlab", map[string]string{
			"project_id": "1", "namespace_id": "2", "ci_config_ref_uri": "gitlab.com/a/b//.gitlab-ci.yml@refs/heads/main",
		}))},
		{name: "bitbucket by names", code: codeCINameOnly, change: withCI(ciOf("bitbucket", map[string]string{
			"repository": "acme/shop", "workspace": "acme", "branchName": branchMain,
		}))},
		{name: "another provider by ids", change: withCI(ciOf("azure-devops", map[string]string{
			"project_id": "1", "pipeline_id": "2", "branch": branchMain,
		}))},
		{name: "another provider by names", code: codeCINameOnly, change: withCI(ciOf("other", map[string]string{
			"project": "shop", "pipeline_id": "2", "branch": branchMain,
		}))},
	}
}

// TestClaimsOfAnyShapeAreRead reads a claim listing several values and refuses one that is neither a string nor a
// list of strings.
func TestClaimsOfAnyShapeAreRead(t *testing.T) {
	identity := gitHub(githubClaims(mainRef))
	identity.Claims["event_name"] = json.RawMessage(`["push","workflow_dispatch"]`)
	if !exactClaims(identity.Claims) {
		t.Fatal("got a list of exact values refused")
	}
	identity.Claims["event_name"] = json.RawMessage(`{"push":true}`)
	if exactClaims(identity.Claims) {
		t.Fatal("got a claim of another shape kept")
	}
}
