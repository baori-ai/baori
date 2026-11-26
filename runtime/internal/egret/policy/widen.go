package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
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

// addsPeopleInDomain reports whether the next policy only points one or more environments at a new people document,
// with nothing else changed but its sequence and previous: the one change the silent test key may sign (rule 12).
// Whether the new people sit inside a domain the environment reaches is checked on the people document itself when it
// is uploaded, and a document that adds people is a widening (PeopleAdded). Moving created_at or expires_at is a
// renewal, which needs a presence signature (rule 1).
func addsPeopleInDomain(current, next contract.TrustPolicy) bool {
	if len(next.Environments) != len(current.Environments) {
		return false
	}
	changed := 0
	kept := next
	kept.Environments = make(map[string]contract.TrustPolicyEnvironmentsValue, len(next.Environments))
	for name, environment := range next.Environments {
		held, ok := current.Environments[name]
		if !ok {
			return false
		}
		if environment.Reach.PeopleDocument != held.Reach.PeopleDocument {
			changed++
		}
		environment.Reach.PeopleDocument = held.Reach.PeopleDocument
		kept.Environments[name] = environment
	}
	return changed > 0 && sameDates(current, next) && sameBody(current, kept)
}

// PeopleAdded counts the people the next policy's people documents reach that the current policy's documents of the
// same environment do not: a new people_document digest whose document adds people is a widening. A document the
// people store does not hold yet is seams.ErrNotFound, so the caller waits for it rather than guessing.
func PeopleAdded(ctx context.Context, current, next contract.TrustPolicy, people seams.PeopleStore) (int, error) {
	added := 0
	for name, environment := range next.Environments {
		digest := environment.Reach.PeopleDocument
		held := current.Environments[name].Reach.PeopleDocument
		if digest == held {
			continue
		}
		fresh, err := people.Get(ctx, string(digest))
		if err != nil {
			return 0, fmt.Errorf("reading the people document of %s: %w", name, err)
		}
		var before []string
		if held != "" {
			old, err := people.Get(ctx, string(held))
			if err != nil {
				return 0, fmt.Errorf("reading the earlier people document of %s: %w", name, err)
			}
			before = old.People
		}
		added += len(slices.DeleteFunc(slices.Clone(fresh.People), func(person string) bool {
			return slices.ContainsFunc(before, func(was string) bool { return strings.EqualFold(was, person) })
		}))
	}
	return added, nil
}

func sameDates(current, next contract.TrustPolicy) bool {
	return next.CreatedAt == current.CreatedAt && next.ExpiresAt == current.ExpiresAt
}
