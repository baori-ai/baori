package stepup

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
)

// accepted says a sign-in used one of the gate's methods.
func (g *Gate) accepted(amr []string) bool {
	return slices.ContainsFunc(amr, func(method string) bool { return slices.Contains(g.cfg.PasskeyMethods, method) })
}

// Bound gives the challenge record of an id, the action it restates and the digest it is bound to, never its held
// confirmation.
func (g *Gate) Bound(ctx context.Context, challengeID string) (Record, error) {
	record, err := g.store.Challenge(ctx, challengeID)
	if err != nil {
		return Record{}, ErrUnknown
	}
	record.Confirmation = ""
	return record, nil
}

// Hold keeps a confirmation fetched server side for a challenge, so the browser only ever carries the challenge id.
func (g *Gate) Hold(ctx context.Context, challengeID, confirmation string) error {
	return g.store.HoldConfirmation(ctx, challengeID, confirmation)
}

// Verdict is how fresh a sign-in is judged.
type Verdict int

// The verdicts: fresh enough, asked to step up, or asked to sign in again.
const (
	VerdictFresh Verdict = iota
	VerdictStepUp
	VerdictSignIn
)

// Judge reads freshness from auth_time and amr alone: no auth time, no accepted method or a sign-in at least the most
// a sign-in vouches for is a new sign-in; idle at least the idle window since the later of auth_time and the last
// activity is a step-up; anything else is fresh. Session bounds play no part.
func (g *Gate) Judge(s Signed) Verdict {
	now := g.clock.Now()
	if s.AuthTime.IsZero() || s.AuthTime.After(now.Add(confirmTolerance)) || !g.accepted(s.AMR) ||
		now.Sub(s.AuthTime) >= g.cfg.MaxWindow {
		return VerdictSignIn
	}
	active := s.AuthTime
	if s.LastActive.After(active) {
		active = s.LastActive
	}
	if now.Sub(active) >= g.cfg.IdleWindow {
		return VerdictStepUp
	}
	return VerdictFresh
}

func randomID() string {
	raw := make([]byte, 24)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

func firstOf(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
