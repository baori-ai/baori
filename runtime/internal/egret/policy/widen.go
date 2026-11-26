package policy

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// The roads of releases_from (rule 8): which signers may lead to production, strict and shared test environments.
const (
	roadLaptop = "laptop"
	roadCI     = "ci"
	roadBoth   = "both"
)

// widens reports whether the next policy widens what may release (rule 7): it adds a production key, adds or changes
// a CI identity, opens a road, lowers min_presence_keys or signers_required, lengthens approval_expires_after_days or
// turns the two-person rule off.
func widens(current, next contract.TrustPolicy) bool {
	return addsStrictKey(current, next) || addsCIIdentity(current, next) ||
		!roadsWithin(next.ReleasesFrom, current.ReleasesFrom) || loosensNumbers(current, next)
}

// addsStrictKey reports whether the next policy lists a strict key the current one does not hold unchanged: a new key,
// or a held key whose public key, algorithm, person, scope or presence changed.
func addsStrictKey(current, next contract.TrustPolicy) bool {
	return slices.ContainsFunc(next.Keys, func(key contract.TrustPolicyKeysItem) bool {
		return isStrict(key) && !keepsEntry(current, key)
	})
}

func addsCIIdentity(current, next contract.TrustPolicy) bool {
	return slices.ContainsFunc(next.CIIdentities, func(identity contract.TrustPolicyCIIdentitiesItem) bool {
		return !slices.ContainsFunc(current.CIIdentities, func(held contract.TrustPolicyCIIdentitiesItem) bool {
			return sameIdentity(held, identity)
		})
	})
}

func sameIdentity(a, b contract.TrustPolicyCIIdentitiesItem) bool {
	left, errLeft := json.Marshal(a)
	right, errRight := json.Marshal(b)
	return errLeft == nil && errRight == nil && bytes.Equal(left, right)
}

func roadsWithin(next, current string) bool {
	return current == roadBoth || next == current
}

func loosensNumbers(current, next contract.TrustPolicy) bool {
	was, now := current.Production, next.Production
	return now.MinPresenceKeys < was.MinPresenceKeys || now.ApprovalExpiresAfterDays > was.ApprovalExpiresAfterDays ||
		(was.TwoPersonRule && !now.TwoPersonRule) || next.SignersRequired < current.SignersRequired
}

// addsPeopleInDomain reports whether the next policy only adds single email addresses inside a domain the same
// environment already reaches, with nothing else changed but its sequence and previous: the one change the silent
// test key may sign (rule 12). Moving created_at or expires_at is a renewal, which needs a presence signature (rule 1).
func addsPeopleInDomain(current, next contract.TrustPolicy) bool {
	if len(next.Environments) != len(current.Environments) {
		return false
	}
	added := 0
	kept := next
	kept.Environments = make(map[string]contract.TrustPolicyEnvironmentsValue, len(next.Environments))
	for name, environment := range next.Environments {
		held, ok := current.Environments[name]
		if !ok {
			return false
		}
		fresh := slices.DeleteFunc(slices.Clone(environment.Reach.People), func(person string) bool {
			return slices.Contains(held.Reach.People, person)
		})
		if !allInDomains(fresh, held.Reach.Domains) {
			return false
		}
		added += len(fresh)
		environment.Reach.People = held.Reach.People
		kept.Environments[name] = environment
	}
	return added > 0 && sameDates(current, next) && sameBody(current, kept)
}

func allInDomains(people, domains []string) bool {
	return !slices.ContainsFunc(people, func(person string) bool {
		at := strings.LastIndex(person, "@")
		return at < 0 || !slices.Contains(domains, strings.ToLower(person[at+1:]))
	})
}

func sameDates(current, next contract.TrustPolicy) bool {
	return next.CreatedAt == current.CreatedAt && next.ExpiresAt == current.ExpiresAt
}
