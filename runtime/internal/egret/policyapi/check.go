package policyapi

import (
	"context"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// CodeSequenceMismatch refuses a desired state whose trust policy digest and sequence disagree with the stored chain.
const CodeSequenceMismatch = "policy-sequence-mismatch"

// Check is the policy check the apply pipeline runs on every verified desired state: the trust policy it names must be
// the current policy or one this server accepted earlier, by digest, with the sequence the stored policy holds. A
// digest the server has not received is policy-unknown, whose sentence tells the person to send it with baori
// policy:send; nothing is fetched from Egret or anywhere else, and the desired state is not kept as pending.
type Check struct {
	Store chain.PolicyStore
}

// Check refuses a desired state naming a policy the server lacks, or a sequence that disagrees with it.
func (c Check) Check(_ context.Context, desired egret.DesiredState) error {
	named := desired.TrustPolicy
	stored, found, err := c.Store.Accepted(named.Digest)
	if err != nil {
		return chain.Refuse(chain.CodeStateNotWritable)
	}
	if !found {
		return chain.Refuse(chain.CodePolicyUnknown)
	}
	policy, err := policyOf(stored.Payload)
	if err != nil || policy.Sequence != named.Sequence {
		return chain.Refuse(CodeSequenceMismatch)
	}
	return nil
}
