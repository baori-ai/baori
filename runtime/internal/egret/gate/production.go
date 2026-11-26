package gate

import (
	"errors"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// productionInput is what production admission reads: the release, its policies, the approval statement's bundle
// and the ledger.
type productionInput struct {
	rel      releaseDoc
	pols     policies
	approval []byte
	rec      record
}

// production admits a release to production (C10 rules 6, 9, 14, 15 and 17): no break glass hold in force; at least
// min_presence_keys strict presence keys in the current policy; the staging release verified under the policy it
// names through an allowed road; a co-signature by a strict presence key of the current policy other than the
// staging signer; an approval statement that passes approve; and the two-person rule when the policy sets it. It
// gives the train once the release runs.
func (g *Gate) production(in productionInput) (approval, error) {
	if g.opts.Hold != nil {
		if err := g.opts.Hold(); err != nil {
			return approval{}, err
		}
	}
	current := in.pols.current
	if presenceKeys(current.Policy, current.Removed) < current.Policy.Production.MinPresenceKeys {
		return approval{}, chain.Refuse(CodePresenceKeysShort)
	}
	staged, err := g.anySigner(in.rel, in.pols)
	if err != nil {
		return approval{}, err
	}
	if staged.none() {
		return approval{}, chain.Refuse(CodeOutsidePolicy)
	}
	if err := road(current.Policy, staged); err != nil {
		return approval{}, err
	}
	if err := cosigned(in.rel, current.Policy, current.Removed); err != nil {
		return approval{}, err
	}
	approved, err := g.approve(statementInput{
		bundle: in.approval, current: current, release: chain.DigestOf(in.rel.payload), train: in.rec.Production,
		now: g.opts.Clock(),
	})
	g.auditApproval(approved, current.Policy, err)
	if err != nil {
		return approval{}, err
	}
	return approved, twoPerson(twoPersonInput{
		rule: current.Policy.Production.TwoPersonRule, authors: in.rel.doc.Source.Authors,
		staging: personOf(in.rel.first, in.pols.named, current.Policy), approvers: approved.signers,
		policy: current.Policy,
	})
}

// presenceKeys counts the strict presence keys of a policy that no later policy removed.
func presenceKeys(policy contract.TrustPolicy, removed []string) int64 {
	var count int64
	for _, key := range policy.Keys {
		if key.Presence && slices.Contains(key.Scope, chain.ScopeStrict) && !slices.Contains(removed, string(key.KeyID)) {
			count++
		}
	}
	return count
}

// cosigned checks the production co-signature: a strict presence key of the current policy, other than the staging
// signer of the envelope's first signature, signed the same release bytes (production-no-cosignature).
func cosigned(rel releaseDoc, current contract.TrustPolicy, removed []string) error {
	set, err := chain.KeySetOf(current, chain.ScopeStrict)
	if err != nil {
		return chain.Refuse(CodeNoCosignature)
	}
	ids, err := signedUnder(rel.bundle, set, dsse.PayloadTypeRelease)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if id != rel.first && presenceKey(current, id) && !slices.Contains(removed, id) {
			return nil
		}
	}
	return chain.Refuse(CodeNoCosignature)
}

// auditApproval writes the audit record of an approval statement accepted or refused: its digest, the first strict
// presence key that signed it and that key's person. A refusal before the statement was read records the code alone.
func (g *Gate) auditApproval(approved approval, current contract.TrustPolicy, err error) {
	record := chain.AuditRecord{At: g.opts.Clock(), Event: chain.EventApprovalAccepted, Digest: approved.digest}
	if err != nil {
		record.Event, record.Code = chain.EventApprovalRefused, codeOf(err)
	}
	if len(approved.signers) > 0 {
		record.KeyID = approved.signers[0]
		record.Person = personOf(record.KeyID, current)
	}
	g.audit(record)
}

// codeOf is the refusal code of an error, or "" for an error with none.
func codeOf(err error) string {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	return ""
}
