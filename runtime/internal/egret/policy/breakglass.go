package policy

import (
	"encoding/base64"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// HoldFor is how long production stays refused after break glass (rule 17); staging is unaffected.
const HoldFor = 72 * time.Hour

// codeBreakGlassHold is the production refusal while the break glass hold lasts.
const codeBreakGlassHold = "production-break-glass-hold"

// BreakGlass checks a policy installed on the server itself when every trusted device is lost (rule 10): it continues
// the chain (sequence one more, previous the current digest), keeps every rule but who signs, and is signed by a
// presence key it adds, never by a removed one. It returns the policy signed, the label of every device the old policy
// held, to warn, and production refused until HoldFor after now. A broken link is policy-break-glass-chain.
func (c *Chain) BreakGlass(current Current, bundle []byte, now time.Time) (Glass, error) {
	if err := refuseRemovedSigners(current.Removed, bundle); err != nil {
		return Glass{}, err
	}
	claimed, err := claimedPolicy(bundle)
	if err != nil {
		return Glass{}, err
	}
	payload, signers, err := verifyUnder(newPresenceKeys(current.Policy, claimed), bundle)
	if err != nil {
		return Glass{}, err
	}
	next, err := c.next(current, payload, codeBreakGlassChain, codeBreakGlassChain)
	if err != nil {
		return Glass{}, err
	}
	if err := checkClock(next, now); err != nil {
		return Glass{}, err
	}
	signed := chain.Signed{Digest: chain.DigestOf(payload), Payload: payload, Bundle: bundle, Signers: signers}
	return Glass{Signed: signed, Policy: next, Warned: labelsOf(current.Policy), BlockedUntil: now.Add(HoldFor)}, nil
}

// Hold refuses production with production-break-glass-hold until the instant break glass set, and lets it through
// from that instant on.
func Hold(until, now time.Time) error {
	if now.Before(until) {
		return chain.Refuse(codeBreakGlassHold)
	}
	return nil
}

// claimedPolicy reads the policy a bundle carries before any signature is checked, only to learn which new keys may
// sign it; nothing it says is trusted until verifyUnder checks the signature over the same bytes.
func claimedPolicy(bundle []byte) (contract.TrustPolicy, error) {
	payload, err := claimedPayload(bundle)
	if err != nil {
		return contract.TrustPolicy{}, err
	}
	var claimed contract.TrustPolicy
	if err := jsonPolicy(payload, &claimed); err != nil {
		return contract.TrustPolicy{}, err
	}
	return claimed, nil
}

// claimedPayload reads the payload bytes a bundle carries without checking any signature.
func claimedPayload(bundle []byte) ([]byte, error) {
	envelope, err := dsse.EnvelopeOfBundle(bundle)
	if err != nil {
		return nil, fmt.Errorf("reading the policy bundle: %w", err)
	}
	payload, err := base64.StdEncoding.DecodeString(envelope.Payload)
	if err != nil {
		return nil, ErrNotPolicy
	}
	return payload, nil
}

// newPresenceKeys is the claimed policy holding only the presence keys the current policy does not list.
func newPresenceKeys(current, claimed contract.TrustPolicy) contract.TrustPolicy {
	only := claimed
	only.Keys = slices.DeleteFunc(slices.Clone(claimed.Keys), func(key contract.TrustPolicyKeysItem) bool {
		return !key.Presence || holdsKey(current, string(key.KeyID))
	})
	return only
}

func labelsOf(policy contract.TrustPolicy) []string {
	labels := make([]string, 0, len(policy.Keys))
	for _, key := range policy.Keys {
		labels = append(labels, key.Label)
	}
	return labels
}
