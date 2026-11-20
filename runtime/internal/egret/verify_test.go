package egret

import (
	"crypto"
	"crypto/ecdsa"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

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
	rotated, err := pinned.Rotate(rotation, now)
	if err != nil {
		t.Fatalf("a root-signed rotation was refused: %v", err)
	}
	token := signDoc(t, newDoc, "egret-2", now, now)
	if _, _, err := VerifyDocument(rotated, token, now, 0); err != nil {
		t.Fatalf("the rotated-in key was not pinned: %v", err)
	}
	bad := rotationToken(t, newKey(t), newDoc, "egret-2", now)
	if _, err := pinned.Rotate(bad, now); err == nil {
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
	if _, err := pinned.Rotate(expired, now); err == nil {
		t.Fatalf("an expired rotation verified")
	}
	badKey := badRotationToken(t, root, now)
	if _, err := pinned.Rotate(badKey, now); err == nil {
		t.Fatalf("a rotation naming an undecodable key verified")
	}
	rootless := NewPinned(nil, map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	if _, err := rootless.Rotate(expired, now); err == nil {
		t.Fatalf("a set with no root key rotated")
	}
}

func badRotationToken(t *testing.T, signer *ecdsa.PrivateKey, now time.Time) string {
	t.Helper()
	claims := struct {
		signing.Window
		Keys map[string]string `json:"keys"`
	}{
		Window: signing.Window{Expires: now.Add(time.Hour).Unix(), NotBefore: now.Add(-time.Hour).Unix()},
		Keys:   map[string]string{"egret-2": "not-base64-%%%"},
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
		Keys map[string]string `json:"keys"`
	}{
		Window: signing.Window{Expires: now.Add(time.Hour).Unix(), NotBefore: now.Add(-time.Hour).Unix()},
		Keys:   map[string]string{kid: der},
	}
	token, err := signing.SignJWT(signer, "root", claims)
	if err != nil {
		t.Fatalf("signing a rotation: %v", err)
	}
	return token
}
