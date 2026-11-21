package egret

import (
	"crypto"
	"crypto/ecdsa"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

// @obligation AC-11
// AC-11: every refusal on the verify and apply paths is ErrRefused and never says which part failed, so a wrong key, an
// older document, a wrong request signature and a pending connector all refuse with the one opaque error.
func TestAc11VerifyAndApplyRefusalsAreErrRefused(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(4000, 0)
	pinned := pinnedOf(root, doc, kidEgret1)
	unpinned := signDoc(t, newKey(t), kidEgret1, now, now)
	if _, _, err := VerifyDocument(pinned, unpinned, now, 0); !errors.Is(err, ErrRefused) {
		t.Fatalf("an unpinned document did not refuse with ErrRefused: %v", err)
	}
	token := signDoc(t, doc, kidEgret1, now, now)
	_, seq, _ := VerifyDocument(pinned, token, now, 0)
	if _, _, err := VerifyDocument(pinned, token, now, seq); !errors.Is(err, ErrRefused) {
		t.Fatalf("an older document did not refuse with ErrRefused: %v", err)
	}
	key := newKey(t)
	body := []byte("x")
	sig, _ := SignRequest(key, "POST", "/p", body, now, "n1")
	if err := VerifyRequest(&newKey(t).PublicKey, sig, body, now, nil); !errors.Is(err, ErrRefused) {
		t.Fatalf("a wrong request key did not refuse with ErrRefused: %v", err)
	}
	if (State{}).Accepts(DesiredStream, seq) {
		t.Fatalf("a pending connector applied a document")
	}
}

// @obligation AC-13
// AC-13: a key rotation whose sequence number is not newer than the last applied is refused and only a newer one is
// applied, so an old root-signed rotation cannot reinstate a retired document key.
func TestAc13RotationIsNeverOlder(t *testing.T) {
	root := newKey(t)
	now := time.Unix(5000, 0)
	pinned := NewPinned(root.Public(), map[string]crypto.PublicKey{kidEgret1: newKey(t).Public()})
	first := rotationAt(t, root, newKey(t), "egret-2", now, now)
	_, seq, err := pinned.Rotate(first, now, 0)
	if err != nil {
		t.Fatalf("a first rotation was refused: %v", err)
	}
	stale := rotationAt(t, root, newKey(t), "egret-3", now, now.Add(-time.Second))
	if _, _, err := pinned.Rotate(stale, now, seq); !errors.Is(err, ErrRefused) {
		t.Fatalf("a not-newer rotation was applied: %v", err)
	}
	if _, _, err := pinned.Rotate(first, now, seq); !errors.Is(err, ErrRefused) {
		t.Fatalf("a replay of the last rotation was applied: %v", err)
	}
	newer := rotationAt(t, root, newKey(t), "egret-4", now, now.Add(time.Second))
	if _, _, err := pinned.Rotate(newer, now, seq); err != nil {
		t.Fatalf("a newer rotation was refused: %v", err)
	}
}

func rotationAt(t *testing.T, signer, newDoc *ecdsa.PrivateKey, kid string, now, issued time.Time) string {
	t.Helper()
	claims := struct {
		signing.Window
		Keys     map[string]string `json:"keys"`
		IssuedAt int64             `json:"iat"`
	}{
		Window:   signing.Window{Expires: now.Add(time.Hour).Unix(), NotBefore: now.Add(-time.Hour).Unix()},
		Keys:     map[string]string{kid: pkixBase64(t, newDoc.Public())},
		IssuedAt: issued.Unix(),
	}
	token, err := signing.SignJWT(signer, "root", claims)
	if err != nil {
		t.Fatalf("signing a rotation: %v", err)
	}
	return token
}

// @obligation AC-3
// AC-3: a desired-state document or a permission snapshot signed by a pinned key passes, and one signed by an unpinned
// key is refused.
func TestAc3VerifiesAPinnedDocumentAndRefusesAnUnpinnedOne(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(3000, 0)
	pinned := pinnedOf(root, doc, kidEgret1)
	token := signDoc(t, doc, kidEgret1, now, now)
	if _, _, err := VerifyDocument(pinned, token, now, 0); err != nil {
		t.Fatalf("a pinned document was refused: %v", err)
	}
	unpinned := signDoc(t, newKey(t), kidEgret1, now, now)
	if _, _, err := VerifyDocument(pinned, unpinned, now, 0); err == nil {
		t.Fatalf("an unpinned document verified")
	}
}

// @obligation AC-3
// AC-3: a document under an unknown key id is refused.
func TestAc3RefusesAnUnknownKeyID(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(3000, 0)
	pinned := pinnedOf(root, doc, kidEgret1)
	token := signDoc(t, doc, "other", now, now)
	if _, _, err := VerifyDocument(pinned, token, now, 0); err == nil {
		t.Fatalf("an unknown key id verified")
	}
}

// @obligation AC-4
// AC-4: a verified document outside its time window or not newer than the last applied is refused.
func TestAc4RefusesOutsideWindowOrNotNewer(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(3000, 0)
	pinned := pinnedOf(root, doc, kidEgret1)
	expired := signDoc(t, doc, kidEgret1, now, now.Add(-2*time.Hour))
	if _, _, err := VerifyDocument(pinned, expired, now, 0); err == nil {
		t.Fatalf("an expired document verified")
	}
	token := signDoc(t, doc, kidEgret1, now, now)
	_, seq, err := VerifyDocument(pinned, token, now, 0)
	if err != nil {
		t.Fatalf("a fresh document was refused: %v", err)
	}
	if _, _, err := VerifyDocument(pinned, token, now, seq); err == nil {
		t.Fatalf("a document equal to the last applied verified")
	}
}

// @obligation AC-3
// AC-3: a verified token whose claims are not an object is refused.
func TestAc3RefusesNonObjectClaims(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(3000, 0)
	pinned := pinnedOf(root, doc, kidEgret1)
	token, err := signing.SignJWT(doc, kidEgret1, 5)
	if err != nil {
		t.Fatalf("signing: %v", err)
	}
	if _, _, err := VerifyDocument(pinned, token, now, 0); err == nil {
		t.Fatalf("a token with non-object claims verified")
	}
}

// @obligation AC-3
// AC-3: the pinned set changes only by a rotation signed with the root key; a rotation under any other key is refused.
func TestAc3RotationNeedsTheRootKey(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(3000, 0)
	pinned := NewPinned(root.Public(), map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	newDoc := newKey(t)
	rotation := rotationToken(t, root, newDoc, "egret-2", now)
	rotated, _, err := pinned.Rotate(rotation, now, 0)
	if err != nil {
		t.Fatalf("a root-signed rotation was refused: %v", err)
	}
	token := signDoc(t, newDoc, "egret-2", now, now)
	if _, _, err := VerifyDocument(rotated, token, now, 0); err != nil {
		t.Fatalf("the rotated-in key was not pinned: %v", err)
	}
	bad := rotationToken(t, newKey(t), newDoc, "egret-2", now)
	if _, _, err := pinned.Rotate(bad, now, 0); err == nil {
		t.Fatalf("a rotation not signed by the root key verified")
	}
}

// @obligation AC-3
// AC-3: a rotation outside its window, with an undecodable key, or against an empty root is refused.
func TestAc3RotationRefusesBadWindowKeyOrRoot(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(3000, 0)
	pinned := NewPinned(root.Public(), map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	expired := rotationToken(t, root, newKey(t), "egret-2", now.Add(-2*time.Hour))
	if _, _, err := pinned.Rotate(expired, now, 0); err == nil {
		t.Fatalf("an expired rotation verified")
	}
	badKey := badRotationToken(t, root, now)
	if _, _, err := pinned.Rotate(badKey, now, 0); err == nil {
		t.Fatalf("a rotation naming an undecodable key verified")
	}
	rootless := NewPinned(nil, map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	if _, _, err := rootless.Rotate(expired, now, 0); err == nil {
		t.Fatalf("a set with no root key rotated")
	}
}

func badRotationToken(t *testing.T, signer *ecdsa.PrivateKey, now time.Time) string {
	t.Helper()
	claims := struct {
		signing.Window
		Keys     map[string]string `json:"keys"`
		IssuedAt int64             `json:"iat"`
	}{
		Window:   signing.Window{Expires: now.Add(time.Hour).Unix(), NotBefore: now.Add(-time.Hour).Unix()},
		Keys:     map[string]string{"egret-2": "not-base64-%%%"},
		IssuedAt: now.Unix(),
	}
	token, err := signing.SignJWT(signer, "root", claims)
	if err != nil {
		t.Fatalf("signing: %v", err)
	}
	return token
}

func rotationToken(t *testing.T, signer, newDoc *ecdsa.PrivateKey, kid string, now time.Time) string {
	t.Helper()
	der := pkixBase64(t, newDoc.Public())
	claims := struct {
		signing.Window
		Keys     map[string]string `json:"keys"`
		IssuedAt int64             `json:"iat"`
	}{
		Window:   signing.Window{Expires: now.Add(time.Hour).Unix(), NotBefore: now.Add(-time.Hour).Unix()},
		Keys:     map[string]string{kid: der},
		IssuedAt: now.Unix(),
	}
	token, err := signing.SignJWT(signer, "root", claims)
	if err != nil {
		t.Fatalf("signing a rotation: %v", err)
	}
	return token
}
