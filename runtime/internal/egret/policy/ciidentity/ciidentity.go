// Package ciidentity holds the CI identities of a trust policy to their rules: test-scoped, and matched on the
// stable ids of their provider, exactly but for one trailing * on a branch or tag claim.
package ciidentity

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The C10 chain codes of the CI identity rules.
const (
	CodeNameOnly   = "policy-ci-name-only"
	CodeNotStaging = "policy-ci-not-staging"
)

// minStableIDs is how many id claims a CI identity of a provider without a fixed list must name, a project and a
// pipeline id at least.
const minStableIDs = 2

// stableIDs are the claims each provider's CI identity must match exactly (rule 2): ids the git host gives out once,
// never a repository or owner name that can be renamed or taken over.
func stableIDs(provider string) ([]string, bool) {
	ids := map[string][]string{
		"github":    {"repository_id", "repository_owner_id", "job_workflow_ref"},
		"gitlab":    {"project_id", "namespace_id", "ci_config_ref_uri"},
		"bitbucket": {"repositoryUuid", "workspaceUuid"},
		"circleci": {
			"oidc.circleci.com/org-id", "oidc.circleci.com/project-id", "oidc.circleci.com/pipeline-definition-id",
		},
		"buildkite": {"organization_id", "pipeline_id"},
	}
	names, ok := ids[provider]
	return names, ok
}

// branchClaims are the branch and tag claims, the only ones that may end in one * for a prefix match (rule 18).
func branchClaims() []string {
	return []string{"ref", "branchName", "build_branch", "oidc.circleci.com/vcs-ref"}
}

// Check refuses a policy with a CI identity that is not test-scoped, with policy-ci-not-staging, or one not matched
// exactly on the stable ids of its provider, with policy-ci-name-only.
func Check(policy contract.TrustPolicy) error {
	for _, identity := range policy.CIIdentities {
		if !slices.Equal(identity.Scope, []string{chain.ScopeTest}) {
			return chain.Refuse(CodeNotStaging)
		}
		if !matchedOnIDs(identity) || !exactClaims(identity.Claims) {
			return chain.Refuse(CodeNameOnly)
		}
	}
	return nil
}

// matchedOnIDs reports whether a CI identity names every stable id its provider needs, each a single exact value. A
// provider without a fixed list names at least two claims ending in id.
func matchedOnIDs(identity contract.TrustPolicyCIIdentitiesItem) bool {
	names, known := stableIDs(identity.Provider)
	if known {
		return !slices.ContainsFunc(names, func(name string) bool { return !exactID(identity.Claims[name]) })
	}
	ids := 0
	for name, value := range identity.Claims {
		if strings.HasSuffix(strings.ToLower(name), "id") && exactID(value) {
			ids++
		}
	}
	return ids >= minStableIDs
}

func exactID(raw json.RawMessage) bool {
	var value string
	return json.Unmarshal(raw, &value) == nil && value != "" && !strings.Contains(value, "*")
}

// exactClaims reports whether every claim matches exactly, but for branch and tag claims ending in one *.
func exactClaims(claims map[string]json.RawMessage) bool {
	for name, raw := range claims {
		values, ok := claimValues(raw)
		if !ok || slices.ContainsFunc(values, func(value string) bool { return !exactValue(name, value) }) {
			return false
		}
	}
	return true
}

func exactValue(name, value string) bool {
	switch strings.Count(value, "*") {
	case 0:
		return true
	case 1:
		return strings.HasSuffix(value, "*") && slices.Contains(branchClaims(), name)
	default:
		return false
	}
}

func claimValues(raw json.RawMessage) ([]string, bool) {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return []string{one}, true
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil {
		return many, true
	}
	return nil, false
}
