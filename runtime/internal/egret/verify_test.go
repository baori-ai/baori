package egret

import (
	"crypto"
	"crypto/ecdsa"
	"encoding/pem"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// companyActive is the company state of a statement for a company in good standing.
const companyActive = "active"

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
	key := requestKey(t)
	body := []byte("x")
	sig, _ := SignRequest(key, Suite(), "POST", "/p", body, now, "n1")
	if _, err := VerifyRequest(keysOf(requestKey(t).Public()), sig, body, now, nil); !errors.Is(err, ErrRefused) {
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

func rotationAt(t *testing.T, signer *ecdsa.PrivateKey, signerKid string, newDoc *ecdsa.PrivateKey, kid string,
	issued time.Time, seq int64,
) string {
	t.Helper()
	rotation := KeyRotation{
		KeyUse: statementKeyUse,
		Keys: []KeyEntry{{
			KeyID: kid, Scheme: string(dsse.SchemeECDSAP256SHA256), PublicKey: pemOf(t, newDoc.Public()),
		}},
		Freshness: freshAt(issued, seq), ContractVersion: ContractVersion,
	}
	return signEnv(t, signer, signerKid, dsse.PayloadTypeC9KeyRotation, rotation)
}

// @obligation AC-13
// AC-13: a key rotation whose sequence is not above the last applied is refused and only a newer one is applied, so an
// old rotation cannot reinstate a retired statement key.
func TestAc13RotationIsNeverOlder(t *testing.T) {
	doc := newKey(t)
	now := time.Unix(5000, 0)
	pinned := NewPinned(newKey(t).Public(), map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	first := rotationAt(t, doc, kidEgret1, newKey(t), kidEgret2, now, 2)
	_, applied, err := pinned.Rotate(first, now, 0)
	if err != nil || applied.Sequence != 2 || applied.Key.KeyID != kidEgret2 {
		t.Fatalf("a first rotation was refused: %+v %v", applied, err)
	}
	seq := applied.Sequence
	stale := rotationAt(t, doc, kidEgret1, newKey(t), "egret-3", now, 1)
	if _, _, err := pinned.Rotate(stale, now, seq); !errors.Is(err, ErrOlder) {
		t.Fatalf("got %v for a not-newer rotation, want document-older", err)
	}
	if _, _, err := pinned.Rotate(first, now, seq); !errors.Is(err, ErrOlder) {
		t.Fatalf("got %v for a replay of the last rotation, want document-older", err)
	}
	newer := rotationAt(t, doc, kidEgret1, newKey(t), "egret-4", now, 3)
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

// @obligation UE-14
// AC-18: the statement key changes only by a rotation signed with the statement key in force; a rotation under the
// root key or any other key is refused, and the rotated-in key verifies the next statement.
func TestUE14RotationNeedsTheStatementKey(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	now := time.Unix(3000, 0)
	pinned := NewPinned(root.Public(), map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	newDoc := newKey(t)
	rotated, _, err := pinned.Rotate(rotationAt(t, doc, kidEgret1, newDoc, kidEgret2, now, 1), now, 0)
	if err != nil {
		t.Fatalf("a rotation signed by the statement key was refused: %v", err)
	}
	if _, err := VerifyDocument(rotated, dsse.PayloadTypeC9DesiredState, signDoc(t, newDoc, kidEgret2, now, 1), now,
		nil); err != nil {
		t.Fatalf("the rotated-in key was not pinned: %v", err)
	}
	if _, _, err := pinned.Rotate(rotationAt(t, root, rootKeyID, newDoc, kidEgret2, now, 1), now, 0); codeOf(err) !=
		string(dsse.CodeWrongKey) {
		t.Fatalf("got %v for a rotation signed by the root key, want wrong-key", err)
	}
	if _, _, err := pinned.Rotate(rotationAt(t, newKey(t), kidEgret1, newDoc, kidEgret2, now, 1), now, 0); codeOf(err) !=
		string(dsse.CodeChangedBytes) {
		t.Fatalf("got %v for a rotation not signed by the statement key, want changed-bytes", err)
	}
}

// otherVersion names the rotation case on another contract version.
const otherVersion = "another version"

// @obligation UE-14
// AC-18: a rotation outside its window, naming an unreadable key, on another contract version, or rotating no key, two
// keys or another key use is refused; a kept rotation that no longer reads is skipped after a restart.
func TestUE14RotationRefusesBadWindowKeyOrUse(t *testing.T) {
	doc := newKey(t)
	now := time.Unix(30000, 0)
	pinned := NewPinned(nil, map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	expired := rotationAt(t, doc, kidEgret1, newKey(t), kidEgret2, now.Add(-2*time.Hour), 1)
	if _, _, err := pinned.Rotate(expired, now, 0); !errors.Is(err, ErrWindow) {
		t.Fatalf("got %v for an expired rotation, want document-window", err)
	}
	entry := KeyEntry{
		KeyID: kidEgret2, Scheme: string(dsse.SchemeECDSAP256SHA256), PublicKey: pemOf(t, newKey(t).Public()),
	}
	cases := map[string]struct {
		rotation KeyRotation
		want     string
	}{
		"an unreadable key": {KeyRotation{KeyUse: statementKeyUse, Keys: []KeyEntry{{
			KeyID:  kidEgret2,
			Scheme: string(dsse.SchemeECDSAP256SHA256), PublicKey: "not a key",
		}}}, string(dsse.CodeUnsupportedKey)},
		"no key":          {KeyRotation{KeyUse: statementKeyUse, Keys: []KeyEntry{}}, ErrStatementKeyOnly.Code},
		"two keys":        {KeyRotation{KeyUse: statementKeyUse, Keys: []KeyEntry{entry, entry}}, ErrStatementKeyOnly.Code},
		"another key use": {KeyRotation{KeyUse: "egret-document", Keys: []KeyEntry{entry}}, ErrStatementKeyOnly.Code},
		otherVersion:      {KeyRotation{KeyUse: statementKeyUse, Keys: []KeyEntry{entry}}, ErrShape.Code},
	}
	for name, c := range cases {
		c.rotation.Freshness, c.rotation.ContractVersion = freshAt(now, 1), ContractVersion
		if name == otherVersion {
			c.rotation.ContractVersion = "2"
		}
		raw := signEnv(t, doc, kidEgret1, dsse.PayloadTypeC9KeyRotation, c.rotation)
		if _, _, err := pinned.Rotate(raw, now, 0); codeOf(err) != c.want {
			t.Errorf("%s: got %v, want %s", name, err, c.want)
		}
	}
	kept := pinned.WithRotations([]Rotated{{Key: entry, IssuedAt: "not a time"}, {Key: KeyEntry{PublicKey: "x"}}})
	if len(kept.keys) != 1 || kept.keys[0].ID != kidEgret1 {
		t.Fatalf("got %+v, want broken kept rotations skipped", kept.keys)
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

func statementAt(t *testing.T, signer *ecdsa.PrivateKey, kid string, issued time.Time, seq int64) string {
	t.Helper()
	statement := EgretStatement{
		Audience:     StatementAudience{Project: "P-01M89HTRXP29V1Q0SWGP814FR5", Server: "server-1"},
		CompanyState: companyActive,
		AuditCheckpoint: AuditCheckpoint{
			Sequence: seq, Digest: "sha256:" + strings.Repeat("1", 64), IssuedAt: freshAt(issued, seq).IssuedAt,
		},
		Freshness: freshAt(issued, seq), ContractVersion: ContractVersion,
	}
	return signEnv(t, signer, kid, dsse.PayloadTypeC9EgretStatement, statement)
}

// @obligation UE-14
// AC-18, AC-19: a statement verifies under the statement key in force; after a rotation, one issued before it still
// verifies under the replaced key and one issued after it does not; a statement past its window is statement-expired
// and a payload that is not a statement document-shape.
func TestUE14AStatementVerifiesUnderTheKeyOfItsTime(t *testing.T) {
	doc, next := newKey(t), newKey(t)
	now := time.Unix(1_800_000_000, 0)
	pinned := NewPinned(nil, map[string]crypto.PublicKey{kidEgret1: doc.Public()})
	before := statementAt(t, doc, kidEgret1, now.Add(-time.Minute), 1)
	if _, statement, err := VerifyStatement(pinned, before, now); err != nil || statement.CompanyState != companyActive {
		t.Fatalf("got %v, want the statement verified", err)
	}
	rotated, _, err := pinned.Rotate(rotationAt(t, doc, kidEgret1, next, kidEgret2, now, 1), now, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := VerifyStatement(rotated, before, now); err != nil {
		t.Fatalf("got %v, want a statement issued before the rotation verified under the old key", err)
	}
	after := statementAt(t, doc, kidEgret1, now.Add(time.Minute), 2)
	if _, _, err := VerifyStatement(rotated, after, now); codeOf(err) != string(dsse.CodeWrongKey) {
		t.Fatalf("got %v, want a statement issued after the rotation under the old key refused", err)
	}
	if _, _, err := VerifyStatement(rotated, statementAt(t, next, kidEgret2, now, 3), now); err != nil {
		t.Fatalf("got %v, want the new key to verify", err)
	}
	expired := statementAt(t, next, kidEgret2, now.Add(-3*time.Hour), 4)
	if _, _, err := VerifyStatement(rotated, expired, now); !errors.Is(err, ErrStatementExpired) {
		t.Fatalf("got %v, want statement-expired", err)
	}
	shapeless := signEnv(t, next, kidEgret2, dsse.PayloadTypeC9EgretStatement, docClaims{Freshness: freshAt(now, 5)})
	if _, _, err := VerifyStatement(rotated, shapeless, now); !errors.Is(err, ErrShape) {
		t.Fatalf("got %v, want document-shape", err)
	}
}

// @obligation UE-29
// TestUE29StatementKeysAreACopyOfTheKeysInForce proves the viewing link reads the statement keys in force, and that
// changing the copy changes nothing pinned.
func TestUE29StatementKeysAreACopyOfTheKeysInForce(t *testing.T) {
	good := dsse.Key{ID: kidEgret1, Scheme: dsse.SchemeECDSAP256SHA256, Public: newKey(t).Public()}
	pinned, err := NewPinnedKeys(nil, good)
	if err != nil {
		t.Fatalf("pinning: %v", err)
	}
	keys := pinned.StatementKeys()
	if len(keys) != 1 || keys[0].ID != kidEgret1 {
		t.Fatalf("got %+v, want the one statement key", keys)
	}
	keys[0].ID = "changed"
	if pinned.StatementKeys()[0].ID != kidEgret1 {
		t.Fatal("changing the copy changed the pinned key")
	}
}
