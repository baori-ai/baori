package policy

import (
	"context"
	"log/slog"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// SummaryOf is the observed summary of one accepted policy: its digest, its sequence and how many keys, people, CI
// identities and reach entries of each kind it holds. It carries numbers alone, never a key, a person, an address, a
// domain or a host.
func SummaryOf(signed chain.Signed) (*egret.PolicySummary, error) {
	var policy contract.TrustPolicy
	if err := jsonPolicy(signed.Payload, &policy); err != nil {
		return nil, err
	}
	counts := egret.PolicyCounts{
		Keys: len(policy.Keys), People: len(peopleOf(policy.Keys)), CIIdentities: len(policy.CIIdentities),
	}
	for _, environment := range policy.Environments {
		reach := environment.Reach
		counts.ReachPeople += len(reach.People)
		counts.ReachDomains += len(reach.Domains)
		counts.ReachSystems += len(reach.Systems)
	}
	return &egret.PolicySummary{Digest: signed.Digest, Sequence: policy.Sequence, Counts: counts}, nil
}

// Summary is the observed summary of the policy in force, as observe.Observer.Policy asks for it; nil leaves the part
// out before the first policy. A store that does not read is logged by its error alone and also leaves it out.
func (s *Store) Summary(ctx context.Context) *egret.PolicySummary {
	current, ok, err := s.Current()
	if err == nil && ok {
		summary, err := SummaryOf(current)
		if err == nil {
			return summary
		}
		slog.WarnContext(ctx, "the trust policy in force does not read for observed state", "error", err)
		return nil
	}
	if err != nil {
		slog.WarnContext(ctx, "the policy store does not read for observed state", "error", err)
	}
	return nil
}
