package gate

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-68

func lockClock() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC) }

func newLockGen(t *testing.T, id string) (twolock.Generation, dsse.Signer) {
	t.Helper()
	gen, err := twolock.NewGeneration(id, nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := dsse.NewLockSigner(gen)
	if err != nil {
		t.Fatal(err)
	}
	return gen, signer
}

func lockStatement(t *testing.T, signer dsse.Signer, at time.Time, sequence int64) string {
	t.Helper()
	statement := egret.EgretStatement{
		Audience:     egret.StatementAudience{Server: "srv"},
		CompanyState: "ok",
		AuditCheckpoint: egret.AuditCheckpoint{
			Sequence: 1, Digest: "sha256:" + strings.Repeat("b", 64), IssuedAt: at.Format(time.RFC3339),
		},
		Freshness:       egret.NewFreshness(at, 10*time.Minute, sequence),
		ContractVersion: egret.ContractVersion,
	}
	raw, err := egret.SignDocument(signer, dsse.PayloadTypeC9EgretStatement, statement)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func lockPinned(t *testing.T, gen twolock.Generation) egret.Pinned {
	t.Helper()
	pinned, err := egret.NewPinnedLocks(nil, gen.Records(lockClock().Add(-time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	return pinned
}

func ecdsaLockID(gen twolock.Generation) string {
	for _, k := range gen.Keys {
		if k.Algorithm() == cryptojob.AlgECDSAP256 {
			return string(k.ID())
		}
	}
	return ""
}

// TestAC68AStatementVerifiesByGeneration proves an Egret statement under pinned key records passes only with a whole
// generation, names the ECDSA lock as its signer, and is refused with one lock, with locks of two generations, or
// from a generation the set does not hold.
func TestAC68AStatementVerifiesByGeneration(t *testing.T) {
	gen, signer := newLockGen(t, "g1")
	pinned := lockPinned(t, gen)
	if !pinned.Locked() {
		t.Fatal("want a set built from key records to be locked")
	}
	raw := lockStatement(t, signer, lockClock(), 1)
	verified, _, err := egret.VerifyStatement(pinned, raw, lockClock())
	if err != nil || verified.KeyID != ecdsaLockID(gen) {
		t.Fatalf("got %v %q, want the statement verified by the ECDSA lock %q", err, verified.KeyID, ecdsaLockID(gen))
	}

	var envelope dsse.Envelope
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatal(err)
	}
	oneLock := envelope
	oneLock.Signatures = envelope.Signatures[:1]
	cut, _ := json.Marshal(oneLock)
	if _, _, err := egret.VerifyStatement(pinned, string(cut), lockClock()); err == nil {
		t.Fatal("got a statement with one lock verified, want it refused")
	}

	otherGen, otherSigner := newLockGen(t, "g2")
	var foreign dsse.Envelope
	if err := json.Unmarshal([]byte(lockStatement(t, otherSigner, lockClock(), 1)), &foreign); err != nil {
		t.Fatal(err)
	}
	mixed := envelope
	mixed.Signatures = []dsse.Signature{envelope.Signatures[0], foreign.Signatures[1]}
	mixedRaw, _ := json.Marshal(mixed)
	if _, _, err := egret.VerifyStatement(pinned, string(mixedRaw), lockClock()); err == nil {
		t.Fatal("got locks of two generations verified, want it refused")
	}
	if _, _, err := egret.VerifyStatement(lockPinned(t, otherGen), raw, lockClock()); err == nil {
		t.Fatal("got a statement of another generation verified, want it refused")
	}
}

func entriesOf(t *testing.T, gen twolock.Generation) []egret.KeyEntry {
	t.Helper()
	var entries []egret.KeyEntry
	for _, k := range gen.Keys {
		public := k.Public()
		entry := egret.KeyEntry{KeyID: string(public.ID), Scheme: public.Algorithm}
		if public.Algorithm == cryptojob.AlgECDSAP256 {
			entry.PublicKey = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public.Bytes}))
			if _, err := x509.ParsePKIXPublicKey(public.Bytes); err != nil {
				t.Fatal(err)
			}
		} else {
			entry.PublicKey = base64.RawURLEncoding.EncodeToString(public.Bytes)
		}
		entries = append(entries, entry)
	}
	return entries
}

// TestAC68ARotationMovesWholeGenerations proves a rotation of key records names every lock of the next generation,
// that the new generation then verifies, that the old one still verifies a statement issued before the rotation and
// none after, that a restart (WithRotations) pins the same keys, and that a rotation naming one lock is refused.
func TestAC68ARotationMovesWholeGenerations(t *testing.T) {
	oldGen, oldSigner := newLockGen(t, "g1")
	newGen, newSigner := newLockGen(t, "g2")
	pinned := lockPinned(t, oldGen)
	rotateAt := lockClock().Add(time.Minute)
	sign := func(entries []egret.KeyEntry) string {
		raw, err := egret.SignDocument(oldSigner, dsse.PayloadTypeC9KeyRotation, egret.KeyRotation{
			KeyUse: "egret-statement", Keys: entries, Freshness: egret.NewFreshness(rotateAt, 10*time.Minute, 5),
			ContractVersion: egret.ContractVersion,
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	entries := entriesOf(t, newGen)
	if _, _, err := pinned.Rotate(sign(entries[:1]), rotateAt, 0); !errors.Is(err, egret.ErrStatementKeyOnly) {
		t.Fatalf("got %v, want a rotation naming one lock refused", err)
	}
	rotated, applied, err := pinned.Rotate(sign(entries), rotateAt, 0)
	if err != nil {
		t.Fatalf("got %v, want the rotation applied", err)
	}
	restarted := pinned.WithRotations([]egret.Rotated{applied})
	for name, set := range map[string]egret.Pinned{"rotated": rotated, "restarted": restarted} {
		after := rotateAt.Add(time.Minute)
		if _, _, err := egret.VerifyStatement(set, lockStatement(t, newSigner, after, 6), after); err != nil {
			t.Fatalf("%s: got %v, want the new generation to verify", name, err)
		}
		before := lockStatement(t, oldSigner, rotateAt.Add(-time.Second), 4)
		if _, _, err := egret.VerifyStatement(set, before, after); err != nil {
			t.Fatalf("%s: got %v, want the old generation to verify a statement issued before the rotation", name, err)
		}
		if _, _, err := egret.VerifyStatement(set, lockStatement(t, oldSigner, after, 7), after); err == nil {
			t.Fatalf("%s: got the old generation verify a statement issued after the rotation", name)
		}
	}
}

// TestAC68AACustomerSingleLockStatementIsStoredWithBothBaoriLocks proves a statement from a CI key holding one lock
// verifies under the plain key set (C4), and the audit record that stores it carries Baori's two locks and names the
// CI key's id.
func TestAC68AACustomerSingleLockStatementIsStoredWithBothBaoriLocks(t *testing.T) {
	ci := newKey(t, "ci", "", false, chain.ScopeTest)
	key, _ := ciKey(contractCI(ci))
	set, err := dsse.NewKeySet(key)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte(`{"release":"r1"}`)
	bundle := bundleOf(t, dsse.PayloadTypeRelease, payload, ci)

	gen, signer := newLockGen(t, "g1")
	out := &bytes.Buffer{}
	log := &chain.AuditLog{W: out, Locks: signer}
	ids, err := StoreStatement(log, lockClock(), chain.EventApprovalAccepted, bundle, set, dsse.PayloadTypeRelease)
	if err != nil || len(ids) != 1 || ids[0] != string(ci.entry.KeyID) {
		t.Fatalf("got %v %v, want the statement stored under the CI key id", ids, err)
	}
	keys, err := dsse.LockKeySet(gen.Records(lockClock().Add(-time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	record, generation, err := chain.ReadStored(bytes.TrimSpace(out.Bytes()), keys, lockClock())
	if err != nil || generation != "g1" || record.KeyID != string(ci.entry.KeyID) || record.Stored != string(bundle) {
		t.Fatalf("got %v %q %+v, want a two-locked record naming the CI key and holding the statement",
			err, generation, record)
	}
}

// TestAC68AStatementNoListedKeySignedIsNotStored proves a statement signed by a key the set does not list is
// refused and nothing is written.
func TestAC68AStatementNoListedKeySignedIsNotStored(t *testing.T) {
	ci := newKey(t, "ci", "", false, chain.ScopeTest)
	key, _ := ciKey(contractCI(ci))
	set, err := dsse.NewKeySet(key)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte(`{"release":"r1"}`)
	_, signer := newLockGen(t, "g1")
	out := &bytes.Buffer{}
	log := &chain.AuditLog{W: out, Locks: signer}
	stranger := newKey(t, "stranger", "", false, chain.ScopeTest)
	forged := bundleOf(t, dsse.PayloadTypeRelease, payload, stranger)
	if _, err := StoreStatement(log, lockClock(), chain.EventApprovalAccepted, forged, set,
		dsse.PayloadTypeRelease); err == nil || out.Len() != 0 {
		t.Fatalf("got %v and %d bytes written, want a statement no listed key signed refused and not stored", err, out.Len())
	}
}

// contractCI is the trust policy's CI identity of a test key that signs with a key it holds.
func contractCI(k testKey) contract.TrustPolicyCIIdentitiesItem {
	id, public := k.entry.KeyID, k.entry.PublicKey
	return contract.TrustPolicyCIIdentitiesItem{Signing: signingKey, KeyID: &id, PublicKey: &public}
}
