package policyapi

import (
	"context"
	"log/slog"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// Summary is the observed-state provider of the trust policy in force: its digest, sequence and counts. Before the
// first policy, or when the store cannot be read, it gives nil and observed state leaves the part out.
func Summary(store chain.PolicyStore) func(context.Context) *egret.PolicySummary {
	return func(context.Context) *egret.PolicySummary {
		current, found, err := store.Current()
		if err != nil {
			slog.Warn("the policy summary could not read the policy store; check the state volume", "error", err)
			return nil
		}
		if !found {
			return nil
		}
		summary, err := SummaryOf(current)
		if err != nil {
			slog.Warn("the policy in force does not read; send the trust policy again", "error", err)
			return nil
		}
		return summary
	}
}

// SummaryOf is one accepted policy as observed state reports it: integers alone, never a key, a person, an address,
// a domain or a host. People counts the distinct people holding keys; each reach count adds up every environment's
// list. Person ids that differ only by case are one person.
func SummaryOf(signed chain.Signed) (*egret.PolicySummary, error) {
	policy, err := policyOf(signed.Payload)
	if err != nil {
		return nil, err
	}
	return &egret.PolicySummary{Digest: signed.Digest, Sequence: policy.Sequence, Counts: countsOf(policy)}, nil
}

func countsOf(policy contract.TrustPolicy) egret.PolicyCounts {
	people := map[string]bool{}
	for _, key := range policy.Keys {
		people[strings.ToUpper(string(key.Person))] = true
	}
	counts := egret.PolicyCounts{Keys: len(policy.Keys), People: len(people), CIIdentities: len(policy.CIIdentities)}
	for _, environment := range policy.Environments {
		counts.ReachPeople += len(environment.Reach.People)
		counts.ReachDomains += len(environment.Reach.Domains)
		counts.ReachSystems += len(environment.Reach.Systems)
	}
	return counts
}
