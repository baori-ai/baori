package policy

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy/planlimit"
)

// The C10 chain codes of rules 1, 3, 7, 10, 12 and 13.
const (
	codeSignerOutside   = "policy-signer-outside"
	codeSignaturesShort = "policy-signatures-short"
	codeSequenceSkipped = "policy-sequence-skipped"
	codePreviousWrong   = "policy-previous-mismatch"
	codeExpiryTooLong   = "policy-expiry-too-long"
	codeKeyRemoved      = "policy-key-removed"
	codeWideningOne     = "policy-widening-one-signature"
	codeTestKeyChange   = "policy-test-key-change"
	codeRemoveNeedsTwo  = "policy-remove-needs-two"
	codeBreakGlassChain = "policy-break-glass-chain"
)

// maxLifeMonths is how long a policy may live: expires_at at most 12 months after created_at, and at most 12 months
// after the server's own clock when it is accepted.
const maxLifeMonths = 12

// clockSkew is how far created_at may run ahead of the server's own clock: a laptop clock a little fast is accepted,
// a policy dated in the future to stretch its life is not.
const clockSkew = 5 * time.Minute

// Accept checks the next policy, as the exact bytes of its Sigstore bundle, against the policy in force at now, and
// returns it signed when the chain holds: no removed key signs or comes back, the signatures verify under keys of the
// current policy, the sequence is one more, previous is the current digest, it lives at most 12 months from created_at
// and from now, created_at is not ahead of now, it keeps the shape rules, and its signers are enough for what it
// changes. A refusal carries its C10 code.
func (c *Chain) Accept(current Current, bundle []byte, now time.Time) (chain.Signed, error) {
	if err := refuseRemovedSigners(current.Removed, bundle); err != nil {
		return chain.Signed{}, err
	}
	payload, signers, err := verifyUnder(current.Policy, bundle)
	if err != nil {
		return chain.Signed{}, err
	}
	next, err := c.next(current, payload, codeSequenceSkipped, codePreviousWrong)
	if err != nil {
		return chain.Signed{}, err
	}
	if err := checkClock(next, now); err != nil {
		return chain.Signed{}, err
	}
	if err := authorise(current, next, signers, now); err != nil {
		return chain.Signed{}, err
	}
	return chain.Signed{Digest: chain.DigestOf(payload), Payload: payload, Bundle: bundle, Signers: signers}, nil
}

// next reads the signed payload as the policy that follows current and checks every rule that does not depend on who
// signed it. A broken link is refused with the caller's sequence and previous codes.
func (c *Chain) next(current Current, payload []byte, sequenceCode, previousCode string) (contract.TrustPolicy, error) {
	var next contract.TrustPolicy
	if err := jsonPolicy(payload, &next); err != nil {
		return contract.TrustPolicy{}, err
	}
	if next.Sequence != current.Policy.Sequence+1 {
		return contract.TrustPolicy{}, chain.Refuse(sequenceCode)
	}
	if next.Previous == nil || string(*next.Previous) != current.Signed.Digest {
		return contract.TrustPolicy{}, chain.Refuse(previousCode)
	}
	if listsRemoved(next, current.Removed) {
		return contract.TrustPolicy{}, chain.Refuse(codeKeyRemoved)
	}
	if err := c.shape(next, payload); err != nil {
		return contract.TrustPolicy{}, err
	}
	return next, nil
}

// shape checks the rules any policy keeps on its own: it lives at most 12 months, keeps the shape rules, reads under
// the trust-policy schema and keeps the C10 rules beside the schema (contract.PolicyRuleProblems), refused with the
// first one's chain code.
func (c *Chain) shape(policy contract.TrustPolicy, payload []byte) error {
	if err := checkLife(policy); err != nil {
		return err
	}
	if err := Check(policy); err != nil {
		return err
	}
	if err := planlimit.Check(policy); err != nil {
		return err
	}
	if err := c.checker.CheckBytes("trust-policy", "", payload); err != nil {
		return ErrNotPolicy
	}
	if problems := contract.PolicyRuleProblems(policy); len(problems) > 0 {
		return chain.Refuse(problems[0].Code)
	}
	return nil
}

func checkLife(policy contract.TrustPolicy) error {
	created, err := instant(policy.CreatedAt)
	if err != nil {
		return err
	}
	expires, err := instant(policy.ExpiresAt)
	if err != nil {
		return err
	}
	if expires.After(created.AddDate(0, maxLifeMonths, 0)) {
		return chain.Refuse(codeExpiryTooLong)
	}
	return nil
}

// checkClock holds a policy to the server's own clock when it is accepted: created_at no later than now plus the
// allowed skew, and expires_at at most 12 months after now plus the same skew, so no date in the future stretches a
// policy's life.
func checkClock(policy contract.TrustPolicy, now time.Time) error {
	created, err := instant(policy.CreatedAt)
	if err != nil {
		return err
	}
	expires, err := instant(policy.ExpiresAt)
	if err != nil {
		return err
	}
	if created.After(now.Add(clockSkew)) || expires.After(now.AddDate(0, maxLifeMonths, 0).Add(clockSkew)) {
		return chain.Refuse(codeExpiryTooLong)
	}
	return nil
}

func instant(at contract.UtcTime) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, string(at))
	if err != nil {
		return time.Time{}, ErrNotPolicy
	}
	return parsed, nil
}

// refuseRemovedSigners refuses a bundle any of whose signatures names a removed key id, before any signature is
// checked: a removed key never signs again, whatever policy lists it.
func refuseRemovedSigners(removed []string, bundle []byte) error {
	envelope, err := dsse.EnvelopeOfBundle(bundle)
	if err != nil {
		return fmt.Errorf("reading the policy bundle: %w", err)
	}
	for _, signature := range envelope.Signatures {
		if slices.Contains(removed, signature.KeyID) {
			return chain.Refuse(codeKeyRemoved)
		}
	}
	return nil
}

// verifyUnder verifies the bundle under every key the policy lists, whatever its scope, and returns the payload and
// the distinct key ids that signed. No signature under a listed key is policy-signer-outside.
func verifyUnder(policy contract.TrustPolicy, bundle []byte) ([]byte, []string, error) {
	keys, err := chain.KeySetOf(everyScope(policy), chain.ScopeTest)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the keys of the current policy: %w", err)
	}
	payload, signers, err := dsse.VerifyBundle(bundle, keys, PayloadType)
	var refusal *dsse.Refusal
	if errors.As(err, &refusal) && refusal.Code == dsse.CodeWrongKey {
		return nil, nil, chain.Refuse(codeSignerOutside)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("verifying the policy bundle: %w", err)
	}
	return payload, signers, nil
}

// everyScope is the policy with each key given the test scope as well, so one key set holds every key it lists.
func everyScope(policy contract.TrustPolicy) contract.TrustPolicy {
	widened := policy
	widened.Keys = make([]contract.TrustPolicyKeysItem, len(policy.Keys))
	for i, key := range policy.Keys {
		widened.Keys[i] = key
		widened.Keys[i].Scope = []string{chain.ScopeTest}
	}
	return widened
}
