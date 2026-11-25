package policy

import (
	"bytes"
	"encoding/json"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// renewalFromMonths is when renewal opens: from month 11 of the current policy's life, or from its expiry if that is
// sooner, one presence signature renews it whatever signers_required says.
const renewalFromMonths = 11

// widenedBy is how many production presence keys must sign a widening once the current policy holds that many.
const widenedBy = 2

// authorise checks the signers of the next policy are enough for what it changes. Only distinct keys of the current
// policy that verified count. The test key may only add people inside an approved domain (rule 12); every other change
// needs presence keys (rule 13): one for a renewal from month 11 (rule 1), signers_required for any change, two
// production presence keys for a widening once two exist (rule 7), and two people to remove another person's strict
// key once two or more people hold strict keys (rule 3).
func authorise(current Current, next contract.TrustPolicy, signers []string, now time.Time) error {
	if addsPeopleInDomain(current.Policy, next) {
		return nil
	}
	signed := keysOf(current.Policy, signers)
	presence := slices.DeleteFunc(slices.Clone(signed), func(key contract.TrustPolicyKeysItem) bool {
		return !key.Presence
	})
	if len(presence) == 0 {
		return chain.Refuse(codeTestKeyChange)
	}
	if renews(current.Policy, next) && renewalOpen(current.Policy, now) {
		return nil
	}
	if int64(len(presence)) < current.Policy.SignersRequired {
		return chain.Refuse(codeSignaturesShort)
	}
	if widens(current.Policy, next) && len(strictPresence(current.Policy.Keys)) >= widenedBy &&
		len(strictPresence(presence)) < widenedBy {
		return chain.Refuse(codeWideningOne)
	}
	return checkRemovals(current.Policy, next, presence)
}

func keysOf(policy contract.TrustPolicy, keyIDs []string) []contract.TrustPolicyKeysItem {
	var keys []contract.TrustPolicyKeysItem
	for _, key := range policy.Keys {
		if slices.Contains(keyIDs, string(key.KeyID)) {
			keys = append(keys, key)
		}
	}
	return keys
}

func isStrict(key contract.TrustPolicyKeysItem) bool {
	return slices.Contains(key.Scope, chain.ScopeStrict)
}

func strictPresence(keys []contract.TrustPolicyKeysItem) []contract.TrustPolicyKeysItem {
	return slices.DeleteFunc(slices.Clone(keys), func(key contract.TrustPolicyKeysItem) bool {
		return !key.Presence || !isStrict(key)
	})
}

// checkRemovals refuses the removal of another person's strict key unless presence keys of two different people
// signed, once two or more people hold strict keys. One's own key, a test key of another person and a CI identity
// leave with one signature.
func checkRemovals(current, next contract.TrustPolicy, presence []contract.TrustPolicyKeysItem) error {
	signedBy := peopleOf(presence)
	strictPeople := peopleOf(slices.DeleteFunc(slices.Clone(current.Keys), func(key contract.TrustPolicyKeysItem) bool {
		return !isStrict(key)
	}))
	for _, key := range current.Keys {
		if holdsKey(next, string(key.KeyID)) || slices.Contains(signedBy, string(key.Person)) || !isStrict(key) {
			continue
		}
		if len(strictPeople) >= widenedBy && len(signedBy) < widenedBy {
			return chain.Refuse(codeRemoveNeedsTwo)
		}
	}
	return nil
}

func peopleOf(keys []contract.TrustPolicyKeysItem) []string {
	var people []string
	for _, key := range keys {
		if !slices.Contains(people, string(key.Person)) {
			people = append(people, string(key.Person))
		}
	}
	return people
}

// renews reports whether the next policy changes nothing but its sequence, previous and dates.
func renews(current, next contract.TrustPolicy) bool {
	return sameBody(current, next)
}

func renewalOpen(current contract.TrustPolicy, now time.Time) bool {
	created, err := instant(current.CreatedAt)
	if err != nil {
		return false
	}
	expires, err := instant(current.ExpiresAt)
	if err != nil {
		return false
	}
	opens := created.AddDate(0, renewalFromMonths, 0)
	if expires.Before(opens) {
		opens = expires
	}
	return !now.Before(opens)
}

// sameBody compares two policies with their sequence, previous and dates left out.
func sameBody(a, b contract.TrustPolicy) bool {
	left, errLeft := bodyOf(a)
	right, errRight := bodyOf(b)
	return errLeft == nil && errRight == nil && bytes.Equal(left, right)
}

func bodyOf(policy contract.TrustPolicy) ([]byte, error) {
	body := policy
	body.Sequence, body.Previous, body.CreatedAt, body.ExpiresAt = 0, nil, "", ""
	return json.Marshal(body)
}
