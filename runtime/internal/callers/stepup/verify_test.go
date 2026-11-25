package stepup_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// @obligation AC-51
// @obligation I4-e
// TestDoubleSubmitPerformsOnce submits one valid step-up confirmation twice, as a double submit and as a back and
// resubmit through the guarded route: the action runs once, the second submit is refused with document-replay by the
// nonce rule, and a fresh step-up for the same person still succeeds.
func TestDoubleSubmitPerformsOnce(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	action := secretAction(`{"value":"a"}`)
	c := r.challenge(action)
	token := r.confirm(c, nil)
	must(t, r.gate.Redeem(ctx, c.ID, token, action) == nil, "the first submit was refused")
	err := r.gate.Redeem(ctx, c.ID, token, action)
	must(t, errors.Is(err, stepup.ErrReplay), "the double submit answered %v", err)
	first := r.call(stepup.KindSecret, `{"value":"a"}`, nil, r.signed(0))
	id := first.body["challenge"].(map[string]any)["id"].(string)
	record, _ := r.store.Challenge(ctx, id)
	headers := map[string]string{
		stepup.HeaderChallenge:    id,
		stepup.HeaderConfirmation: r.confirm(stepup.Challenge{ID: id, Digest: record.Digest}, nil),
	}
	ran := r.call(stepup.KindSecret, `{"value":"a"}`, headers, r.signed(0))
	must(t, ran.status == http.StatusNoContent, "a fresh step-up for the same person was refused: %d", ran.status)
	again := r.call(stepup.KindSecret, `{"value":"a"}`, headers, r.signed(0))
	must(t, again.status == http.StatusGone && again.body["code"] == stepup.CodeReplay,
		"the resubmit answered %d %v", again.status, again.body)
}

// @obligation AC-51
// @obligation I4-e
// TestConfirmationNonceAndSequenceRule proves the gate keeps a confirmation's nonce until it expires plus 60 seconds:
// the same nonce under another challenge is document-replay, a sequence not above the last taken for the person is
// document-older, and the nonce leaves the ledger once its time has passed.
func TestConfirmationNonceAndSequenceRule(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	action := secretAction(`{}`)
	first := r.challenge(action)
	var nonce string
	must(t, r.gate.Redeem(ctx, first.ID, r.confirm(first, func(c *stepup.ConfirmationClaims) {
		nonce = c.Nonce
	}), action) == nil, "the first confirmation was refused")
	reused := r.challenge(action)
	err := r.gate.Redeem(ctx, reused.ID, r.confirm(reused, func(c *stepup.ConfirmationClaims) { c.Nonce = nonce }),
		action)
	must(t, errors.Is(err, stepup.ErrReplay), "a reused nonce answered %v", err)
	older := r.challenge(action)
	err = r.gate.Redeem(ctx, older.ID, r.confirm(older, func(c *stepup.ConfirmationClaims) { c.Sequence = 1 }), action)
	must(t, errors.Is(err, stepup.ErrOlder), "an older sequence answered %v", err)
	replays := &stepup.Replays{}
	now := time.Unix(1_800_000_000, 0)
	doc := egret.Verified{Fresh: egret.NewFreshness(now, 2*time.Minute, 1)}
	must(t, replays.Take(person, doc, now) == nil && replays.Seen(person, doc, now.Add(3*time.Minute)),
		"a nonce left before its document expired plus 60 seconds")
	must(t, !replays.Seen(person, doc, now.Add(3*time.Minute+time.Second)), "a nonce stayed past its time")
	must(t, replays.Take(person, egret.Verified{}, now) == nil, "a document with no freshness was refused")
}

// @obligation I4-e
// TestJWSConfirmationIsRefusedWithSignInAgain proves a confirmation sent as a compact JWS, as an Egret not yet on DSSE
// signs it, is refused with jws-refused and a sentence telling the person to sign in again, and the action never
// runs; an envelope of another payload type or signed by another key does not verify.
func TestJWSConfirmationIsRefusedWithSignInAgain(t *testing.T) {
	r := newRig(t)
	first := r.call(stepup.KindSecret, `{}`, nil, r.signed(0))
	id := first.body["challenge"].(map[string]any)["id"].(string)
	record, _ := r.store.Challenge(context.Background(), id)
	jws, err := signing.SignJWT(r.key, "k1", map[string]any{"challenge": id, "action_digest": record.Digest})
	must(t, err == nil, "signing a JWS: %v", err)
	headers := map[string]string{stepup.HeaderChallenge: id, stepup.HeaderConfirmation: jws}
	got := r.call(stepup.KindSecret, `{}`, headers, r.signed(0))
	sentence, _ := got.body["sentence"].(string)
	must(t, got.status == http.StatusUnauthorized && got.body["code"] == stepup.CodeJWSRefused &&
		strings.Contains(sentence, "sign in again"), "a JWS confirmation answered %d %v", got.status, got.body)
	verifier := stepup.SignedConfirmations{Issuer: issuerURL, Name: issuerName, Keys: r.keys}
	want := stepup.Expected{
		Challenge: id, Digest: record.Digest, Person: person, Environment: environment,
		Now: r.clock.Now(),
	}
	signer, _ := dsse.NewSigner("k1", dsse.SchemeECDSAP256SHA256, r.key)
	statement, _ := egret.SignDocument(signer, dsse.PayloadTypeC9IdentityStatement, map[string]string{})
	_, err = verifier.VerifyConfirmation(context.Background(), string(statement), want)
	must(t, errors.Is(err, stepup.ErrConfirmation), "an identity statement passed as a confirmation: %v", err)
	_, err = stepup.VerifyEgret(r.keys, dsse.PayloadTypeC9Confirmation, string(statement), r.clock.Now(), nil)
	must(t, err != nil && !stepup.IsJWS(err), "another payload type verified: %v", err)
	stranger, _ := dsse.NewSigner("k2", dsse.SchemeECDSAP256SHA256, r.key)
	unknown, _ := egret.SignDocument(stranger, dsse.PayloadTypeC9Confirmation, map[string]string{})
	_, err = stepup.VerifyEgret(r.keys, dsse.PayloadTypeC9Confirmation, string(unknown), r.clock.Now(), nil)
	var refusal egret.Refusal
	must(t, errors.As(err, &refusal) && refusal.Code == string(dsse.CodeWrongKey), "an unknown key id: %v", err)
}
