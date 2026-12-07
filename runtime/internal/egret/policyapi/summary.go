package policyapi

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// Summary is the observed-state provider of the trust policy in force: its digest, sequence and counts. Before the
// first policy, or when the store cannot be read, it gives nil and observed state leaves the part out. It knows no
// people document, so its reach people count is 0; SummaryWith counts them.
func Summary(store chain.PolicyStore) func(context.Context) *egret.PolicySummary {
	return SummaryWith(store, nil)
}

// SummaryWith is Summary with the reach people counted from the people document each environment's reach names, as
// the people store holds it.
func SummaryWith(store chain.PolicyStore, people seams.PeopleStore) func(context.Context) *egret.PolicySummary {
	return func(ctx context.Context) *egret.PolicySummary {
		current, found, err := store.Current()
		if err != nil {
			slog.Warn("the policy summary could not read the policy store; check the state volume", "error", err)
			return nil
		}
		if !found {
			return nil
		}
		summary, err := summaryOf(ctx, current, people)
		if err != nil {
			slog.Warn("the policy in force does not read; send the trust policy again", "error", err)
			return nil
		}
		return summary
	}
}

// SummaryOf is one accepted policy as observed state reports it: integers alone, never a key, a person, an address,
// a domain or a host. People counts the distinct people holding a strict presence key and Environments the
// environments the policy names, even with no limits; each reach count adds up every environment's list, and with no
// people store the reach people count is 0. Person ids that differ only by case are one person.
func SummaryOf(signed chain.Signed) (*egret.PolicySummary, error) {
	return summaryOf(context.Background(), signed, nil)
}

func summaryOf(ctx context.Context, signed chain.Signed, people seams.PeopleStore) (*egret.PolicySummary, error) {
	trust, err := policyOf(signed.Payload)
	if err != nil {
		return nil, err
	}
	counts := countsOf(trust)
	for _, environment := range trust.Environments {
		counts.ReachPeople += policy.ReachPeopleOf(ctx, environment.Reach, people)
	}
	return &egret.PolicySummary{Digest: signed.Digest, Sequence: trust.Sequence, Counts: counts}, nil
}

func countsOf(trust contract.TrustPolicy) egret.PolicyCounts {
	counts := egret.PolicyCounts{
		Keys: len(trust.Keys), People: policy.StrictPeopleOf(trust), CIIdentities: len(trust.CIIdentities),
		Environments: len(trust.Environments),
	}
	for _, environment := range trust.Environments {
		counts.ReachDomains += len(environment.Reach.Domains)
		counts.ReachSystems += len(environment.Reach.Systems)
	}
	return counts
}

// Signers is the policy signer check of the runtime road (seams.PolicySigners): it verifies a DSSE bundle of a
// payload type under every key the trust policy in force lists, of either scope, and gives the key ids that verified,
// their distinct persons in key order, the signer kind and the policy. A key with presence makes it a person's; only
// silent keys make it the test key's. Before the first policy it is policy-unknown; no verified signature, or one by
// a listed key that does not verify, is signer-not-trusted. CI identities never sign here.
func Signers(store chain.PolicyStore) seams.PolicySigners {
	return func(_ context.Context, bundle []byte, pt dsse.PayloadType) (seams.SignedBy, error) {
		current, found, err := store.Current()
		if err != nil {
			return seams.SignedBy{}, fmt.Errorf("reading the policy in force: %w", err)
		}
		if !found {
			return seams.SignedBy{}, chain.Refuse(chain.CodePolicyUnknown)
		}
		trust, err := policyOf(current.Payload)
		if err != nil {
			return seams.SignedBy{}, err
		}
		keyIDs, err := verifiedUnder(trust, bundle, pt)
		if err != nil {
			return seams.SignedBy{}, err
		}
		return signedBy(current.Digest, trust, keyIDs), nil
	}
}

// signedBy is who signed under a policy: the key ids, their distinct persons in key order, and the person kind when
// any of the keys has presence, the test key's otherwise.
func signedBy(digest string, trust contract.TrustPolicy, keyIDs []string) seams.SignedBy {
	signed := seams.SignedBy{
		KeyIDs: keyIDs, Kind: seams.SignerTestKey, PolicyDigest: digest, PolicySequence: trust.Sequence, Policy: trust,
	}
	for _, key := range trust.Keys {
		if !slices.Contains(keyIDs, string(key.KeyID)) {
			continue
		}
		signed.Persons = appendNew(signed.Persons, []string{key.Person})
		if key.Presence {
			signed.Kind = seams.SignerPerson
		}
	}
	return signed
}

// verifiedUnder lists each distinct key id of the policy, of either scope, whose signature over a bundle of the
// payload type verified.
func verifiedUnder(trust contract.TrustPolicy, bundle []byte, pt dsse.PayloadType) ([]string, error) {
	var signers []string
	for _, scope := range []string{chain.ScopeStrict, chain.ScopeTest} {
		keys, err := chain.KeySetOf(trust, scope)
		if err != nil {
			return nil, chain.Refuse(CodeSignerNotTrusted)
		}
		_, verified, err := dsse.VerifyBundle(bundle, keys, string(pt))
		if err != nil && !isWrongKey(err) {
			return nil, chain.Refuse(CodeSignerNotTrusted)
		}
		signers = appendNew(signers, verified)
	}
	if len(signers) == 0 {
		return nil, chain.Refuse(CodeSignerNotTrusted)
	}
	return signers, nil
}
