package console

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/signin"
)

// stepUpNonce starts the nonce of a sign-in made to confirm a step-up challenge: the prefix, the challenge id and a
// random part, so the ID token is bound to that one challenge and its first use is still recorded.
const stepUpNonce = "stepup."

// challengeSize is the length of a challenge id the gate makes, in hex characters.
const challengeSize = 48

// errFresh refuses a step-up sign-in that does not confirm its challenge. It never holds a value.
var errFresh = errors.New("the step-up sign-in does not confirm this challenge")

// nonceFor is a fresh random nonce, bound to the step-up challenge a start names when it names one.
func (s *Service) nonceFor(r *http.Request) (string, error) {
	nonce, err := signin.RandomText(s.options.Random, stateSize)
	challenge := r.URL.Query().Get("challenge")
	if err != nil || !isChallenge(challenge) {
		return nonce, err
	}
	return stepUpNonce + challenge + "." + nonce, nil
}

// isChallenge says a value has the shape of a challenge id: lowercase hex of the gate's length.
func isChallenge(value string) bool {
	return len(value) == challengeSize && strings.Trim(value, "0123456789abcdef") == ""
}

// ChallengeOf is the step-up challenge a sign-in's nonce is bound to, so an issuer's exchanger can ask for the
// confirmation of that one challenge.
func ChallengeOf(nonce string) (string, bool) {
	return challengeOf(nonce)
}

// challengeOf is the challenge a step-up nonce is bound to, or nothing for any other nonce.
func challengeOf(nonce string) (string, bool) {
	rest, found := strings.CutPrefix(nonce, stepUpNonce)
	challenge, _, split := strings.Cut(rest, ".")
	return challenge, found && split && isChallenge(challenge)
}

// FreshConfirmations confirms a step-up challenge for a generic issuer: the confirmation is the nonce and the ID token
// of a sign-in started for that challenge with the issuer asked to sign the person in again, checked with the
// console's verifier and user verification.
type FreshConfirmations struct {
	Service *Service
}

var _ stepup.ConfirmationVerifier = FreshConfirmations{}

// VerifyConfirmation checks the held sign-in names the challenge and verifies as a fresh console sign-in.
func (f FreshConfirmations) VerifyConfirmation(_ context.Context, confirmation string,
	want stepup.Expected,
) (stepup.Signed, error) {
	nonce, token, split := strings.Cut(confirmation, " ")
	challenge, bound := challengeOf(nonce)
	if !split || !bound || challenge != want.Challenge {
		return stepup.Signed{}, errFresh
	}
	options := f.Service.options
	person, err := options.Verifier.VerifyID(token, options.Console, callers.IDCheck{
		Nonce: nonce, Now: want.Now, Reconfirm: true,
	})
	if err != nil {
		return stepup.Signed{}, errFresh
	}
	return stepup.Signed{Person: person.Name(), AuthTime: person.AuthTime, AMR: person.AMR}, nil
}
