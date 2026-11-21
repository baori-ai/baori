package answering

import (
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
)

// Reconfirm is the reason approval.answer_refused names when a high-risk answer came without a fresh sign-in.
const Reconfirm = "reconfirm"

// The channels a high-risk answer is weighed under: a chat channel, the console with an operator key and a typed
// name, and the console under a sign-in.
const (
	ByChannel = iota
	ByKey
	BySignIn
)

// ErrReconfirm refuses a high-risk answer in live mode that no fresh sign-in vouches for: an operator key alone, or a
// sign-in older than its issuer's window. The approval stays open and nothing is sent.
var ErrReconfirm = errors.New("a high-risk approval needs you to sign in again in the console before you answer")

// Risky is the one check a high-risk answer meets beside the slot check. A chat channel never answers one. In
// live mode the console takes it from a person who redeemed a step-up confirmation bound to this answer; a guard with
// no step-up gate still takes a sign-in within the window; fakes keep the typed name.
type Risky struct {
	Through  int
	Live     bool
	SignedIn *callers.Person
	Window   time.Duration
}

// Check says why a high-risk answer is refused at now, or nil when it may be taken.
func (h Risky) Check(now time.Time) error {
	switch {
	case h.Through == ByChannel:
		return ErrHighRisk
	case h.Through == ByKey && !h.Live:
		return nil
	case h.Through == BySignIn && ActionConfirmed(h.SignedIn):
		return nil
	case h.Through == BySignIn && !actionBound(h.SignedIn) && Fresh(h.SignedIn, h.Window, now):
		return nil
	default:
		return ErrReconfirm
	}
}

// ActionConfirmed says the person redeemed a step-up confirmation bound to this one answer: the high-risk-approval
// kind, the approval and the exact answer body, single use, so no recent sign-in stands in for it.
func ActionConfirmed(person *callers.Person) bool {
	return person != nil && !person.Confirmed.IsZero()
}

// actionBound says the person's answers are taken only with an action-bound confirmation, never on a window.
func actionBound(person *callers.Person) bool {
	return person != nil && person.ActionBound
}

// Fresh says whether a sign-in's auth time is within the window before now, both ends included. A zero window is the
// default of five minutes; a sign-in with no auth time, or one later than now, is not fresh.
func Fresh(person *callers.Person, window time.Duration, now time.Time) bool {
	if person == nil || person.AuthTime.IsZero() || person.AuthTime.After(now) {
		return false
	}
	if window <= 0 {
		window = callers.DefaultReconfirm
	}
	return now.Sub(person.AuthTime) <= window
}
