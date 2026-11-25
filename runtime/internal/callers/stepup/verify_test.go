package stepup_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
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

// @obligation AC-50
// TestRefusedConfirmationPerformsNothing submits a step-up confirmation refused as jws-refused, changed-bytes,
// document-window and document-replay through the guarded route: the action does not run, and the person is returned
// to the step, where a new challenge and a fresh confirmation perform it.
func TestRefusedConfirmationPerformsNothing(t *testing.T) {
	for _, tc := range refusedConfirmations(t) {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			c := r.stepFor(`{}`)
			headers := map[string]string{stepup.HeaderChallenge: c.ID, stepup.HeaderConfirmation: tc.confirmation(r, c)}
			refused := r.call(stepup.KindSecret, `{}`, headers, r.signed(0))
			must(t, refused.status != http.StatusNoContent && refused.body["code"] == tc.code,
				"a %s confirmation answered %d %v", tc.name, refused.status, refused.body)
			retry := r.stepFor(`{}`)
			headers = map[string]string{stepup.HeaderChallenge: retry.ID, stepup.HeaderConfirmation: r.confirm(retry, nil)}
			again := r.call(stepup.KindSecret, `{}`, headers, r.signed(0))
			must(t, again.status == http.StatusNoContent, "the retry after %s answered %d %v", tc.name, again.status,
				again.body)
		})
	}
}

type refusedConfirmation struct {
	name         string
	code         string
	confirmation func(r *rig, c stepup.Challenge) string
}

// refusedConfirmations are the four refusals a step-up confirmation can meet, each with the code the route answers.
func refusedConfirmations(t *testing.T) []refusedConfirmation {
	t.Helper()
	return []refusedConfirmation{
		{"jws-refused", stepup.CodeJWSRefused, func(r *rig, c stepup.Challenge) string {
			jws, err := signing.SignJWT(r.key, "k1", stepup.ConfirmationClaims{Challenge: c.ID, ActionDigest: c.Digest})
			must(t, err == nil, "signing a JWS: %v", err)
			return jws
		}},
		{"changed-bytes", stepup.CodeMismatch, func(r *rig, c stepup.Challenge) string {
			return changedBytes(t, r.confirm(c, nil))
		}},
		{"document-window", stepup.CodeMismatch, func(r *rig, c stepup.Challenge) string {
			now := r.clock.Now()
			return r.confirm(c, func(claims *stepup.ConfirmationClaims) {
				claims.IssuedAt, claims.ExpiresAt = at(now.Add(-10*time.Minute)), at(now.Add(-6*time.Minute))
			})
		}},
		{"document-replay", stepup.CodeReplay, func(r *rig, c stepup.Challenge) string {
			confirmation := r.confirm(c, nil)
			must(t, r.gate.Redeem(context.Background(), c.ID, confirmation, secretAction(`{}`)) == nil,
				"the first submit was refused")
			return confirmation
		}},
	}
}

// challengeField names the challenge in the route's step-up answer.
const challengeField = "challenge"

// stepFor calls the guarded route without a confirmation and gives the challenge the step asks for.
func (r *rig) stepFor(body string) stepup.Challenge {
	r.t.Helper()
	asked := r.call(stepup.KindSecret, body, nil, r.signed(0))
	must(r.t, asked.status == http.StatusUnauthorized && asked.body["code"] == stepup.CodeStepUpRequired,
		"the route did not ask for a step-up: %d %v", asked.status, asked.body)
	id := asked.body[challengeField].(map[string]any)["id"].(string)
	record, err := r.store.Challenge(context.Background(), id)
	must(r.t, err == nil, "reading the challenge: %v", err)
	return stepup.Challenge{ID: id, Digest: record.Digest}
}

// changedBytes is the envelope with one byte of its payload changed and the signature kept.
func changedBytes(t *testing.T, envelope string) string {
	t.Helper()
	var doc map[string]any
	must(t, json.Unmarshal([]byte(envelope), &doc) == nil, "reading the envelope")
	payload, err := base64.StdEncoding.DecodeString(doc["payload"].(string))
	must(t, err == nil, "reading the payload: %v", err)
	payload[len(payload)-2] ^= 1
	doc["payload"] = base64.StdEncoding.EncodeToString(payload)
	out, err := json.Marshal(doc)
	must(t, err == nil, "writing the envelope: %v", err)
	return string(out)
}
