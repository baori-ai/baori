// Package widening is the widening page (AF-D118, FR-36): a trust policy change that adds people, domains or
// environments, or raises the plan limits, is held and takes effect only after a person confirms it with the server
// passkey on /_baori/v1/widening/{digest}. Of reads what a change widens, Store holds the one change waiting
// (seams.PendingWidenings) and NewHandler serves the page. The first policy is exempt: it is installed, never held.
package widening

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// Of reads what the next policy widens over the current one: the people its people documents add, the domains it adds
// to environments that exist, the environments it adds and whether it raises the plan limits. It reports whether the
// change widens at all. A changed people document the server does not hold yet, or a server with no people store,
// counts as a widening, so nothing new reaches people before a person confirms it.
func Of(ctx context.Context, current, next contract.TrustPolicy, people seams.PeopleStore) (seams.Widening, bool,
	error,
) {
	var w seams.Widening
	w.EnvironmentsAdded, w.DomainsAdded = reachAdded(current, next)
	w.LimitsRaised = limitsRaised(current.Limits, next.Limits)
	newLists, err := peopleAdded(ctx, current, next, people, &w)
	if err != nil {
		return seams.Widening{}, false, err
	}
	widens := w.PeopleAdded > 0 || newLists || len(w.DomainsAdded) > 0 || len(w.EnvironmentsAdded) > 0 || w.LimitsRaised
	return w, widens, nil
}

// reachAdded lists the environments the next policy adds and the domains it adds to environments that exist, each
// sorted, domains in lower case.
func reachAdded(current, next contract.TrustPolicy) ([]string, []string) {
	var environments, domains []string
	for name, environment := range next.Environments {
		held, ok := current.Environments[name]
		if !ok {
			environments = append(environments, name)
			continue
		}
		for _, domain := range environment.Reach.Domains {
			lower := strings.ToLower(domain)
			if !slices.ContainsFunc(held.Reach.Domains, func(was string) bool { return strings.EqualFold(was, lower) }) &&
				!slices.Contains(domains, lower) {
				domains = append(domains, lower)
			}
		}
	}
	slices.Sort(environments)
	slices.Sort(domains)
	return environments, domains
}

// peopleAdded counts the people the next policy's documents add and reports a new document it cannot read yet.
func peopleAdded(ctx context.Context, current, next contract.TrustPolicy, people seams.PeopleStore,
	w *seams.Widening,
) (bool, error) {
	changed := false
	for name, environment := range next.Environments {
		if held, ok := current.Environments[name]; ok && held.Reach.PeopleDocument != environment.Reach.PeopleDocument {
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	if people == nil {
		return true, nil
	}
	only := next
	only.Environments = map[string]contract.TrustPolicyEnvironmentsValue{}
	for name, environment := range next.Environments {
		if _, ok := current.Environments[name]; ok {
			only.Environments[name] = environment
		}
	}
	added, err := policy.PeopleAdded(ctx, current, only, people)
	if errors.Is(err, seams.ErrNotFound) {
		return true, nil
	}
	w.PeopleAdded = added
	return false, err
}

// limitsRaised reports whether the next limits allow more than the current ones: no limit where there was one, more
// environments or more runs a day.
func limitsRaised(current, next *contract.TrustPolicyLimits) bool {
	if current == nil {
		return false
	}
	if next == nil || next.MaxEnvironments > current.MaxEnvironments {
		return true
	}
	if current.MaxRunsPerDay == nil {
		return false
	}
	return next.MaxRunsPerDay == nil || *next.MaxRunsPerDay > *current.MaxRunsPerDay
}
