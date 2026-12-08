package main

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// @obligation AC-26
// TestTheConnectorLinkFailuresAreRefused proves the section 28 connector-link failure cases against the real connector
// at Layer 1 with no Docker, out from behind the dockerproofs build tag: a replayed request, a wrong clock, a tampered
// body, a replayed, older or JWS document, an unknown action and an unsigned image.
func TestTheConnectorLinkFailuresAreRefused(t *testing.T) {
	key := newComposeKey(t)
	now := time.Unix(1000, 0)
	body := []byte(`{"environment":"production"}`)
	signer := cryptojob.FromECDSA(key, "")
	sig, err := egret.SignRequest(signer, egret.Suite(), "POST", "/connector/sync", body, now, "once")
	if err != nil {
		t.Fatalf("signing: %v", err)
	}
	keys := linkKeys{cryptojob.FromECDSAPublic(&key.PublicKey, "")}
	guard := egret.NewNonceGuard()
	if _, err := egret.VerifyRequest(keys, sig, body, now, guard.Seen); err != nil {
		t.Fatalf("the first call was refused: %v", err)
	}
	if _, err := egret.VerifyRequest(keys, sig, body, now, guard.Seen); err == nil {
		t.Fatalf("a replay was accepted")
	}
	if _, err := egret.VerifyRequest(keys, sig, body, now.Add(2*time.Minute), nil); err == nil {
		t.Fatalf("a wrong clock was accepted")
	}
	if _, err := egret.VerifyRequest(keys, sig, []byte("tampered"), now, nil); err == nil {
		t.Fatalf("a tampered body was accepted")
	}
	connectorLinkDocumentsRefused(t, now)
}

func connectorLinkDocumentsRefused(t *testing.T, now time.Time) {
	t.Helper()
	root, doc := newComposeKey(t), newComposeKey(t)
	pinned := egret.NewPinned(root.Public(), map[string]crypto.PublicKey{"egret-1": doc.Public()})
	verified, err := egret.VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, composeDoc(t, doc, now, 2), now, nil)
	if err != nil {
		t.Fatalf("a good document was refused: %v", err)
	}
	ledger := egret.Ledger{}.Record("enrol", verified, now)
	if err := ledger.Admit("enrol", verified, now); !errors.Is(err, egret.ErrReplay) {
		t.Fatalf("got %v for a replayed document, want document-replay", err)
	}
	older, err := egret.VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, composeDoc(t, doc, now, 1), now, nil)
	if err != nil || !errors.Is(ledger.Admit("enrol", older, now), egret.ErrOlder) {
		t.Fatalf("a reordered older document was accepted: %v", err)
	}
	jws := "eyJhbGciOiJFUzI1NiJ9.eyJpYXQiOjF9.c2ln"
	if _, err := egret.VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, jws, now, nil); err == nil ||
		err.Error() != string(dsse.CodeJWSRefused) {
		t.Fatalf("got %v for a JWS document, want jws-refused", err)
	}
	closed := egret.Executor{Registries: map[string]bool{"allowed": true}, Runner: nopRunner{}}
	reports := closed.Apply(egret.DesiredState{Actions: []egret.Action{egret.Action("shell")}})
	if reports[0].Code != egret.CodeActionOffList {
		t.Fatalf("an unknown action was accepted")
	}
	images := egret.Executor{ImageKey: cryptojob.FromECDSAPublic(&doc.PublicKey, ""), Runner: nopRunner{}}
	unsigned := egret.DesiredState{ImageDigest: "sha256:abc", Actions: []egret.Action{egret.ActionVerifyImage}}
	if images.Apply(unsigned)[0].Code != egret.CodeImageRefused {
		t.Fatalf("an unsigned image was accepted")
	}
}

// linkKeys resolves the one request key the test signs with by its key id.
type linkKeys struct{ key cryptojob.PublicKey }

func (k linkKeys) ByID(id cryptojob.KeyID) (cryptojob.PublicKey, bool) { return k.key, id == k.key.ID }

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

func composeDoc(t *testing.T, key *ecdsa.PrivateKey, now time.Time, seq int64) string {
	t.Helper()
	signer, err := dsse.NewSigner("egret-1", dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := egret.SignDocument(signer, dsse.PayloadTypeC9DesiredState, struct {
		egret.Freshness
	}{egret.NewFreshness(now, 10*time.Minute, seq)})
	if err != nil {
		t.Fatalf("signing a document: %v", err)
	}
	return string(envelope)
}
