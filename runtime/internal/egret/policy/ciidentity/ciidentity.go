// Package ciidentity holds the CI identities of a trust policy to their rules: test-scoped, and matched on the
// stable ids of their provider, exactly but for one trailing * on a branch or tag claim.
package ciidentity

import (
	"encoding/json"
	"errors"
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

// The keyless CI providers this table pins beside GitHub and GitLab, and the claims of their OIDC tokens it reads.
const (
	ProviderCircleCI  = "circleci"
	ProviderBuildkite = "buildkite"

	ClaimCircleCIProject            = "oidc.circleci.com/project-id"
	ClaimCircleCIPipelineDefinition = "oidc.circleci.com/pipeline-definition-id"
	ClaimCircleCICheckoutSource     = "oidc.circleci.com/checkout-source"
	ClaimCircleCICheckoutRef        = "oidc.circleci.com/checkout-ref"
	ClaimBuildkiteOrganization      = "organization_slug"
	ClaimBuildkitePipeline          = "pipeline_slug"
	ClaimBuildkiteBranch            = "build_branch"
)

// The issuers and the audience a keyless CircleCI or Buildkite token must carry. CircleCI gives each organisation its
// own issuer, so the pin names one organisation and never the shared or wildcard one. Fulcio takes these tokens only
// for the audience sigstore.
const (
	IssuerBuildkite        = "https://agent.buildkite.com"
	issuerCircleCIOrg      = "https://oidc.circleci.com/org/"
	AudienceSigstore       = "sigstore"
	claimAudience          = "aud"
	claimIssuer            = "iss"
	signingKeyless         = "keyless"
	circleCISubjectPrefix  = "https://circleci.com/api/v2/projects/"
	circleCISubjectMiddle  = "/pipeline-definitions/"
	buildkiteSubjectPrefix = "https://buildkite.com/"
)

// The reasons a keyless CircleCI or Buildkite identity gets no pin. None repeats a claim value.
var (
	ErrNotKeylessProvider = errors.New("the CI identity is not a keyless CircleCI or Buildkite identity")
	ErrIssuerUnknown      = errors.New("the CI issuer is not one CircleCI organisation's issuer or Buildkite's")
	ErrAudience           = errors.New("the CI token's audience is not sigstore alone")
	ErrClaims             = errors.New("the CI identity does not name every stable id exactly")
)

// Keyless is the keyless pin of a CircleCI or Buildkite identity: its exact issuer, the certificate subject Fulcio
// writes for it, and its stable id, which names the same identity across policies and tokens.
type Keyless struct {
	Provider string
	Issuer   string
	Subject  string
	StableID string
}

// KeylessOf is the keyless pin of a CircleCI or Buildkite identity that signs keylessly. CircleCI pins the issuer of
// one organisation and the subject Fulcio writes from the project and pipeline definition ids; Buildkite pins
// https://agent.buildkite.com and the subject Fulcio writes from the organisation and pipeline slugs. Every stable id
// must be one exact value, and an audience, when named, sigstore alone.
func KeylessOf(identity contract.TrustPolicyCIIdentitiesItem) (Keyless, error) {
	names, known := stableIDs(identity.Provider)
	if identity.Signing != signingKeyless || !known ||
		(identity.Provider != ProviderCircleCI && identity.Provider != ProviderBuildkite) {
		return Keyless{}, ErrNotKeylessProvider
	}
	org, ok := issuerOf(identity.Provider, identity.Issuer)
	if !ok {
		return Keyless{}, ErrIssuerUnknown
	}
	if raw, named := identity.Claims[claimAudience]; named && !sigstoreOnly(raw) {
		return Keyless{}, ErrAudience
	}
	values, ok := exactValues(identity.Claims, names)
	if !ok {
		return Keyless{}, ErrClaims
	}
	return pinOf(identity.Provider, identity.Issuer, org, values)
}

// exactValues reads the named claims, each one exact value.
func exactValues(claims map[string]json.RawMessage, names []string) (map[string]string, bool) {
	values := make(map[string]string, len(names))
	for _, name := range names {
		var value string
		if json.Unmarshal(claims[name], &value) != nil || !exactID(claims[name]) {
			return nil, false
		}
		values[name] = value
	}
	return values, true
}

// pinOf writes the pin from the checked stable ids: the subject Fulcio writes and the stable id.
func pinOf(provider, issuer, org string, values map[string]string) (Keyless, error) {
	if provider == ProviderBuildkite {
		organization, pipeline := values[ClaimBuildkiteOrganization], values[ClaimBuildkitePipeline]
		if !segment(organization) || !segment(pipeline) {
			return Keyless{}, ErrClaims
		}
		return Keyless{
			Provider: ProviderBuildkite, Issuer: IssuerBuildkite,
			Subject:  buildkiteSubjectPrefix + organization + "/" + pipeline,
			StableID: ProviderBuildkite + ":" + organization + "/" + pipeline + "@" + values[ClaimBuildkiteBranch],
		}, nil
	}
	project, definition := values[ClaimCircleCIProject], values[ClaimCircleCIPipelineDefinition]
	if !segment(project) || !segment(definition) {
		return Keyless{}, ErrClaims
	}
	return Keyless{
		Provider: ProviderCircleCI, Issuer: issuer,
		Subject: circleCISubjectPrefix + project + circleCISubjectMiddle + definition,
		StableID: ProviderCircleCI + ":" + org + "/" + project + "/" + definition + "@" +
			values[ClaimCircleCICheckoutSource] + "#" + values[ClaimCircleCICheckoutRef],
	}, nil
}

// FromToken reads the claims of a CircleCI or Buildkite OIDC token, as the CI job requested it for Sigstore, into the
// keyless CI identity a new policy registers and its pin. The issuer picks the provider: one CircleCI organisation's,
// or Buildkite's exactly. An unknown or wildcard issuer, another audience, or a stable id that is missing, empty or
// has a * is refused. The identity is test-scoped and carries the stable ids and the audience alone; the caller adds
// its label and when it was added.
func FromToken(token map[string]json.RawMessage) (contract.TrustPolicyCIIdentitiesItem, Keyless, error) {
	var issuer string
	if json.Unmarshal(token[claimIssuer], &issuer) != nil {
		return contract.TrustPolicyCIIdentitiesItem{}, Keyless{}, ErrIssuerUnknown
	}
	provider := ProviderCircleCI
	if issuer == IssuerBuildkite {
		provider = ProviderBuildkite
	}
	if _, ok := issuerOf(provider, issuer); !ok {
		return contract.TrustPolicyCIIdentitiesItem{}, Keyless{}, ErrIssuerUnknown
	}
	if !sigstoreOnly(token[claimAudience]) {
		return contract.TrustPolicyCIIdentitiesItem{}, Keyless{}, ErrAudience
	}
	names, _ := stableIDs(provider)
	claims := map[string]json.RawMessage{claimAudience: json.RawMessage(`"` + AudienceSigstore + `"`)}
	for _, name := range names {
		if raw, named := token[name]; named {
			claims[name] = raw
		}
	}
	identity := contract.TrustPolicyCIIdentitiesItem{
		Provider: provider, Issuer: issuer, Signing: signingKeyless, Claims: claims, Scope: []string{chain.ScopeTest},
	}
	pin, err := KeylessOf(identity)
	if err != nil {
		return contract.TrustPolicyCIIdentitiesItem{}, Keyless{}, err
	}
	return identity, pin, nil
}

// keylessPinned reports whether a keyless CircleCI or Buildkite identity names its issuer and audience exactly. Any
// other identity has nothing more to name here.
func keylessPinned(identity contract.TrustPolicyCIIdentitiesItem) bool {
	if identity.Signing != signingKeyless ||
		(identity.Provider != ProviderCircleCI && identity.Provider != ProviderBuildkite) {
		return true
	}
	_, err := KeylessOf(identity)
	return err == nil
}

// issuerOf checks the issuer of a provider and gives the CircleCI organisation it names: Buildkite's issuer exactly,
// or CircleCI's for one organisation, its id a lowercase UUID. No wildcard ever matches.
func issuerOf(provider, issuer string) (string, bool) {
	switch provider {
	case ProviderBuildkite:
		return "", issuer == IssuerBuildkite
	case ProviderCircleCI:
		org, found := strings.CutPrefix(issuer, issuerCircleCIOrg)
		return org, found && orgID(org)
	default:
		return "", false
	}
}

// orgID reports whether a CircleCI organisation id is a lowercase UUID, as CircleCI writes it in its issuer.
func orgID(org string) bool {
	const uuidLength = 36
	if len(org) != uuidLength {
		return false
	}
	for i, r := range org {
		switch i {
		case 8, 13, 18, 23: //nolint:mnd // the hyphens of a UUID
			if r != '-' {
				return false
			}
		default:
			if !strings.ContainsRune("0123456789abcdef", r) {
				return false
			}
		}
	}
	return true
}

// sigstoreOnly reports whether an audience claim, one value or a list, is sigstore and nothing else.
func sigstoreOnly(raw json.RawMessage) bool {
	values, ok := claimValues(raw)
	return ok && slices.Equal(values, []string{AudienceSigstore})
}

// segment reports whether a stable id can stand as one path segment of a certificate subject, so two identities
// never write the same subject.
func segment(value string) bool {
	return value != "" && !strings.ContainsAny(value, "/?#")
}

// minStableIDs is how many id claims a CI identity of a provider without a fixed list must name, a project and a
// pipeline id at least.
const minStableIDs = 2

// stableIDs are the claims each provider's CI identity must match exactly (rule 2): ids the git host gives out once,
// never a repository or owner name that can be renamed or taken over. CircleCI pins its project and pipeline
// definition, and the V3 token's checkout source and ref; its organisation is in its issuer. Buildkite's certificate
// names its organisation and pipeline by slug, so those are what it pins, with the branch (13.5).
func stableIDs(provider string) ([]string, bool) {
	ids := map[string][]string{
		"github":    {"repository_id", "repository_owner_id", "job_workflow_ref"},
		"gitlab":    {"project_id", "namespace_id", "ci_config_ref_uri"},
		"bitbucket": {"repositoryUuid", "workspaceUuid"},
		ProviderCircleCI: {
			ClaimCircleCIProject, ClaimCircleCIPipelineDefinition, ClaimCircleCICheckoutSource, ClaimCircleCICheckoutRef,
		},
		ProviderBuildkite: {ClaimBuildkiteOrganization, ClaimBuildkitePipeline, ClaimBuildkiteBranch},
	}
	names, ok := ids[provider]
	return names, ok
}

// branchClaims are the branch and tag claims, the only ones that may end in one * for a prefix match (rule 18).
func branchClaims() []string {
	return []string{"ref", "branchName", "build_branch", "oidc.circleci.com/vcs-ref"}
}

// Check refuses a policy with a CI identity that is not test-scoped, with policy-ci-not-staging, or one not matched
// exactly on the stable ids of its provider, with policy-ci-name-only. A keyless CircleCI or Buildkite identity must
// also name its provider's issuer exactly and, when it names an audience, sigstore alone.
func Check(policy contract.TrustPolicy) error {
	for _, identity := range policy.CIIdentities {
		if !slices.Equal(identity.Scope, []string{chain.ScopeTest}) {
			return chain.Refuse(CodeNotStaging)
		}
		if !matchedOnIDs(identity) || !exactClaims(identity.Claims) || !keylessPinned(identity) {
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
