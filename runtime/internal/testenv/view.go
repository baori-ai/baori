// Package testenv is what the guard of a non-production environment enforces on what leaves it (FR-39, Part 8 and
// Part 10 I28): who it may deliver to, which systems it may call, what is held and for how long, how many runs a day it
// allows, and which connection has not been checked by a person yet. Everything is read from the verified policy feed
// and an injected clock; only counts leave, through the counts file. A message that is held is kept encrypted under a
// key derived from the guard's sealing secret, grouped by day and deleted after seven days.
package testenv

import (
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/egret/policy"
	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
)

// MaxRunsPerDay is the most runs a day any environment may be given (C10).
const MaxRunsPerDay = 1000

// System is a system an environment may call, as its policy lists it.
type System struct {
	Host string
	// RealCopy says the system holds a copy of real customer data, so its logs stay metadata only.
	RealCopy bool
}

// View is what one environment's reach is, from the policy feed the guard verified.
type View struct {
	Environment string
	// People are the addresses of the environment's current people document, lower case. None when the feed carries no
	// verified document, which reaches no named person.
	People  []string
	Domains []string
	Systems []System
	// MaxRuns is the run ceiling of a day: the environment's own, held under the plan's and under MaxRunsPerDay.
	MaxRuns int
	// Calls are the entries of other environments this one may call, from the policy.
	Calls []policyCall
}

type policyCall struct {
	Callee  string
	Entries []string
}

// ViewOf reads the reach of an environment out of a verified feed. It gives false when the policy does not hold the
// environment, which is a production runtime or an unknown one: nothing here is enforced on it.
func ViewOf(verified policyfeed.Verified, environment string) (View, bool) {
	named, ok := verified.Policy.Environments[environment]
	if !ok {
		return View{}, false
	}
	view := View{Environment: environment, MaxRuns: MaxRunsPerDay}
	for _, address := range verified.People[environment] {
		view.People = append(view.People, strings.ToLower(address))
	}
	for _, domain := range named.Reach.Domains {
		view.Domains = append(view.Domains, strings.ToLower(domain))
	}
	for _, system := range named.Reach.Systems {
		view.Systems = append(view.Systems, System{Host: strings.ToLower(system.Host), RealCopy: system.Data == "real_copy"})
	}
	view.MaxRuns = ceilingOf(named.MaxRunsPerDay, verified)
	for _, call := range verified.Policy.Calls {
		if call.CallerEnvironment == environment {
			view.Calls = append(view.Calls, policyCall{Callee: call.CalleeEnvironment, Entries: call.Entries})
		}
	}
	return view, true
}

// ceilingOf is the environment's own ceiling under the plan's and under the 1,000 every environment is held to; an
// unset one is the 1,000.
func ceilingOf(own int64, verified policyfeed.Verified) int {
	ceiling := int64(MaxRunsPerDay)
	if own > 0 {
		ceiling = min(ceiling, own)
	}
	if limits := verified.Policy.Limits; limits != nil && limits.MaxRunsPerDay != nil && *limits.MaxRunsPerDay > 0 {
		ceiling = min(ceiling, *limits.MaxRunsPerDay)
	}
	return int(ceiling)
}

// reaches says whether an address is inside the reach of the view: a person of the current people document, an
// address of a listed domain (never a whole public webmail domain), or a signed-in company member.
func (v View) reaches(address string, member func(string) bool) bool {
	address = strings.ToLower(strings.TrimSpace(address))
	if address == "" {
		return false
	}
	if slices.Contains(v.People, address) {
		return true
	}
	if at := strings.LastIndex(address, "@"); at > 0 {
		domain := address[at+1:]
		if slices.Contains(v.Domains, domain) && !slices.Contains(policy.Webmail(), domain) {
			return true
		}
	}
	return member != nil && member(address)
}

// System gives the listed system a host names.
func (v View) System(host string) (System, bool) {
	host = strings.ToLower(host)
	for _, system := range v.Systems {
		if system.Host == host {
			return system, true
		}
	}
	return System{}, false
}
