// Package policy is the C10 trust policy chain on the customer's own server: the chain verifier that accepts the next
// policy only when the current one signs it (rules 1, 3, 7, 12 and 13), the shape rules every policy holds (rules 2,
// 5, 6, 11, 12 and 18), break glass run on the server itself (rules 10 and 17) and the append-only policy store on the
// server's state volume. Every refusal is a chain.Refuse with its named C10 code, so the /_baori/v1 handler and
// apply.Pipeline read it with errors.As. Nothing here fetches a policy, and nothing reaches it over the network but
// the signed PUT the policy route hands it.
package policy

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// PayloadType is the DSSE payload type of a trust policy.
const PayloadType = string(dsse.PayloadTypeTrustPolicy)

// ErrNotPolicy marks signed bytes that are not a trust policy of contract C10: not JSON, another document or outside
// the trust-policy schema. The policy route answers it as bad-bundle.
var ErrNotPolicy = errors.New(
	"the signed payload is not a trust policy of contract C10; sign the trust-policy.json Baori wrote and send it again")

// Current is the policy in force as the chain checks the next one against it: its signed bytes, the parsed document
// and every key a policy earlier in the history removed, by key id and by the digest of its public key, which never
// signs again under any key id.
type Current struct {
	Signed  chain.Signed
	Policy  contract.TrustPolicy
	Removed []string
}

// Glass is what break glass did: the policy it appended, signed and parsed, the label of every device the old policy
// held, which is warned, and the instant until which production stays refused with production-break-glass-hold.
type Glass struct {
	Signed       chain.Signed
	Policy       contract.TrustPolicy
	Warned       []string
	BlockedUntil time.Time
}

// Chain checks trust policies against the trust-policy schema and the C10 rules. New compiles the schema once.
type Chain struct {
	checker *contract.Checker
}

// New compiles the writer schema of the trust policy, the strict one, so a field this build does not know is refused
// rather than ignored by the chain rules.
func New() (*Chain, error) {
	checker, err := contract.New(contract.Writer)
	if err != nil {
		return nil, fmt.Errorf("compiling the trust-policy schema: %w", err)
	}
	return &Chain{checker: checker}, nil
}

// CurrentOf reads the policy history, oldest first, into the policy in force, and false for an empty history. Every
// key listed by one policy and missing from the next is removed for good, by its key id and its public key.
func (c *Chain) CurrentOf(history []chain.Signed) (Current, bool, error) {
	if len(history) == 0 {
		return Current{}, false, nil
	}
	var removed []string
	var before *contract.TrustPolicy
	for _, signed := range history {
		policy, err := c.Parse(signed.Payload)
		if err != nil {
			return Current{}, false, fmt.Errorf("reading the stored policy %s: %w", signed.Digest, err)
		}
		if before != nil {
			removed = append(removed, removedFrom(*before, policy)...)
		}
		before = &policy
	}
	// A removal a person cancelled gives the key back: the policy in force lists it again, so it is current.
	return forgetRestored(Current{Signed: history[len(history)-1], Policy: *before, Removed: removed}), true, nil
}

// Parse reads exact policy bytes, checked against the trust-policy schema. Anything else is ErrNotPolicy.
func (c *Chain) Parse(payload []byte) (contract.TrustPolicy, error) {
	var policy contract.TrustPolicy
	if err := jsonPolicy(payload, &policy); err != nil {
		return contract.TrustPolicy{}, err
	}
	if err := c.checker.CheckBytes("trust-policy", "", payload); err != nil {
		return contract.TrustPolicy{}, ErrNotPolicy
	}
	return policy, nil
}

func jsonPolicy(payload []byte, policy *contract.TrustPolicy) error {
	if err := json.Unmarshal(payload, policy); err != nil {
		return ErrNotPolicy
	}
	return nil
}

func removedFrom(before, after contract.TrustPolicy) []string {
	var removed []string
	for _, key := range before.Keys {
		if holdsKey(after, string(key.KeyID)) {
			continue
		}
		removed = append(removed, string(key.KeyID))
		if digest, ok := publicDigest(key); ok && digest != string(key.KeyID) {
			removed = append(removed, digest)
		}
	}
	return removed
}

// publicDigest is the digest of a key entry's public key bytes, whatever key id it is listed under.
func publicDigest(key contract.TrustPolicyKeysItem) (string, bool) {
	der, err := base64.StdEncoding.DecodeString(key.PublicKey)
	if err != nil {
		return "", false
	}
	return chain.DigestOf(der), true
}

// listsRemoved reports whether a policy lists a removed key again, under its own key id or another one.
func listsRemoved(policy contract.TrustPolicy, removed []string) bool {
	return slices.ContainsFunc(policy.Keys, func(key contract.TrustPolicyKeysItem) bool {
		digest, _ := publicDigest(key)
		return slices.Contains(removed, string(key.KeyID)) || slices.Contains(removed, digest)
	})
}

func holdsKey(policy contract.TrustPolicy, keyID string) bool {
	return slices.ContainsFunc(policy.Keys, func(key contract.TrustPolicyKeysItem) bool {
		return string(key.KeyID) == keyID
	})
}
