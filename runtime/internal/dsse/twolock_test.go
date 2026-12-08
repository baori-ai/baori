package dsse_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

const unknownLock = "slh-dsa-odd"

func lockedAt() time.Time { return time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC) }

func lockGeneration(t *testing.T, id string) twolock.Generation {
	t.Helper()
	g, err := twolock.NewGeneration(id, nil)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// lockSet is a two-lock key set of the generations' key records, each valid from a day before lockedAt.
func lockSet(t *testing.T, gs ...twolock.Generation) *dsse.KeySet {
	t.Helper()
	var records []twolock.KeyRecord
	for _, g := range gs {
		records = append(records, g.Records(lockedAt().Add(-24*time.Hour))...)
	}
	set, err := dsse.LockKeySet(records)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func lockSign(t *testing.T, g twolock.Generation, pt dsse.PayloadType, payload string) []byte {
	t.Helper()
	signer, err := dsse.NewLockSigner(g)
	if err != nil {
		t.Fatal(err)
	}
	env, err := signer.Sign(pt, []byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	return env
}

// withSignatures rewrites an envelope's signatures.
func withSignatures(t *testing.T, raw []byte, edit func([]dsse.Signature) []dsse.Signature) []byte {
	t.Helper()
	var env dsse.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	env.Signatures = edit(env.Signatures)
	out, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func lockRefused(t *testing.T, err error, want dsse.Code) {
	t.Helper()
	var refusal *dsse.Refusal
	if !errors.As(err, &refusal) || refusal.Code != want {
		t.Fatalf("got %v, want %s", err, want)
	}
}

// @obligation AC-67
// TestAC67TheLockSignerSignsEveryLockOfOneGeneration proves the DSSE Signer of a long-lived document puts one
// signature per suite lock (ECDSA P-256 and ML-DSA-65) in the one envelope, each naming its key id, and refuses a
// generation that is not whole.
func TestAC67TheLockSignerSignsEveryLockOfOneGeneration(t *testing.T) {
	g := lockGeneration(t, "g1")
	signer, err := dsse.NewLockSigner(g)
	if err != nil {
		t.Fatal(err)
	}
	if signer.KeyID() != string(g.Keys[0].ID()) {
		t.Fatalf("signer names %s, want the ECDSA lock %s", signer.KeyID(), g.Keys[0].ID())
	}
	raw, err := signer.Sign(dsse.PayloadTypeRelease, []byte(`{"v":1}`))
	if err != nil {
		t.Fatal(err)
	}
	var env dsse.Envelope
	if err := json.Unmarshal(raw, &env); err != nil || len(env.Signatures) != 2 {
		t.Fatalf("envelope %s does not carry two locks", raw)
	}
	locksOfGeneration(t, lockSet(t, g), []string{env.Signatures[0].KeyID, env.Signatures[1].KeyID}, "g1")
	if _, err := signer.Sign("", []byte(`{}`)); err == nil {
		t.Fatal("an empty payload type signed")
	}
}

// @obligation AC-67
// TestAC67TheLockSignerRefusesAGenerationThatIsNotWhole refuses a generation without an id, with one lock, a lock of
// another generation, two of one lock or a missing key.
func TestAC67TheLockSignerRefusesAGenerationThatIsNotWhole(t *testing.T) {
	g, other := lockGeneration(t, "g1"), lockGeneration(t, "g2")
	for name, bad := range map[string]twolock.Generation{
		"no id":              {Keys: g.Keys},
		"one lock":           {ID: "g1", Keys: g.Keys[:1]},
		"another generation": {ID: "g1", Keys: []cryptojob.PrivateKey{g.Keys[0], other.Keys[1]}},
		"two ecdsa":          {ID: "g1", Keys: []cryptojob.PrivateKey{g.Keys[0], g.Keys[0]}},
		"missing key":        {ID: "g1", Keys: []cryptojob.PrivateKey{g.Keys[0], nil}},
	} {
		if _, err := dsse.NewLockSigner(bad); err == nil {
			t.Errorf("%s: a generation that is not whole made a signer", name)
		}
	}
}

type refusedLock struct {
	raw  []byte
	pt   dsse.PayloadType
	want dsse.Code
}

// refusedLockEnvelopes is every envelope the two-lock verifier refuses, beside raw, which g1 signed, and the code.
func refusedLockEnvelopes(t *testing.T, g1, g2 twolock.Generation, raw []byte) map[string]refusedLock {
	t.Helper()
	other := lockSign(t, g2, dsse.PayloadTypeRelease, `{"release":"1.0"}`)
	ecdsaOnly := withSignatures(t, raw, func(s []dsse.Signature) []dsse.Signature { return s[:1] })
	mixed := withSignatures(t, raw, func(s []dsse.Signature) []dsse.Signature {
		var o dsse.Envelope
		_ = json.Unmarshal(other, &o)
		return []dsse.Signature{s[0], o.Signatures[1]}
	})
	var changed dsse.Envelope
	_ = json.Unmarshal(raw, &changed)
	changed.Payload = base64.StdEncoding.EncodeToString([]byte(`{"release":"2.0"}`))
	changedRaw, _ := json.Marshal(changed)
	return map[string]refusedLock{
		"ecdsa only":      {ecdsaOnly, dsse.PayloadTypeRelease, dsse.CodeChangedBytes},
		"two generations": {mixed, dsse.PayloadTypeRelease, dsse.CodeChangedBytes},
		"changed payload": {changedRaw, dsse.PayloadTypeRelease, dsse.CodeChangedBytes},
		"unknown signer": {
			lockSign(t, lockGeneration(t, "g9"), dsse.PayloadTypeRelease, `{}`), dsse.PayloadTypeRelease,
			dsse.CodeWrongKey,
		},
		"wrong payload type": {raw, dsse.PayloadTypeLicence, dsse.CodeWrongPayloadType},
		"not an envelope":    {[]byte("{"), dsse.PayloadTypeRelease, dsse.CodeMalformedEnvelope},
		"payload not json": {
			lockSign(t, g1, dsse.PayloadTypeRelease, `not json`), dsse.PayloadTypeRelease, dsse.CodeMalformedEnvelope,
		},
	}
}

// @obligation AC-67
// TestAC67TheVerifierFollowsTheTwoLockRule proves the DSSE Verifier and VerifyLocks under a two-lock key set pass
// both locks of one generation and name it, and refuse one lock, a lock of another generation, a changed payload, a
// key of an unknown algorithm, a wrong payload type and an unknown signer, whatever the envelope label says.
func TestAC67TheVerifierFollowsTheTwoLockRule(t *testing.T) {
	g1, g2 := lockGeneration(t, "g1"), lockGeneration(t, "g2")
	set := lockSet(t, g1, g2)
	raw := lockSign(t, g1, dsse.PayloadTypeRelease, `{"release":"1.0"}`)
	payload, generation, err := dsse.VerifyLocks(raw, dsse.PayloadTypeRelease, set, lockedAt())
	if err != nil || generation != "g1" || string(payload) != `{"release":"1.0"}` {
		t.Fatalf("both locks gave %q %q %v", payload, generation, err)
	}
	if got, err := dsse.NewVerifierAt(set, nil).Verify(raw, dsse.PayloadTypeRelease); err != nil || len(got) == 0 {
		t.Fatalf("the verifier refused both locks: %v", err)
	}
	for name, c := range refusedLockEnvelopes(t, g1, g2, raw) {
		t.Run(name, func(t *testing.T) {
			_, _, err := dsse.VerifyLocks(c.raw, c.pt, set, lockedAt())
			lockRefused(t, err, c.want)
			_, err = dsse.NewVerifier(set).Verify(c.raw, c.pt)
			lockRefused(t, err, c.want)
		})
	}
}

// @obligation AC-67
// TestAC67AKeyOfAnUnknownAlgorithmRefusesTheEnvelope proves a key record of an algorithm the suite does not know
// refuses the whole envelope it signs (unsupported-key), even beside two good locks.
func TestAC67AKeyOfAnUnknownAlgorithmRefusesTheEnvelope(t *testing.T) {
	g := lockGeneration(t, "g1")
	odd := cryptojob.PublicKey{Algorithm: unknownLock, Generation: "g1", Bytes: []byte("odd key bytes")}
	odd.ID = cryptojob.PublicKeyID(odd.Algorithm, odd.Bytes)
	keys := []dsse.Key{dsse.LockKey(odd)}
	for _, k := range g.Keys {
		keys = append(keys, dsse.LockKey(k.Public()))
	}
	set, err := dsse.NewKeySet(keys...)
	if err != nil {
		t.Fatal(err)
	}
	raw := withSignatures(t, lockSign(t, g, dsse.PayloadTypeRelease, `{}`), func(s []dsse.Signature) []dsse.Signature {
		return append(s, dsse.Signature{KeyID: string(odd.ID), Sig: base64.StdEncoding.EncodeToString([]byte("x"))})
	})
	_, _, err = dsse.VerifyLocks(raw, dsse.PayloadTypeRelease, set, lockedAt())
	lockRefused(t, err, dsse.CodeUnsupportedKey)
	_, _, err = dsse.VerifyBundleAt(sigstoreBundle(t, raw), set, string(dsse.PayloadTypeRelease), lockedAt())
	lockRefused(t, err, dsse.CodeUnsupportedKey)
}

// @obligation AC-67
// TestAC67VerifyBundleNamesTheLocksOfTheGenerationThatPassed proves VerifyBundle under a two-lock set passes only a
// whole generation and returns its locks, and VerifyBundleAt reads key validity against its time.
func TestAC67VerifyBundleNamesTheLocksOfTheGenerationThatPassed(t *testing.T) {
	g := lockGeneration(t, "g1")
	set := lockSet(t, g)
	raw := lockSign(t, g, dsse.PayloadTypeLicence, `{"licence":true}`)
	payload, ids, err := dsse.VerifyBundle(sigstoreBundle(t, raw), set, string(dsse.PayloadTypeLicence))
	if err != nil || len(ids) != 2 || ids[0] != string(g.Keys[0].ID()) || ids[1] != string(g.Keys[1].ID()) ||
		len(payload) == 0 {
		t.Fatalf("both locks gave %v %v", ids, err)
	}
	early := lockedAt().Add(-48 * time.Hour)
	_, _, err = dsse.VerifyBundleAt(sigstoreBundle(t, raw), set, string(dsse.PayloadTypeLicence), early)
	lockRefused(t, err, dsse.CodeChangedBytes)
	one := withSignatures(t, raw, func(s []dsse.Signature) []dsse.Signature { return s[1:] })
	_, _, err = dsse.VerifyBundle(sigstoreBundle(t, one), set, string(dsse.PayloadTypeLicence))
	lockRefused(t, err, dsse.CodeChangedBytes)
}

// @obligation AC-67
// TestAC67TheOneSignatureRuleIsNeverUsedForALongLivedDocument proves VerifyLocks refuses a plain key set, so a
// customer-held key set cannot stand in for the locks, while that set keeps its one-signature check for the
// customer's own signature (C4).
func TestAC67TheOneSignatureRuleIsNeverUsedForALongLivedDocument(t *testing.T) {
	signer, key := newP256(t, "customer")
	plain, err := dsse.NewKeySet(key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := signer.Sign(dsse.PayloadTypeApprovalStatement, []byte(`{"ok":true}`))
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = dsse.VerifyLocks(raw, dsse.PayloadTypeApprovalStatement, plain, lockedAt())
	lockRefused(t, err, dsse.CodeUnsupportedKey)
	_, _, err = dsse.VerifyLocks(raw, dsse.PayloadTypeApprovalStatement, nil, lockedAt())
	lockRefused(t, err, dsse.CodeUnsupportedKey)
	if _, err := dsse.NewVerifier(plain).Verify(raw, dsse.PayloadTypeApprovalStatement); err != nil {
		t.Fatalf("the customer's own one-lock signature was refused: %v", err)
	}
	if _, ok := plain.ByID(cryptojob.KeyID("customer")); ok {
		t.Fatal("a plain key resolved as a lock key")
	}
}

// @obligation AC-67
// TestAC67DSSEKnowsMLDSA65 proves SchemeOfAlgorithm, Fits and VerifyUnder know ml-dsa-65 lock keys and check one
// lock through the signing.longLived job under the key's own algorithm only.
func TestAC67DSSEKnowsMLDSA65(t *testing.T) {
	if s, ok := dsse.SchemeOfAlgorithm("ml-dsa-65"); !ok || s != dsse.SchemeMLDSA65 {
		t.Fatalf("ml-dsa-65 maps to %q %v", s, ok)
	}
	g := lockGeneration(t, "g1")
	mldsaLock := g.Keys[1]
	msg := []byte("one lock")
	sig, err := cryptojob.Sign(suite.JobSignLongLived, mldsaLock, msg)
	if err != nil {
		t.Fatal(err)
	}
	key := dsse.LockKey(mldsaLock.Public())
	if !dsse.VerifyUnder(key, msg, sig.Value) || dsse.VerifyUnder(key, []byte("other"), sig.Value) {
		t.Fatal("VerifyUnder does not check an ml-dsa-65 lock")
	}
	if dsse.VerifyUnder(dsse.Key{ID: key.ID, Scheme: dsse.SchemeECDSAP256SHA256, Public: key.Public}, msg, sig.Value) {
		t.Fatal("a declared scheme other than the key's algorithm verified")
	}
}

// @obligation AC-67
// TestAC67FitsMatchesLockKeysToTheirOwnScheme proves Fits takes a lock key only under its own algorithm's scheme and
// only when its key parses, and no plain key fits ml-dsa-65.
func TestAC67FitsMatchesLockKeysToTheirOwnScheme(t *testing.T) {
	g := lockGeneration(t, "g1")
	ecdsaLock, mldsaLock := g.Keys[0].Public(), g.Keys[1].Public()
	broken := mldsaLock
	broken.Bytes = []byte("short")
	_, customer := newP256(t, "customer")
	for name, fits := range map[string]bool{
		"ml-dsa under ml-dsa-65": dsse.Fits(mldsaLock, dsse.SchemeMLDSA65),
		"ecdsa under ecdsa":      dsse.Fits(ecdsaLock, dsse.SchemeECDSAP256SHA256),
		"ml-dsa under ecdsa":     !dsse.Fits(mldsaLock, dsse.SchemeECDSAP256SHA256),
		"ecdsa under ml-dsa-65":  !dsse.Fits(ecdsaLock, dsse.SchemeMLDSA65),
		"broken ml-dsa":          !dsse.Fits(broken, dsse.SchemeMLDSA65),
		"ml-dsa under rsa":       !dsse.Fits(mldsaLock, dsse.SchemeRSAPSSSHA256),
		"plain key under ml-dsa": !dsse.Fits(customer.Public, dsse.SchemeMLDSA65),
	} {
		if !fits {
			t.Errorf("%s: Fits gave the wrong answer", name)
		}
	}
}

// @obligation AC-67
// TestAC67LockKeySetsAreBuiltOnlyFromWholeKeyRecords proves a two-lock set refuses a key record twolock refuses, an
// empty list, a lock key without a generation or with a keyid or scheme that is not its own, and mixing with plain
// keys.
func TestAC67LockKeySetsAreBuiltOnlyFromWholeKeyRecords(t *testing.T) {
	g := lockGeneration(t, "g1")
	records := g.Records(lockedAt())
	bad := records[0]
	bad.KID = records[1].KID
	if _, err := dsse.LockKeySet([]twolock.KeyRecord{bad}); err == nil {
		t.Fatal("a record whose kid is another key's was trusted")
	}
	if _, err := dsse.LockKeySet(nil); err == nil {
		t.Fatal("an empty record list made a set")
	}
	lock := g.Keys[0].Public()
	noGeneration := lock
	noGeneration.Generation = ""
	_, customer := newP256(t, "customer")
	for name, keys := range map[string][]dsse.Key{
		"no generation": {dsse.LockKey(noGeneration)},
		"other keyid":   {{ID: "other", Scheme: dsse.SchemeECDSAP256SHA256, Public: lock}},
		"other scheme":  {{ID: string(lock.ID), Scheme: dsse.SchemeMLDSA65, Public: lock}},
		"mixed":         {dsse.LockKey(lock), customer},
	} {
		if _, err := dsse.NewKeySet(keys...); err == nil {
			t.Errorf("%s: the key set was built", name)
		}
	}
}
