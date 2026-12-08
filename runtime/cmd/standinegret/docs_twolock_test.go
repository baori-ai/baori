package main

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
)

// @obligation AC-20
// TestAC20StandInDocumentsCarryBothLocks proves every document the stand-in Egret signs carries an ECDSA P-256 and an
// ML-DSA-65 signature, each under the key id its own key gives (FR-43), and that both locks must hold: the two-lock
// rule passes over the generation the key rotation lists.
func TestAC20StandInDocumentsCarryBothLocks(t *testing.T) {
	docs, _ := standInDocuments(t)
	reply, err := docs.forMode(modeGood)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{reply.Statement, reply.KeyRotation} {
		env := envelopeOf(t, raw)
		checkNamedByOwnKeys(t, docs, env)
		keys := docs.generation.Public(docs.now().Add(-1))
		if _, generation, err := twolock.OpenEnvelope(keys, []byte(raw), env.PayloadType, docs.now()); err != nil ||
			generation != docs.kid {
			t.Fatalf("the two-lock rule gave %q %v", generation, err)
		}
	}
	if _, err := docs.signer.Sign("", nil); err == nil {
		t.Fatal("signed with no payload type")
	}
}

func envelopeOf(t *testing.T, raw string) twolock.Envelope {
	t.Helper()
	var env twolock.Envelope
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	return env
}

// checkNamedByOwnKeys holds the envelope to one signature per lock of the generation, each naming that lock's key.
func checkNamedByOwnKeys(t *testing.T, docs *documents, env twolock.Envelope) {
	t.Helper()
	if len(env.Signatures) != len(docs.generation.Keys) {
		t.Fatalf("signatures %v, want one per lock", env.Signatures)
	}
	for i, k := range docs.generation.Keys {
		if env.Signatures[i].KeyID != string(k.ID()) {
			t.Fatalf("lock %d names %s, want %s", i, env.Signatures[i].KeyID, k.ID())
		}
	}
	if docs.generation.Keys[0].Algorithm() != cryptojob.AlgECDSAP256 || docs.kid != string(docs.generation.Keys[0].ID()) ||
		docs.generation.Keys[1].Algorithm() != cryptojob.AlgMLDSA65 {
		t.Fatal("the stand-in's locks are not an ECDSA P-256 key and an ML-DSA-65 key")
	}
}

// @obligation AC-20
// TestAC20StandInKeyRotationListsBothLocks proves the key rotation names the whole generation, the ECDSA key as its
// PEM and the ML-DSA key as raw base64url, so a connector pinned by key records applies it.
func TestAC20StandInKeyRotationListsBothLocks(t *testing.T) {
	docs, connector := standInDocuments(t)
	reply, err := docs.forMode(modeGood)
	if err != nil {
		t.Fatal(err)
	}
	var rotation struct {
		Keys []struct {
			KeyID  string `json:"keyid"`
			Scheme string `json:"scheme"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(payloadOfEnvelope(t, reply.KeyRotation), &rotation); err != nil || len(rotation.Keys) != 2 ||
		rotation.Keys[0].Scheme != cryptojob.AlgECDSAP256 || rotation.Keys[1].Scheme != cryptojob.AlgMLDSA65 {
		t.Fatalf("the rotation lists %+v %v", rotation, err)
	}
	if _, _, err := connector.pinned.Rotate(reply.KeyRotation, docs.now(), 0); err != nil {
		t.Fatalf("a connector pinned by key records refused the rotation: %v", err)
	}
}

// @obligation AC-20
// TestAC20TheStrangerNamesThePinnedKeyAndNoStatementKeyReadsAsAnother proves a stranger's signature names the pinned
// ECDSA key id, a document key that is not base64 or not a key is refused, and a statement key not of its own
// generation makes no signer.
func TestAC20TheStrangerNamesThePinnedKeyAndNoStatementKeyReadsAsAnother(t *testing.T) {
	docs, _ := standInDocuments(t)
	stranger, ok := docs.stranger.(impostor)
	if !ok || stranger.KeyID() != docs.kid {
		t.Fatalf("the stranger signs as %v", docs.stranger.KeyID())
	}
	if _, err := stranger.Sign("", nil); err == nil {
		t.Fatal("the stranger signed with no payload type")
	}
	if _, err := documentKeyOf("not base64!"); err == nil {
		t.Fatal("a document key that is not base64 was read")
	}
	if _, err := documentKeyOf("AAAA"); err == nil {
		t.Fatal("a document key that is not a key was read")
	}
	if _, err := newDocuments(cryptojob.FromECDSA(newKey(t), "other"), "production", time.Now); err == nil {
		t.Fatal("a key of another generation made a signer")
	}
}
