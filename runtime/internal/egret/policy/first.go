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

// Settle ends every removal whose pause is over: it audits the end once and marks the removal. The key stays removed;
// nothing else changes. The server calls it on its own clock.
func (k *Keeper) Settle() error {
	now := k.Clock()
	states, err := k.Store.Removals()
	if err != nil {
		return err
	}
	for _, state := range states {
		if state.Cancelled || state.Settled || state.Pending(now) {
			continue
		}
		if err := k.Store.MarkSettled(state.Removal, now); err != nil {
			return err
		}
		for _, key := range state.Keys {
			if err := k.Audit.Record(chain.AuditRecord{
				At: now, Event: EventRemovalFinal, KeyID: key.KeyID, Person: key.Person, Digest: state.Digest,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// pause starts the removal an accepted policy made, if it made one: it records it and writes a notice, an audit
// record, for every key holder of the policy it replaced.
func (k *Keeper) pause(current Current, signed chain.Signed) error {
	var next contract.TrustPolicy
	if err := jsonPolicy(signed.Payload, &next); err != nil {
		return err
	}
	now := k.Clock()
	removal, ok := removalOf(current, signed, next, now)
	if !ok {
		return nil
	}
	if err := k.Store.RecordRemoval(removal); err != nil {
		return err
	}
	for _, key := range current.Policy.Keys {
		if err := k.Audit.Record(chain.AuditRecord{
			At: now, Event: EventRemovalPending, KeyID: string(key.KeyID), Person: string(key.Person),
			Digest: signed.Digest,
		}); err != nil {
			return err
		}
	}
	return nil
}

// forgetRestored drops from the removed list every key the policy in force lists again: a cancelled removal gives
// its keys back, and no other policy can list a removed key.
func forgetRestored(current Current) Current {
	listed := keyIDsOf(current.Policy)
	current.Removed = slices.DeleteFunc(slices.Clone(current.Removed), func(id string) bool {
		return slices.Contains(listed, id)
	})
	return current
}

func keyIDsOf(policy contract.TrustPolicy) []string {
	ids := make([]string, 0, len(policy.Keys))
	for _, key := range policy.Keys {
		ids = append(ids, string(key.KeyID))
	}
	return ids
}
