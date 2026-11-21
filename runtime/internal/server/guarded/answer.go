package guarded

import (
	"bytes"
	"io"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
)

// answerLimit is the most of an answer body that is read to bind a confirmation to it.
const answerLimit = 1 << 20

// Answer is the step-up of one console answer to a high-risk approval: the gate, the person and the exact action, the
// high-risk-approval kind on the approval with the answer body's hash.
type Answer struct {
	gate   *stepup.Gate
	person string
	action stepup.Action
}

// NewAnswer reads a console answer's body, puts it back for the handler, and binds the action to the approval and
// that body. A guard with no gate gives an answer that is never asked.
func NewAnswer(gate *stepup.Gate, r *http.Request, approvalID, person string) (Answer, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, answerLimit))
	if err != nil {
		return Answer{}, err
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	action := stepup.Action{Kind: stepup.KindHighRiskApproval, Target: approvalID, BodyHash: stepup.BodyHash(body)}
	return Answer{gate: gate, person: person, action: action}, nil
}

// Bound says the guard takes high-risk answers only with an action-bound confirmation.
func (a Answer) Bound() bool {
	return a.gate != nil
}

// Redeem redeems the challenge a retried answer carries for this exact answer and says whether it confirmed it; a call
// carrying no challenge confirms nothing and is refused nothing.
func (a Answer) Redeem(r *http.Request) (bool, error) {
	id := r.Header.Get(stepup.HeaderChallenge)
	if a.gate == nil || id == "" {
		return false, nil
	}
	err := a.gate.RedeemFor(r.Context(), a.person, id, r.Header.Get(stepup.HeaderConfirmation), a.action)
	return err == nil, err
}

// Ask answers 401 step_up_required with a new challenge bound to this exact answer.
func (a Answer) Ask(w http.ResponseWriter, r *http.Request) {
	a.gate.Ask(r.Context(), w, a.person, a.action)
}
