package mailconfirm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ActionOf is the one action a high-risk answer's confirmation is bound to: the approval, the values it binds by
// their digest, the decision and the link it came through.
func ActionOf(link Link, digest, decision string) stepup.Action {
	body, _ := json.Marshal(map[string]string{
		"approvalId": link.Approval, "digest": digest, "decision": decision, "link": link.ID,
	})
	return stepup.Action{Kind: stepup.KindHighRiskApproval, Target: link.Approval, BodyHash: stepup.BodyHash(body)}
}

// restates names the exact action the confirmation is bound to.
func restates(link Link, decision string) string {
	word := "Reject"
	if decision == store.ApprovalApproved {
		word = "Approve"
	}
	return word + ": " + link.Title + ", run " + link.Run + "."
}

// challenge gives the full page of a high-risk approval: the passkey sentence, the action restated, the prompt and the
// form that redeems the confirmation. No answer is recorded here.
func (h *Handler) challenge(ctx context.Context, got opened, decision string) View {
	view := View{
		State: StatePasskey, Text: PasskeyText, Decision: valueOf(decision), Restates: restates(got.link, decision),
		Action: Prefix + got.token + "/redeem",
	}
	if h.options.Gate == nil {
		return view
	}
	made, err := h.options.Gate.Challenge(ctx, got.link.Addressee(), ActionOf(got.link, got.approval.Digest, decision))
	if err != nil {
		return view
	}
	view.Challenge, view.PromptURL = made.ID, made.URL
	return view
}

func valueOf(decision string) string {
	if decision == store.ApprovalApproved {
		return ValueApprove
	}
	return ValueReject
}

// redeem spends the challenge with the confirmation held for it and only then records the answer, once.
func (h *Handler) redeem(w http.ResponseWriter, r *http.Request) {
	got, view := h.open(r)
	decision, valid := h.decision(w, r)
	switch {
	case view != nil:
		h.write(w, r, *view)
	case !valid || !got.link.High || h.options.Gate == nil:
		h.write(w, r, View{State: StateConfirm, Text: ConfirmText(got.link.Title), Action: Prefix + got.token})
	default:
		h.write(w, r, h.redeemed(r, got, decision))
	}
}

func (h *Handler) redeemed(r *http.Request, got opened, decision string) View {
	action := ActionOf(got.link, got.approval.Digest, decision)
	err := h.options.Gate.Redeem(r.Context(), r.PostForm.Get("challenge"), "", action)
	switch {
	case err == nil:
		now := h.options.Clock.Now()
		return h.record(r.Context(), got, decision, &stepup.Signed{Person: got.link.Addressee(), AuthTime: now})
	case errors.Is(err, stepup.ErrUsed):
		return h.after(got, nil)
	case errors.Is(err, stepup.ErrMismatch):
		return View{State: StateWrong, Text: WrongText}
	default:
		return h.challenge(r.Context(), got, decision)
	}
}

// personOf is the signed-in person a redeemed confirmation vouches for at the moment it was redeemed, so the
// engine's high-risk check takes it as fresh; nil when the answer needed none.
func personOf(signed *stepup.Signed) *callers.Person {
	if signed == nil {
		return nil
	}
	issuer, subject, found := strings.Cut(signed.Person, "#")
	if !found {
		issuer, subject = "", signed.Person
	}
	return &callers.Person{Kind: "person", Issuer: issuer, Subject: subject, AuthTime: signed.AuthTime}
}
