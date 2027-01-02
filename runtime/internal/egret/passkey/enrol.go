package passkey

import (
	"context"
	"errors"
	"html/template"
	"log/slog"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The refusal of a person who has a passkey on this server. Its code is no route code, so its sentence lives here, for
// the enrol page and the challenge route both.
const (
	codeRegistered     = "passkey-registered"
	registeredSentence = "You already have a passkey on this server. Use it to confirm, or ask the server owner to " +
		"remove it."
)

// notNamedSentence is what a person with an enrol code reads when the trust policy does not list them. It goes with
// ErrNotInPolicy alone: every other passkey-refused keeps the sentence of its code.
const notNamedSentence = "This server's trust policy does not name you. Ask the server owner to add you, then try " +
	"again with a new code."

// deleteSentence is the line of its own on every refusal page of the enrol post: that post comes after the browser made
// a passkey, which this server then does not know.
const deleteSentence = "If your browser made a new passkey for this server, delete the newest one on this device."

// EnrolChallenge makes the challenge a new passkey is registered with, for an enrol code that would be accepted now:
// the code must be unused and younger than 10 minutes (passkey-enrol-code), its person in the current policy
// (passkey-refused with ErrNotInPolicy) and without a passkey here (ErrRegistered). The code is not used up, and Enrol
// checks all of it again. It writes one audit line.
func (v *Verifier) EnrolChallenge(ctx context.Context, enrolCode string) (seams.Challenge, error) {
	person, err := v.mayEnrol(ctx, enrolCode)
	v.audit("passkey enrol code", PurposeEnrol, person, err)
	if err != nil {
		return seams.Challenge{}, err
	}
	return v.Challenge(ctx, PurposeEnrol, "")
}

// mayEnrol gives the person a code names when that person could add a passkey with it now.
func (v *Verifier) mayEnrol(ctx context.Context, enrolCode string) (string, error) {
	person, err := v.store.peekCode(enrolCode, v.opts.Now())
	if err != nil {
		return "", err
	}
	if err := v.inPolicy(ctx, person); err != nil {
		return person, err
	}
	if v.store.has(person) {
		return person, ErrRegistered
	}
	return person, nil
}

// enrolRefusal is the refusal both enrol answers give for an error, and false for one that is no refusal of its own.
func enrolRefusal(route chain.Route, err error) (chain.Refused, bool) {
	if errors.Is(err, ErrRegistered) {
		return chain.Refused{Status: http.StatusConflict, Code: codeRegistered, Sentence: registeredSentence}, true
	}
	if errors.Is(err, ErrNotInPolicy) {
		refused := route.Refuse(chain.CodePasskeyRefused)
		refused.Sentence = notNamedSentence
		return refused, true
	}
	return chain.Refused{}, false
}

// made makes the challenge an ask is for, or gives the refusal the route answers. An enrol post needs a start of its
// own after this one, from the same budget: a caller with none left is refused here, before the code is read, as the
// browser would otherwise make a passkey the server then cannot take.
func (h handler) made(r *http.Request, route chain.Route, ask challengeAsk) (seams.Challenge, *chain.Refused) {
	if ask.Purpose == PurposeEnrol && !h.opts.Limiter.Left(chain.CallerOf(r)) {
		refused := route.Refuse(chain.CodeTooManyUploads)
		return seams.Challenge{}, &refused
	}
	c, err := h.challengeFor(r.Context(), ask)
	if err == nil {
		return c, nil
	}
	refused, known := enrolRefusal(route, err)
	switch {
	case known:
	case codeOf(err) == codeFailed:
		slog.Error("a passkey challenge could not be made", "route", route.Pattern, "error", err)
		refused = route.Refuse(chain.CodeStateNotWritable)
	default:
		refused = route.Refuse(codeOf(err))
	}
	return seams.Challenge{}, &refused
}

func (h handler) challengeFor(ctx context.Context, ask challengeAsk) (seams.Challenge, error) {
	if ask.Purpose == PurposeEnrol {
		return h.opts.Verifier.EnrolChallenge(ctx, ask.Code)
	}
	return h.opts.Verifier.Challenge(ctx, ask.Purpose, ask.Binding)
}

// refusedEnrol writes the refusal page of the enrol post: the sentence of the refusal and, apart from it, what to do
// with the passkey the browser may have made.
func refusedEnrol(w http.ResponseWriter, route chain.Route, err error) {
	refused, known := enrolRefusal(route, err)
	if !known {
		refused = refusalOf(route, err)
	}
	pages.Render(w, refused.Status, pages.Page{
		Title: pages.RefusedTitle, Refusal: &pages.Refusal{Code: refused.Code, Sentence: refused.Sentence},
		Body: template.HTML(`<p class="restates">` + deleteSentence + `</p>`), //nolint:gosec // a fixed sentence
	})
}
