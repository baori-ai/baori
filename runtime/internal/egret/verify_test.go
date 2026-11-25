package egret

import (
	"crypto"
	"crypto/ecdsa"
	"encoding/pem"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// @obligation AC-11
// AC-11: every refusal on the verify and apply paths is ErrRefused, so a wrong key, an older document, a wrong request
// signature and a pending connector all refuse under the one error class.
func TestAc11VerifyAndApplyRefusalsAreErrRefused(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(4000, 0)
	pinned := pinnedOf(root, doc, kidEgret1)
	unpinned := signDoc(t, newKey(t), kidEgret1, now, 1)
	if _, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, unpinned, now, nil); !errors.Is(err,
		ErrRefused) {
		t.Fatalf("an unpinned document did not refuse with ErrRefused: %v", err)
	}
	verified, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, signDoc(t, doc, kidEgret1, now, 1), now,
		nil)
	if err != nil {
		t.Fatal(err)
	}
	ledger := Ledger{}.Record("e1", verified, now)
	if err := ledger.Admit("e1", verified, now); !errors.Is(err, ErrRefused) {
		t.Fatalf("a replayed document did not refuse with ErrRefused: %v", err)
	}
	key := newKey(t)
	body := []byte("x")
	sig, _ := SignRequest(key, "POST", "/p", body, now, "n1")
	if err := VerifyRequest(&newKey(t).PublicKey, sig, body, now, nil); !errors.Is(err, ErrRefused) {
		t.Fatalf("a wrong request key did not refuse with ErrRefused: %v", err)
	}
	if (State{}).Accepts(DesiredStream, 1) {
		t.Fatalf("a pending connector applied a document")
	}
}

func pemOf(t *testing.T, public crypto.PublicKey) string {
	t.Helper()
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pkixDER(t, public)}))
}

func rotationAt(t *testing.T, signer, newDoc *ecdsa.PrivateKey, kid string, issued time.Time, seq int64) string {
	t.Helper()
	rotation := KeyRotation{
		Keys: []KeyEntry{{
			KeyID: kid, Scheme: string(dsse.SchemeECDSAP256SHA256), PublicKey: pemOf(t, newDoc.Public()),
		}},
		Freshness: freshAt(issued, seq), ContractVersion: ContractVersion,
	}
	return signEnv(t, signer, rootKeyID, dsse.PayloadTypeC9KeyRotation, rotation)
}

// @obligation AC-13
// AC-13: a key rotation whose sequence is not above the last applied is refused and only a newer one is applied, so an
// old root-signed rotation cannot reinstate a retired document key.
func TestAc13RotationIsNeverOlder(t *testing.T) {
	root := newKey(t)
	now := time.Unix(5000, 0)
	pinned := NewPinned(root.Public(), map[string]crypto.PublicKey{kidEgret1: newKey(t).Public()})
	first := rotationAt(t, root, newKey(t), kidEgret2, now, 2)
	_, seq, err := pinned.Rotate(first, now, 0)
	if err != nil {
		t.Fatalf("a first rotation was refused: %v", err)
	}
	stale := rotationAt(t, root, newKey(t), "egret-3", now, 1)
	if _, _, err := pinned.Rotate(stale, now, seq); !errors.Is(err, ErrOlder) {
		t.Fatalf("got %v for a not-newer rotation, want document-older", err)
	}
	if _, _, err := pinned.Rotate(first, now, seq); !errors.Is(err, ErrOlder) {
		t.Fatalf("got %v for a replay of the last rotation, want document-older", err)
	}
	newer := rotationAt(t, root, newKey(t), "egret-4", now, 3)
	if _, _, err := pinned.Rotate(newer, now, seq); err != nil {
		t.Fatalf("a newer rotation was refused: %v", err)
	}
}

// @obligation AC-3
// AC-3: a document signed by a pinned key passes, one signed by an unpinned key or naming an unknown key id is refused
// with wrong-key or changed-bytes.
func TestAc3VerifiesAPinnedDocumentAndRefusesAnUnpinnedOne(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(3000, 0)
	pinned := pinnedOf(root, doc, kidEgret1)
	verified, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, signDoc(t, doc, kidEgret1, now, 1), now,
		nil)
	if err != nil || verified.KeyID != kidEgret1 || verified.Fresh.Sequence != 1 {
		t.Fatalf("got %+v, %v for a pinned document, want it verified under %s", verified, err, kidEgret1)
	}
	cases := map[string]struct {
		raw  string
		code dsse.Code
	}{
		"an unpinned key under the pinned id": {signDoc(t, newKey(t), kidEgret1, now, 1), dsse.CodeChangedBytes},
		"an unknown key id":                   {signDoc(t, doc, "other", now, 1), dsse.CodeWrongKey},
	}
	for name, c := range cases {
		if _, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, c.raw, now, nil); codeOf(err) !=
			string(c.code) {
			t.Errorf("%s: got %v, want %s", name, err, c.code)
		}
	}
}

// @obligation AC-3
// AC-3: a verified payload that is not an object, has no freshness, or holds a field its type does not name is
// document-shape.
func TestAc3RefusesAShapelessPayload(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(3000, 0)
	pinned := pinnedOf(root, doc, kidEgret1)
	var snapshot PermissionSnapshot
	cases := map[string]struct {
		raw  string
		into any
	}{
		"a number":     {signEnv(t, doc, kidEgret1, dsse.PayloadTypeC9DesiredState, 5), nil},
		"no freshness": {signEnv(t, doc, kidEgret1, dsse.PayloadTypeC9DesiredState, map[string]int{"a": 1}), nil},
		"an unknown field": {signEnv(t, doc, kidEgret1, dsse.PayloadTypeC9DesiredState,
			docClaims{Freshness: freshAt(now, 1), Body: "x"}), &snapshot},
	}
	for name, c := range cases {
		if _, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, c.raw, now, c.into); !errors.Is(err,
			ErrShape) {
			t.Errorf("%s: got %v, want document-shape", name, err)
		}
	}
}

// @obligation AC-3
// AC-3: the pinned set changes only by a rotation signed with the root key; a rotation under any other key is refused.
func TestAc3RotationNeedsTheRootKey(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(3000, 0)
	pinned := NewPinned(root.Public(), map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	newDoc := newKey(t)
	rotated, _, err := pinned.Rotate(rotationAt(t, root, newDoc, kidEgret2, now, 1), now, 0)
	if err != nil {
		t.Fatalf("a root-signed rotation was refused: %v", err)
	}
	if _, err := VerifyDocument(rotated, dsse.PayloadTypeC9DesiredState, signDoc(t, newDoc, kidEgret2, now, 1), now,
		nil); err != nil {
		t.Fatalf("the rotated-in key was not pinned: %v", err)
	}
	if _, _, err := pinned.Rotate(rotationAt(t, newKey(t), newDoc, kidEgret2, now, 1), now, 0); codeOf(err) !=
		string(dsse.CodeChangedBytes) {
		t.Fatalf("got %v for a rotation not signed by the root key, want changed-bytes", err)
	}
}

// @obligation AC-3
// AC-3: a rotation outside its window, naming an unreadable key, or against a set with no root key is refused.
func TestAc3RotationRefusesBadWindowKeyOrRoot(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(30000, 0)
	pinned := NewPinned(root.Public(), map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	expired := rotationAt(t, root, newKey(t), kidEgret2, now.Add(-2*time.Hour), 1)
	if _, _, err := pinned.Rotate(expired, now, 0); !errors.Is(err, ErrWindow) {
		t.Fatalf("got %v for an expired rotation, want document-window", err)
	}
	bad := KeyRotation{
		Keys:      []KeyEntry{{KeyID: kidEgret2, Scheme: string(dsse.SchemeECDSAP256SHA256), PublicKey: "not a key"}},
		Freshness: freshAt(now, 1), ContractVersion: ContractVersion,
	}
	badKey := signEnv(t, root, rootKeyID, dsse.PayloadTypeC9KeyRotation, bad)
	if _, _, err := pinned.Rotate(badKey, now, 0); codeOf(err) != string(dsse.CodeUnsupportedKey) {
		t.Fatalf("got %v for a rotation naming an unreadable key, want unsupported-key", err)
	}
	empty := signEnv(t, root, rootKeyID, dsse.PayloadTypeC9KeyRotation, KeyRotation{
		Keys: []KeyEntry{}, Freshness: freshAt(now, 1), ContractVersion: ContractVersion,
	})
	if _, _, err := pinned.Rotate(empty, now, 0); !errors.Is(err, ErrShape) {
		t.Fatalf("got %v for a rotation naming no key, want document-shape", err)
	}
	rootless := NewPinned(nil, map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	if _, _, err := rootless.Rotate(expired, now, 0); codeOf(err) != string(dsse.CodeWrongKey) {
		t.Fatalf("got %v for a set with no root key, want wrong-key", err)
	}
}

func TestNewPinnedKeysRefusesAnUnsupportedKey(t *testing.T) {
	doc := newKey(t)
	key := dsse.Key{ID: kidEgret1, Scheme: dsse.SchemeRSAPSSSHA256, Public: doc.Public()}
	if _, err := NewPinnedKeys(nil, key); codeOf(err) != string(dsse.CodeUnsupportedKey) {
		t.Fatalf("got %v for a P-256 key declaring an RSA scheme, want unsupported-key", err)
	}
	good := dsse.Key{ID: kidEgret1, Scheme: dsse.SchemeECDSAP256SHA256, Public: doc.Public()}
	if _, err := NewPinnedKeys(&key, good); codeOf(err) != string(dsse.CodeUnsupportedKey) {
		t.Fatalf("got %v for an unsupported root key, want unsupported-key", err)
	}
	if NewPinned(nil, map[string]crypto.PublicKey{"rsa": "not a key"}).keys != nil {
		t.Fatal("a key that is not P-256 was pinned")
	}
}

func TestRefusalSentencesSayTheFix(t *testing.T) {
	for _, r := range []Refusal{
		{Code: string(dsse.CodeJWSRefused)},
		{Code: string(dsse.CodeWrongKey)},
		ErrWindow, ErrReplay, ErrOlder,
		ErrShape, ErrContractVersion,
		{Code: "other"},
	} {
		if r.Sentence() == "" || r.Sentence() == r.Code {
			t.Errorf("%s: got %q, want a sentence that says the fix", r.Code, r.Sentence())
		}
	}
}
