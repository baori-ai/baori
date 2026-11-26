package policy

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

func renewal(p *contract.TrustPolicy) {
	p.CreatedAt, p.ExpiresAt = "2027-05-01T09:00:00Z", "2028-05-01T09:00:00Z"
}

// shortExpiry is when the short policy of the renewal tests expires, before its month 11.
const shortExpiry = "2026-12-01T09:00:00Z"

func twoRequired(r keyRing) contract.TrustPolicy {
	policy := basePolicy(r)
	policy.SignersRequired = 2
	return policy
}

// TestRenewalOpensAtMonthEleven renews with one presence signature from month 11 of the current policy, at its
// boundary by the clock: one second before, exactly at and one second after.
func TestRenewalOpensAtMonthEleven(t *testing.T) {
	runOffers(t, twoRequired, []offer{
		{name: "one second before", change: renewal, signers: byA, now: "2027-05-01T08:59:59Z", code: codeSignaturesShort},
		{name: "exactly at", change: renewal, signers: byA, now: "2027-05-01T09:00:00Z"},
		{name: "one second after", change: renewal, signers: byA, now: "2027-05-01T09:00:01Z"},
		{name: "after expiry", change: renewal, signers: byA, now: "2027-06-02T10:00:00Z"},
		{name: "by the test key", change: renewal, signers: byTest, now: "2027-05-02T09:00:00Z", code: codeTestKeyChange},
		{
			name: "with another change", signers: byA, now: "2027-05-02T09:00:00Z", code: codeSignaturesShort,
			change: func(p *contract.TrustPolicy) { renewal(p); p.ReleasesFrom = roadLaptop },
		},
	})
}

// TestRenewalOfAShortPolicyOpensAtItsExpiry lets the keys of a policy that expired before month 11 renew it.
func TestRenewalOfAShortPolicyOpensAtItsExpiry(t *testing.T) {
	short := func(r keyRing) contract.TrustPolicy {
		policy := twoRequired(r)
		policy.ExpiresAt = shortExpiry
		return policy
	}
	renewNow := func(p *contract.TrustPolicy) {
		p.CreatedAt, p.ExpiresAt = shortExpiry, "2027-12-01T09:00:00Z"
	}
	runOffers(t, short, []offer{
		{name: "before expiry", change: renewNow, signers: byA, now: "2026-12-01T08:59:59Z", code: codeSignaturesShort},
		{name: "at expiry", change: renewNow, signers: byA, now: shortExpiry},
	})
}

// TestWideningNeedsTwoProductionPresenceKeys refuses every rule 7 widening with one signature and accepts a narrowing.
func TestWideningNeedsTwoProductionPresenceKeys(t *testing.T) {
	widening := map[string]func(*contract.TrustPolicy){
		"adds a production key": func(p *contract.TrustPolicy) {
			p.Keys = append(p.Keys, newKey(t, "laptop-c", personB, true, chain.ScopeStrict).entry)
		},
		"opens a road":            func(p *contract.TrustPolicy) { p.ReleasesFrom = roadCI },
		"lowers min presence":     func(p *contract.TrustPolicy) { p.Production.MinPresenceKeys = 2 },
		"lengthens approvals":     func(p *contract.TrustPolicy) { p.Production.ApprovalExpiresAfterDays = 7 },
		"turns two-person off":    func(p *contract.TrustPolicy) { p.Production.TwoPersonRule = false },
		"lowers signers required": func(p *contract.TrustPolicy) { p.SignersRequired = 1 },
	}
	strict := func(r keyRing) contract.TrustPolicy {
		policy := twoRequired(r)
		policy.ReleasesFrom = roadLaptop
		policy.Production = contract.TrustPolicyProduction{
			MinPresenceKeys: 3, ApprovalExpiresAfterDays: 3, TwoPersonRule: true,
		}
		return policy
	}
	offers := []offer{{
		name: "a narrowing", signers: byAB,
		change: func(p *contract.TrustPolicy) { p.Production.ApprovalExpiresAfterDays = 1 },
	}}
	for name, change := range widening {
		offers = append(offers, offer{name: name, change: change, signers: byAB})
	}
	runOffers(t, strict, offers)
	oneSigner := func(r keyRing) contract.TrustPolicy {
		policy := strict(r)
		policy.SignersRequired = 1
		return policy
	}
	offers = offers[:0]
	for name, change := range widening {
		if name != "lowers signers required" {
			offers = append(offers, offer{name: name, change: change, signers: byA, code: codeWideningOne})
		}
	}
	runOffers(t, oneSigner, offers)
}

// keepingDates applies a change and keeps the current policy's created_at and expires_at.
func keepingDates(change func(*contract.TrustPolicy)) func(*contract.TrustPolicy) {
	return func(p *contract.TrustPolicy) {
		change(p)
		p.CreatedAt, p.ExpiresAt = addedAt, "2027-06-01T09:00:00Z"
	}
}

// TestTestKeyMayNotMoveTheDates refuses a test-key-signed policy that adds a person inside an approved domain and
// also moves created_at or expires_at: that is a renewal, and a renewal needs a presence signature (rule 1).
//
// @obligation AC-2
func TestTestKeyMayNotMoveTheDates(t *testing.T) {
	inDomain := withPeople("qa.lead@acme-shop.com", "ops@acme-shop.com")
	runOffers(t, twoRequired, []offer{
		{name: "both dates moved", signers: byTest, code: codeTestKeyChange, change: inDomain},
		{
			name: "an earlier expiry", signers: byTest, code: codeTestKeyChange,
			change: func(p *contract.TrustPolicy) {
				keepingDates(inDomain)(p)
				p.ExpiresAt = "2027-04-01T09:00:00Z"
			},
		},
		{
			name: "a later creation", signers: byTest, code: codeTestKeyChange,
			change: func(p *contract.TrustPolicy) {
				keepingDates(inDomain)(p)
				p.CreatedAt = "2026-06-01T09:00:01Z"
			},
		},
	})
}

// TestTestKeyMayOnlyAddPeopleInsideAnApprovedDomain accepts the silent test key adding an address of an approved
// domain and refuses it any other change.
//
// @obligation AC-2
func TestTestKeyMayOnlyAddPeopleInsideAnApprovedDomain(t *testing.T) {
	runOffers(t, twoRequired, []offer{
		{
			name: "a person in the domain", signers: byTest,
			change: keepingDates(withPeople("qa.lead@acme-shop.com", "ops@acme-shop.com")),
		},
		{
			name: "a person outside the domain", signers: byTest, code: codeTestKeyChange,
			change: withPeople("qa.lead@acme-shop.com", "ops@partner.example"),
		},
		{name: "a phone number", signers: byTest, code: codeTestKeyChange, change: withPeople("+31600000000")},
		{name: "only a narrowing", signers: byTest, code: codeTestKeyChange, change: withPeople()},
		{
			name: "a person and a higher run limit", signers: byTest, code: codeTestKeyChange,
			change: func(p *contract.TrustPolicy) {
				withPeople("ops@acme-shop.com")(p)
				staging := p.Environments["staging"]
				staging.MaxRunsPerDay = 999
				p.Environments["staging"] = staging
			},
		},
		{
			name: "a person in a new environment", signers: byTest, code: codeTestKeyChange,
			change: func(p *contract.TrustPolicy) {
				p.Environments["qa"] = p.Environments["staging"]
				withPeople("ops@acme-shop.com")(p)
			},
		},
		{
			name: "a person in a renamed environment", signers: byTest, code: codeTestKeyChange,
			change: func(p *contract.TrustPolicy) {
				p.Environments["qa"] = p.Environments["staging"]
				delete(p.Environments, "staging")
			},
		},
	})
}
