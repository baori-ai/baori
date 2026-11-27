package gate

import (
	"context"
	"errors"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// productionInput is what production admission reads: the release, its policies, the approval statement's bundle
// and the ledger.
type productionInput struct {
	rel      releaseDoc
	pols     policies
	approval []byte
	rec      record
}

// production admits a release to production (C10 rules 6, 9, 14, 15 and 17): no break glass hold in force; a current
// policy not past its expires_at by the server's clock (production-policy-expired); at least
// min_presence_keys strict presence keys in the current policy; the staging release verified under the policy it
// names through an allowed road; a co-signature by a strict presence key of the current policy other than the
// staging signer, and of another person when the two-person rule is on; an approval statement that passes approve;
// and the two-person rule when the policy sets it. It gives the train once the release runs. A hold, and an approval
// statement that is missing, late or does not pass, are passing refusals: the next sync reply may lift them.
func (g *Gate) production(in productionInput) (approval, error) {
	current := in.pols.current
	if err := g.open(current.Policy); err != nil {
		return approval{}, err
	}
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
	stager := stagingSigner(in.rel, staged)
	person := personOf(stager, in.pols.named, current.Policy)
	if err := cosigned(cosign{rel: in.rel, current: current, stager: stager, person: person}); err != nil {
		return approval{}, err
	}
	approved, err := g.approve(statementInput{
		bundle: in.approval, current: current, release: chain.DigestOf(in.rel.payload), train: in.rec.Production,
		now: g.opts.Clock(),
	})
	g.auditApproval(approved, current.Policy, err)
	if err != nil {
		return approval{}, waitFor(err)
	}
	err = twoPerson(twoPersonInput{
		rule: current.Policy.Production.TwoPersonRule, authors: in.rel.doc.Source.Authors, staging: person,
		approvers: approved.signers, policy: current.Policy,
	})
	if codeOf(err) == CodeTwoPerson {
		return approval{}, waitFor(err)
	}
	return approved, err
}

// open refuses production while a break glass hold is in force, a passing refusal, or once the policy in force is
// past its expires_at by the server's clock (production-policy-expired).
func (g *Gate) open(current contract.TrustPolicy) error {
	if g.opts.Hold != nil {
		if err := g.opts.Hold(); err != nil {
			return waitFor(err)
		}
	}
	return policy.Expired(current, g.opts.Clock())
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

// cosign is what the co-signature check reads: the release, the policy in force, and the staging signer's key id and
// person ("" for a CI identity).
type cosign struct {
	rel     releaseDoc
	current policy.Current
	stager  string
	person  string
}

// cosigned checks the production co-signature: a strict presence key of the current policy that no policy removed,
// other than the staging signer's key, signed the same release bytes; with the two-person rule on, its person differs
// from the staging signer's too (production-no-cosignature).
func cosigned(in cosign) error {
	set, err := chain.KeySetOf(in.current.Policy, chain.ScopeStrict)
	if err != nil {
		return chain.Refuse(CodeNoCosignature)
	}
	ids, err := signedUnder(in.rel.bundle, set, dsse.PayloadTypeRelease)
	if err != nil {
		return err
	}
	samePerson := func(id string) bool {
		return in.current.Policy.Production.TwoPersonRule && in.person != "" &&
			policy.SamePerson(personOf(id, in.current.Policy), in.person)
	}
	for _, id := range ids {
		if id != in.stager && presenceKey(in.current.Policy, id) && !slices.Contains(in.current.Removed, id) &&
			!samePerson(id) {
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

// pending records a production release an approval, a hold or the two-person rule still holds back in the ledger, so
// retention keeps its source until the next sync reply may lift the refusal.
func (g *Gate) pending(err error, rel releaseDoc, desired egret.DesiredState) {
	var wait waiting
	if g.opts.Environment != Production || !errors.As(err, &wait) {
		return
	}
	held := Admitted{Digest: desired.ReleaseDigest, Environment: g.opts.Environment, Sequence: rel.doc.Sequence}
	if rel.doc.SourceBuild != nil {
		held.SourceDigest = string(rel.doc.SourceBuild.Digest)
	}
	g.opts.Ledger.pend(held)
}

// codeOf is the refusal code of an error, or "" for an error with none.
func codeOf(err error) string {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	return ""
}

// waiting is a refusal the next sync reply may lift without a new desired state, such as a break glass hold that ends
// or an approval statement Egret attaches later. apply.Pipeline reads Passing and tries the same desired state again.
type waiting struct {
	error
}

// Passing marks the refusal as one tried again on the next sync.
func (waiting) Passing() bool {
	return true
}

func (w waiting) Unwrap() error {
	return w.error
}

func waitFor(err error) error {
	return waiting{error: err}
}

// pausedFromProduction is PausedFromProduction: it refuses with key-paused-removal when any key that signed is one the
// seam lists as paused while its removal waits to be final, at once, with no waiting for the next sync. The seam owns
// the 72-hour window, so a key it still lists is paused; a gate with no seam checks nothing.
func (g *Gate) pausedFromProduction(ctx context.Context, keyIDs []string) error {
	if g.opts.Paused == nil {
		return nil
	}
	paused, err := g.opts.Paused.Paused(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(paused, func(key seams.PausedKey) bool { return slices.Contains(keyIDs, key.KeyID) }) {
		return chain.Refuse(chain.CodeKeyPausedRemoval)
	}
	return nil
}
