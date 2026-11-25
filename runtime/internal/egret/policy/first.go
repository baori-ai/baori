package policy

import (
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// First checks the first policy of a chain, carried by the install command at enrolment rather than signed by an
// earlier one: sequence 1, previous null, the shape rules and the schema, and at least signers_required presence keys
// of its own list signing it. A refusal carries its C10 code.
func (c *Chain) First(bundle []byte) (chain.Signed, error) {
	claimed, err := claimedPolicy(bundle)
	if err != nil {
		return chain.Signed{}, err
	}
	payload, signers, err := verifyUnder(claimed, bundle)
	if err != nil {
		return chain.Signed{}, err
	}
	first, err := c.firstOf(payload)
	if err != nil {
		return chain.Signed{}, err
	}
	presence := slices.DeleteFunc(keysOf(first, signers), func(key contract.TrustPolicyKeysItem) bool {
		return !key.Presence
	})
	if int64(len(presence)) < first.SignersRequired {
		return chain.Signed{}, chain.Refuse(codeSignaturesShort)
	}
	return chain.Signed{Digest: chain.DigestOf(payload), Payload: payload, Bundle: bundle, Signers: signers}, nil
}

func (c *Chain) firstOf(payload []byte) (contract.TrustPolicy, error) {
	var first contract.TrustPolicy
	if err := jsonPolicy(payload, &first); err != nil {
		return contract.TrustPolicy{}, err
	}
	if first.Sequence != 1 {
		return contract.TrustPolicy{}, chain.Refuse(codeSequenceSkipped)
	}
	if first.Previous != nil {
		return contract.TrustPolicy{}, chain.Refuse(codePreviousWrong)
	}
	if err := c.shape(first, payload); err != nil {
		return contract.TrustPolicy{}, err
	}
	return first, nil
}
