package main

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/connector/egretpins"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// standInWithLock is a stand-in started with a statement key and the ML-DSA-65 lock BAORI_STANDIN_LOCK_KEY gives it,
// and that lock.
func standInWithLock(t *testing.T) (*standIn, *ecdsa.PrivateKey, cryptojob.PrivateKey) {
	t.Helper()
	env, doc := standInEnv(t)
	lock, private, err := cryptojob.NewSigningKey(suite.JobSignLongLived, cryptojob.AlgMLDSA65,
		lockOf(doc).Generation(), nil)
	if err != nil {
		t.Fatal(err)
	}
	env["BAORI_STANDIN_LOCK_KEY"] = base64.StdEncoding.EncodeToString(private)
	stand, err := newStandIn(lookup(env), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return stand, doc, lock
}

// TestTheStandInSignsUnderTheLockItIsGivenSoRecordsPinsAcceptIt proves the stand-in takes its ML-DSA-65 lock from
// BAORI_STANDIN_LOCK_KEY, so a connector pinned by that generation's key records applies its rotation and records its
// statement.
func TestTheStandInSignsUnderTheLockItIsGivenSoRecordsPinsAcceptIt(t *testing.T) {
	stand, _, lock := standInWithLock(t)
	if stand.docs.generation.Keys[1].ID() != lock.ID() {
		t.Fatal("the stand-in did not sign under the lock it was given")
	}
	reply, err := stand.docs.forMode(modeGood)
	if err != nil {
		t.Fatal(err)
	}
	records, _ := json.Marshal(stand.docs.generation.Records(time.Now().Add(-time.Hour)))
	pinned, err := egretpins.Pinned(lookup(map[string]string{egretpins.KeyRecordsSetting: string(records)}))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	rotated, _, err := pinned.Rotate(reply.KeyRotation, now, 0)
	if err != nil {
		t.Fatalf("a connector pinned by key records refused the rotation: %v", err)
	}
	if _, _, err := egret.VerifyStatement(rotated, reply.Statement, now); err != nil {
		t.Fatalf("a connector pinned by key records refused the statement: %v", err)
	}
}

// TestAConnectorPinningOnlyTheDocumentKeyRefusesTheStandIn is the compose failure this guards: a connector pinning the
// one document key under egret-1 refuses the stand-in's two-lock rotation and statement with wrong-key.
func TestAConnectorPinningOnlyTheDocumentKeyRefusesTheStandIn(t *testing.T) {
	stand, doc, _ := standInWithLock(t)
	reply, err := stand.docs.forMode(modeGood)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(doc.Public())
	plain, err := egretpins.Pinned(lookup(map[string]string{
		"BAORI_EGRET_DOCUMENT_KEY": base64.StdEncoding.EncodeToString(der),
	}))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, _, err := plain.Rotate(reply.KeyRotation, now, 0); err == nil {
		t.Fatal("a connector with one plain pin applied a two-lock rotation")
	}
	if _, _, err := egret.VerifyStatement(plain, reply.Statement, now); err == nil {
		t.Fatal("a connector pinning the document key under egret-1 took a statement signed under another key id")
	}
}

// TestALockKeyThatDoesNotFitStartsNoStandIn proves a lock key that does not read, or one of another generation, makes
// no stand-in and no signer.
func TestALockKeyThatDoesNotFitStartsNoStandIn(t *testing.T) {
	env, doc := standInEnv(t)
	for _, bad := range []string{"not base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		env["BAORI_STANDIN_LOCK_KEY"] = bad
		if _, err := newStandIn(lookup(env), time.Now); err == nil {
			t.Fatalf("a lock key %q started a stand-in", bad)
		}
	}
	_, other, _ := cryptojob.NewSigningKey(suite.JobSignLongLived, cryptojob.AlgMLDSA65, "other", nil)
	pq, err := lockKeyOf(base64.StdEncoding.EncodeToString(other), cryptojob.FromECDSA(doc, "g"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newLockedDocuments(lockOf(doc), pq, "production", time.Now); err == nil {
		t.Fatal("a lock of another generation made a signer")
	}
	if _, err := newLockedDocuments(nil, pq, "production", time.Now); err == nil {
		t.Fatal("no statement key made a signer")
	}
}
