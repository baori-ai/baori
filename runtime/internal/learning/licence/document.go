package licence

import (
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// The licence window (AF-D148), the same numbers as LICENCE_MAX_DAYS and LICENCE_RENEW_DAYS in packages/contract: a
// licence lasts at most 30 days from issued_at and is renewed 7 days after it. There is no grace after day 30.
const (
	MaxDays   = 30
	RenewDays = 7
	day       = 24 * time.Hour
)

// skew is how far ahead of this guard's clock a licence may be issued and still count: Egret's clock and this one
// differ by seconds, not minutes.
const skew = 5 * time.Minute

// The Egret account states a licence carries, on one clock with the account (AF-D169).
const (
	AccountOpen    = "open"
	AccountProblem = "problem"
	AccountClosed  = "closed"
)

// The reasons a licence check gives besides learning.GrantGranted and learning.GrantDev.
const (
	ReasonKeyUnset   = "licence_key_unset"
	ReasonMissing    = "licence_missing"
	ReasonUnsigned   = "licence_unsigned"
	ReasonShape      = "licence_shape"
	ReasonWrongAgent = "licence_wrong_agent"
	ReasonNotYet     = "licence_not_yet"
	ReasonEnded      = "licence_ended"
	ReasonClosed     = "account_closed"
)

// times is a licence's three times, read in UTC.
type times struct {
	issued, expires, renew time.Time
}

// timesOf reads the three times and keeps the 30-day and 7-day rules checkLicence keeps: expiry after issue and at
// most 30 days on, renewal after issue, at most 7 days on and not after expiry.
func timesOf(doc contract.Licence) (times, bool) {
	at := times{issued: utc(string(doc.IssuedAt)), expires: utc(string(doc.ExpiresAt)), renew: utc(string(doc.RenewAfter))}
	switch {
	case at.issued.IsZero(), at.expires.IsZero(), at.renew.IsZero():
		return at, false
	case !at.expires.After(at.issued), at.expires.Sub(at.issued) > MaxDays*day:
		return at, false
	case !at.renew.After(at.issued), at.renew.Sub(at.issued) > RenewDays*day, at.renew.After(at.expires):
		return at, false
	}
	return at, true
}

func utc(text string) time.Time {
	at, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}
	}
	return at.UTC()
}

// Judge decides a verified licence for a store agent at now. It can only stop the agent, never start anything: a
// licence for another agent, one past its end (day 30 at most, no grace) and one whose account is closed all stop it,
// and what the agent learned stays. An open or problem account runs; a missed weekly renewal runs with a notice.
func Judge(doc contract.Licence, agent string, now time.Time) Verdict {
	at, ok := timesOf(doc)
	switch {
	case string(doc.StoreAgentID) != agent:
		return refused(ReasonWrongAgent)
	case !ok:
		return refused(ReasonShape)
	case at.issued.After(now.Add(skew)):
		return refused(ReasonNotYet)
	case !now.Before(at.expires):
		return refused(ReasonEnded)
	}
	switch doc.AccountState {
	case AccountOpen, AccountProblem:
		return Verdict{Run: true, Reason: reasonGranted, Ends: at.expires, Notice: noticeOf(doc, at, now)}
	case AccountClosed:
		verdict := refused(ReasonClosed)
		verdict.RenewNow = true
		return verdict
	}
	return refused(ReasonShape)
}
