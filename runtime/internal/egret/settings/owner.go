package settings

import (
	"slices"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/contract"
)

// OwnerIssuer is the issuer name under which an approvers.json person entry names a trust-policy person: its users map
// holds "baori-key": "<keys[].person id>". Decision D-01M988SAHR9SZV0WNW75DVXR2G (OQ-2, users-baori).
const OwnerIssuer = "baori-key"

// scopeStrict is the trust-policy key scope of production and strict environments.
const scopeStrict = "strict"

// Owners says whether a trust-policy person id is the owner: whether approvers.json marks its person with the owner's
// operator mark. An error is a file that cannot be read, which marks nobody.
type Owners func(person string) (bool, error)

// ApproversOwners reads the owner mark from the guard's approvers.json, again on every call: the entry whose users map
// names the person id under OwnerIssuer, with operator true. The mark is read only from this file, never from the
// config version, a token claim, a trust-policy flag or Egret.
func ApproversOwners(file approvers.File) Owners {
	return func(person string) (bool, error) {
		if person == "" {
			return false, nil
		}
		who, found, err := file.LookupUser(OwnerIssuer, person)
		return err == nil && found && who.Operator, err
	}
}

// SignedByOwner says whether one of the keys that signed is an owner's: a key of the policy with presence and the
// strict scope whose person Owners marks as the owner. A test key, a CI identity or a silent key never counts.
func SignedByOwner(policy contract.TrustPolicy, keyIDs []string, owners Owners) (bool, error) {
	if owners == nil {
		return false, nil
	}
	for _, key := range policy.Keys {
		if !slices.Contains(keyIDs, string(key.KeyID)) || !key.Presence || !slices.Contains(key.Scope, scopeStrict) {
			continue
		}
		owner, err := owners(key.Person)
		if err != nil {
			return false, err
		}
		if owner {
			return true, nil
		}
	}
	return false, nil
}
