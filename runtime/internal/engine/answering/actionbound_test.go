package answering_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	egretName = "egret"
	shopName  = "shop"
	saraSub   = "sara"
)

type fixed struct{ at time.Time }

func (f fixed) Now() time.Time                             { return f.at }
func (f fixed) Sleep(context.Context, time.Duration) error { return nil }

// freshSignIn plays the generic issuer's path: the confirmation is a fresh sign-in naming the challenge.
type freshSignIn struct{}

func (freshSignIn) VerifyConfirmation(_ context.Context, c string, want stepup.Expected) (stepup.Signed, error) {
	if c != "fresh-sign-in-for-"+want.Challenge {
		return stepup.Signed{}, errors.New("not a fresh sign-in for this challenge")
	}
	return stepup.Signed{Person: want.Person, AuthTime: want.Now, AMR: []string{"uv"}}, nil
}

// @obligation AC-29
func TestHighRiskUsesActionBoundChallenge(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	egretKeys := func(string) (signing.JWK, error) { return signing.JWK{Public: &key.PublicKey}, nil }
	paths := map[string]stepup.ConfirmationVerifier{
		egretName: stepup.SignedConfirmations{Issuer: "https://egret.example", Name: egretName, Keys: egretKeys},
		shopName:  freshSignIn{},
	}
	for issuer, verifier := range paths {
		person := &callers.Person{Issuer: issuer, Subject: saraSub, AuthTime: now.Add(-time.Second), ActionBound: true}
		recent := answering.Risky{Through: answering.BySignIn, Live: true, SignedIn: person, Window: time.Hour}
		if err := recent.Check(now); !errors.Is(err, answering.ErrReconfirm) {
			t.Fatalf("%s: a sign-in one second old answered a high-risk approval: %v", issuer, err)
		}
		gate := stepup.New(stepup.Config{Environment: "env-1"}, stepup.NewMemoryStore(), fixed{now}, verifier)
		body := stepup.BodyHash([]byte(`{}`))
		action := stepup.Action{Kind: stepup.KindHighRiskApproval, Target: "approval-1", BodyHash: body}
		challenge, _ := gate.Challenge(context.Background(), person.Name(), action)
		confirmation := confirmationFor(t, issuer, key, challenge, now)
		other := stepup.Action{Kind: stepup.KindHighRiskApproval, Target: "approval-2", BodyHash: action.BodyHash}
		if err := gate.Redeem(context.Background(), challenge.ID, confirmation, other); err == nil {
			t.Fatalf("%s: the confirmation answered another approval", issuer)
		}
		if err := gate.Redeem(context.Background(), challenge.ID, confirmation, action); err != nil {
			t.Fatalf("%s: the bound confirmation was refused: %v", issuer, err)
		}
		person.Confirmed = now
		if err := recent.Check(now); err != nil {
			t.Fatalf("%s: a confirmed answer was refused: %v", issuer, err)
		}
	}
}

func confirmationFor(t *testing.T, issuer string, key *ecdsa.PrivateKey, c stepup.Challenge, now time.Time) string {
	t.Helper()
	if issuer != egretName {
		return "fresh-sign-in-for-" + c.ID
	}
	signer, err := dsse.NewSigner("k", dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := egret.SignDocument(signer, dsse.PayloadTypeC9Confirmation, stepup.ConfirmationClaims{
		Issuer: "https://egret.example", Audience: "env-1", Subject: saraSub, Challenge: c.ID, ActionDigest: c.Digest,
		AMR: []string{"webauthn"}, AuthTime: now.Unix(), Freshness: egret.NewFreshness(now, time.Minute, 1),
		ContractVersion: stepup.ContractVersion,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(envelope)
}
