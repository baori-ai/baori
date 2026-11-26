package gate

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
)

// clockSkew is how far ahead of the connector's own clock an approval statement may be dated.
const clockSkew = 5 * time.Minute

// approvalDocType is the doc_type of a production approval statement.
const approvalDocType = "baori.approval-statement"

// statementInput is what one approval statement is checked against: its bundle, the policy in force, the release
// digest the desired state names, the production train the ledger holds and the connector's clock.
type statementInput struct {
	bundle  []byte
	current policy.Current
	release string
	train   train
	now     time.Time
}

// approval is a statement that passed: its payload digest, the strict presence keys that signed it and the train
// once the release runs.
type approval struct {
	digest  string
	signers []string
	train   train
}

// approve checks a production approval statement (C10 rule 14): signed by a strict presence key of the current
// policy that no policy removed (approval-signer-outside); of the approval-statement schema and bound to this
// application, this environment and the current policy digest (approval-binding); with a production sequence above
// the last, or the train in force running its next release (approval-replayed); no older than
// approval_expires_after_days by the connector's own clock and not dated ahead of it (approval-expired); naming the
// release at its place in the train (approval-binding).
func (g *Gate) approve(in statementInput) (approval, error) {
	signers, payload, err := strictPresence(in.bundle, in.current)
	if err != nil {
		return approval{}, err
	}
	var statement contract.ApprovalStatement
	if g.checker.CheckBytes("approval-statement", "", payload) != nil || json.Unmarshal(payload, &statement) != nil {
		return approval{}, chain.Refuse(CodeBinding)
	}
	if statement.DocType != approvalDocType || string(statement.Application) != g.opts.Application ||
		statement.Environment != g.opts.Environment || string(statement.PolicyDigest) != in.current.Signed.Digest {
		return approval{}, chain.Refuse(CodeBinding)
	}
	digest := chain.DigestOf(payload)
	next, err := trainOf(statement, digest, in)
	if err != nil {
		return approval{}, err
	}
	if err := fresh(statement, in); err != nil {
		return approval{}, err
	}
	return approval{digest: digest, signers: signers, train: next}, nil
}

// strictPresence verifies an approval bundle under the strict keys of the current policy and keeps the presence keys
// no policy removed. None left is approval-signer-outside.
func strictPresence(bundle []byte, current policy.Current) ([]string, []byte, error) {
	set, err := chain.KeySetOf(current.Policy, chain.ScopeStrict)
	if err != nil || len(bundle) == 0 {
		return nil, nil, chain.Refuse(CodeSignerOutside)
	}
	payload, ids, err := dsse.VerifyBundle(bundle, set, string(dsse.PayloadTypeApprovalStatement))
	if err != nil {
		return nil, nil, chain.Refuse(CodeSignerOutside)
	}
	signers := slices.DeleteFunc(ids, func(id string) bool {
		return !presenceKey(current.Policy, id) || slices.Contains(current.Removed, id)
	})
	if len(signers) == 0 {
		return nil, nil, chain.Refuse(CodeSignerOutside)
	}
	return signers, payload, nil
}

func presenceKey(policy contract.TrustPolicy, keyID string) bool {
	return slices.ContainsFunc(policy.Keys, func(key contract.TrustPolicyKeysItem) bool {
		return string(key.KeyID) == keyID && key.Presence && slices.Contains(key.Scope, chain.ScopeStrict)
	})
}

// trainOf places the release in the statement's train. A statement with a production sequence above the last starts
// a new train at its first release. The statement in force may run its next release, or the one it ran last again.
// Anything else at or below the last sequence is a replay.
func trainOf(statement contract.ApprovalStatement, digest string, in statementInput) (train, error) {
	index := slices.IndexFunc(statement.Releases, func(one contract.Digest) bool { return string(one) == in.release })
	if statement.Sequence > in.train.Sequence {
		if index != 0 {
			return train{}, chain.Refuse(CodeBinding)
		}
		return train{Sequence: statement.Sequence, Statement: digest, Releases: releasesOf(statement), Next: 1}, nil
	}
	inForce := statement.Sequence == in.train.Sequence && digest == in.train.Statement
	if !inForce || index < 0 || index < in.train.Next-1 {
		return train{}, chain.Refuse(CodeReplayed)
	}
	if index > in.train.Next {
		return train{}, chain.Refuse(CodeBinding)
	}
	next := in.train
	next.Releases = slices.Clone(in.train.Releases)
	next.Next = max(in.train.Next, index+1)
	return next, nil
}

func releasesOf(statement contract.ApprovalStatement) []string {
	out := make([]string, 0, len(statement.Releases))
	for _, one := range statement.Releases {
		out = append(out, string(one))
	}
	return out
}

// fresh refuses a statement older than approval_expires_after_days by the connector's own clock, or dated more than
// the clock skew ahead of it, with approval-expired.
func fresh(statement contract.ApprovalStatement, in statementInput) error {
	issued, err := time.Parse(time.RFC3339Nano, string(statement.IssuedAt))
	if err != nil {
		return chain.Refuse(CodeBinding)
	}
	lifetime := time.Duration(in.current.Policy.Production.ApprovalExpiresAfterDays) * 24 * time.Hour
	if in.now.Sub(issued) > lifetime || issued.Sub(in.now) > clockSkew {
		return chain.Refuse(CodeExpired)
	}
	return nil
}

// goLiveConfirmed is GoLiveConfirmed (AF-D102): a production release runs only once a person confirmed its exact
// digest with the server passkey on the Go live page, for this environment. Until then the release is recorded as
// waiting, so the page can show it, and the refusal golive-no-passkey is a passing one: the confirmation lifts it.
func (g *Gate) goLiveConfirmed(ctx context.Context, releaseDigest string) error {
	confirmation, ok, err := g.opts.GoLive.Confirmed(ctx, releaseDigest)
	if err != nil {
		return fmt.Errorf("reading the Go live confirmation of release %s: %w", releaseDigest, err)
	}
	if ok && confirmation.Environment == g.opts.Environment {
		return nil
	}
	if err := g.opts.GoLive.Wait(ctx, g.opts.Environment, releaseDigest); err != nil {
		return fmt.Errorf("recording release %s as waiting to go live: %w", releaseDigest, err)
	}
	return waitFor(chain.Refuse(chain.CodeGoLiveNoPasskey))
}
