package main

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// @obligation AC-26
// TestTheConnectorLinkFailuresAreRefused proves the section 28 connector-link failure cases against the real connector
// at Layer 1 with no Docker, out from behind the dockerproofs build tag: a replay, a wrong clock, a tampered document,
// an older document (reorder), an unknown action and an unsigned image.
func TestTheConnectorLinkFailuresAreRefused(t *testing.T) {
	key := newComposeKey(t)
	now := time.Unix(1000, 0)
	body := []byte(`{"environment":"production"}`)
	sig, err := egret.SignRequest(key, "POST", "/connector/sync", body, now, "once")
	if err != nil {
		t.Fatalf("signing: %v", err)
	}
	guard := egret.NewNonceGuard()
	if err := egret.VerifyRequest(&key.PublicKey, sig, body, now, guard.Seen); err != nil {
		t.Fatalf("the first call was refused: %v", err)
	}
	if err := egret.VerifyRequest(&key.PublicKey, sig, body, now, guard.Seen); err == nil {
		t.Fatalf("a replay was accepted")
	}
	if err := egret.VerifyRequest(&key.PublicKey, sig, body, now.Add(2*time.Minute), nil); err == nil {
		t.Fatalf("a wrong clock was accepted")
	}
	if err := egret.VerifyRequest(&key.PublicKey, sig, []byte("tampered"), now, nil); err == nil {
		t.Fatalf("a tampered body was accepted")
	}
	connectorLinkDocumentsRefused(t, now)
}

func connectorLinkDocumentsRefused(t *testing.T, now time.Time) {
	t.Helper()
	root, doc := newComposeKey(t), newComposeKey(t)
	pinned := egret.NewPinned(root.Public(), map[string]crypto.PublicKey{"egret-1": doc.Public()})
	token := composeDoc(t, doc, now, now)
	_, seq, err := egret.VerifyDocument(pinned, token, now, 0)
	if err != nil {
		t.Fatalf("a good document was refused: %v", err)
	}
	if _, _, err := egret.VerifyDocument(pinned, token, now, seq); err == nil {
		t.Fatalf("a reordered older document was accepted")
	}
	closed := egret.Executor{Registries: map[string]bool{"allowed": true}, Runner: nopRunner{}}
	reports := closed.Apply(egret.DesiredState{Actions: []egret.Action{egret.Action("shell")}})
	if reports[0].Code != egret.CodeActionOffList {
		t.Fatalf("an unknown action was accepted")
	}
	images := egret.Executor{ImageKey: &doc.PublicKey, Runner: nopRunner{}}
	unsigned := egret.DesiredState{ImageDigest: "sha256:abc", Actions: []egret.Action{egret.ActionVerifyImage}}
	if images.Apply(unsigned)[0].Code != egret.CodeImageRefused {
		t.Fatalf("an unsigned image was accepted")
	}
}

type nopRunner struct{}

func (nopRunner) Run(egret.Action, egret.DesiredState) error { return nil }

func newComposeKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("making a key: %v", err)
	}
	return key
}

func composeDoc(t *testing.T, key *ecdsa.PrivateKey, issued, now time.Time) string {
	t.Helper()
	claims := struct {
		signing.Window
		IssuedAt int64 `json:"iat"`
	}{
		Window:   signing.Window{Expires: now.Add(time.Hour).Unix(), NotBefore: now.Add(-time.Hour).Unix()},
		IssuedAt: issued.Unix(),
	}
	token, err := signing.SignJWT(key, "egret-1", claims)
	if err != nil {
		t.Fatalf("signing a document: %v", err)
	}
	return token
}
