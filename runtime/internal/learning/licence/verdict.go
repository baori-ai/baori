package licence

import (
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/learning"
)

const reasonGranted = learning.GrantGranted

// Verdict is what a licence check decides for one store agent: whether it runs, why, the plain notice it shows while
// it still runs, the next step when it does not, whether a fresh licence should be fetched at once, and when the
// licence ends.
type Verdict struct {
	Run      bool
	Reason   string
	Notice   string
	Next     string
	RenewNow bool
	Ends     time.Time
}

// Grant is the verdict as learning reads it.
func (v Verdict) Grant() learning.Grant {
	return learning.Grant{Allowed: v.Run, Reason: v.Reason}
}

// nextStep is the next step of a refusal, in plain words.
func nextStep(reason string) string {
	switch reason {
	case ReasonKeyUnset:
		return "This build has no Eliyce licence key for the store agent. Install a released Baori, " +
			"or fill the key with node scripts/deploy-pin.mjs fill."
	case ReasonMissing:
		return "No licence is held for the store agent. Let this guard reach Egret so it can fetch one."
	case ReasonUnsigned:
		return "The licence is not signed by the store agent's Eliyce licence key. " +
			"Let this guard reach Egret for a fresh licence."
	case ReasonWrongAgent:
		return "The licence is for another store agent. Let this guard reach Egret for this agent's own licence."
	case ReasonNotYet:
		return "The licence starts later than this guard's clock. Check the clock, then try again."
	case ReasonEnded:
		return "The licence ended and was not renewed. Check the Egret account is paid, " +
			"then let this guard reach Egret. Everything the agent learned stays on this server."
	case ReasonClosed:
		return "The Egret account is closed, so the store agent stopped. Everything it learned stays on this " +
			"server. Reopen the account in Egret and a fresh licence is fetched at once."
	}
	return "The licence does not read as a licence of 30 days at most. Let this guard reach Egret for a fresh one."
}

func refused(reason string) Verdict {
	return Verdict{Reason: reason, Next: nextStep(reason)}
}

// noticeOf is the plain notice a running licence shows: a missed weekly renewal from the first one missed, with the
// day it ends, and an account in problem.
func noticeOf(doc contract.Licence, at times, now time.Time) string {
	notice := ""
	if !now.Before(at.renew) {
		notice = "The licence was not renewed this week. The agent keeps working until " +
			at.expires.Format("2 January 2006 15:04 UTC") + ", then stops. Let this guard reach Egret to renew it."
	}
	if doc.AccountState == AccountProblem {
		notice = join(notice, "The Egret account has a problem. The agent keeps working; settle the account in Egret.")
	}
	return notice
}

func join(first, second string) string {
	if first == "" {
		return second
	}
	return first + " " + second
}
