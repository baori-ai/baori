package cryptojob

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// @obligation AC-7

const (
	aes  = "aes-256-gcm"
	none = "none"
	kx   = KeyID("k1:x")
)

var now = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // fixed test clock

type ring struct {
	current SecretKey
	keys    []SecretKey
	legacy  []SecretKey
}

func (r ring) Current(time.Time) (SecretKey, error) {
	if r.current == nil {
		return nil, ErrKeyNotFound
	}
	return r.current, nil
}

func (r ring) ByID(id KeyID) (SecretKey, error) {
	for _, k := range append([]SecretKey{r.current}, r.keys...) {
		if k != nil && k.ID() == id {
			return k, nil
		}
	}
	return nil, ErrKeyNotFound
}

func (r ring) Legacy() []SecretKey { return r.legacy }

func secret(t *testing.T, id KeyID, alg string) SecretKey {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	k, err := NewSecretKey(id, alg, b)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func signingKey(t *testing.T, job suite.Job, alg string) PrivateKey {
	t.Helper()
	k, private, err := NewSigningKey(job, alg, "g1", nil)
	if err != nil || len(private) == 0 {
		t.Fatalf("NewSigningKey %s: %v", alg, err)
	}
	return k
}

func TestAC7SignAndVerifyEachLongLivedLock(t *testing.T) {
	msg := []byte("a long-lived record")
	for _, alg := range []string{AlgECDSAP256, AlgMLDSA65} {
		k := signingKey(t, suite.JobSignLongLived, alg)
		if k.ID() != PublicKeyID(alg, k.Public().Bytes) || k.Generation() != "g1" || k.Algorithm() != alg {
			t.Fatalf("%s: the key id is not the FR-43 formula", alg)
		}
		sig, err := Sign(suite.JobSignLongLived, k, msg)
		if err != nil || sig.KeyID != k.ID() {
			t.Fatalf("%s: Sign: %v", alg, err)
		}
		if err := Verify(suite.JobSignLongLived, k.Public(), msg, sig); err != nil {
			t.Fatalf("%s: round trip: %v", alg, err)
		}
		refusesBadSignatures(t, k, msg, sig)
	}
}

func refusesBadSignatures(t *testing.T, k PrivateKey, msg []byte, sig Signature) {
	t.Helper()
	alg := k.Algorithm()
	if err := Verify(suite.JobSignLongLived, k.Public(), []byte("another"), sig); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("%s: tampered message: %v", alg, err)
	}
	other := signingKey(t, suite.JobSignLongLived, alg).Public()
	if err := Verify(suite.JobSignLongLived, other, msg, sig); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("%s: wrong key id: %v", alg, err)
	}
	other.ID = k.ID()
	if err := Verify(suite.JobSignLongLived, other, msg, sig); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("%s: wrong key: %v", alg, err)
	}
}

func TestAC7MLDSAPublicKeysAreRawBytes(t *testing.T) {
	k := signingKey(t, suite.JobSignLongLived, AlgMLDSA65)
	if len(k.Public().Bytes) != 1952 {
		t.Fatalf("the ml-dsa-65 public key is %d bytes", len(k.Public().Bytes))
	}
	parsed, err := ParsePublic(AlgMLDSA65, k.Public().Bytes, "g1")
	if err != nil || parsed.ID != k.ID() {
		t.Fatalf("ParsePublic of the raw key: %v", err)
	}
}

func TestAC7KeyOfAnotherAlgorithmIsRefused(t *testing.T) {
	msg := []byte("m")
	ec := signingKey(t, suite.JobSignLongLived, AlgECDSAP256)
	ml := signingKey(t, suite.JobSignLongLived, AlgMLDSA65)
	sig, err := Sign(suite.JobSignLongLived, ec, msg)
	if err != nil {
		t.Fatal(err)
	}
	liar := ec.Public()
	liar.Algorithm = AlgMLDSA65
	if err := Verify(suite.JobSignLongLived, liar, msg, sig); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("an ECDSA key labelled ml-dsa-65 was taken: %v", err)
	}
	if _, err := SignRequest(ml, msg); !errors.Is(err, ErrUnknownAlgorithm) {
		t.Fatalf("the request job signed with ml-dsa-65: %v", err)
	}
	mlSig, err := Sign(suite.JobSignLongLived, ml, msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyRequest(ml.Public(), msg, mlSig); !errors.Is(err, ErrUnknownAlgorithm) {
		t.Fatalf("the request job verified ml-dsa-65: %v", err)
	}
	if _, err := ParsePrivate(AlgMLDSA65, []byte("not a seed"), "g1"); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("ParsePrivate took a bad seed: %v", err)
	}
	if _, _, err := NewSigningKey(suite.JobSignRequest, AlgMLDSA65, "g1", nil); !errors.Is(err, ErrUnknownAlgorithm) {
		t.Fatalf("a request key of ml-dsa-65 was made: %v", err)
	}
}

func TestAC7RequestSignatureWithAnExistingECDSAKey(t *testing.T) {
	raw, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k := FromECDSA(raw, "g1")
	sig, err := SignRequest(k, []byte("GET /x"))
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyRequest(FromECDSAPublic(&raw.PublicKey, "g1"), []byte("GET /x"), sig); err != nil {
		t.Fatalf("request round trip: %v", err)
	}
	if _, err := Sign(suite.JobSeal, k, nil); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("the sealing job signed: %v", err)
	}
	if err := Verify(suite.JobMAC, k.Public(), nil, sig); !errors.Is(err, ErrUnknownAlgorithm) {
		t.Fatalf("the mac job verified: %v", err)
	}
}

func TestAC7StoredPrivateKeyReadsBack(t *testing.T) {
	for _, alg := range []string{AlgECDSAP256, AlgMLDSA65} {
		k, private, err := NewSigningKey(suite.JobSignLongLived, alg, "g2", nil)
		if err != nil {
			t.Fatal(err)
		}
		back, err := ParsePrivate(alg, private, "g2")
		if err != nil || back.ID() != k.ID() || back.Generation() != "g2" {
			t.Fatalf("%s: ParsePrivate: %v", alg, err)
		}
		shown := fmt.Sprintf("%v %+v %#v %s", back, back, back, back)
		js, _ := json.Marshal(back)
		if strings.Contains(shown+string(js), hex.EncodeToString(private)) || !strings.Contains(shown, string(k.ID())) {
			t.Fatalf("%s: printing the key shows more than its id: %s %s", alg, shown, js)
		}
	}
}

func TestAC7SealAndOpenTheTaggedFormat(t *testing.T) {
	k := secret(t, "s1:memory-1", aes)
	r := ring{current: k}
	sealed, err := Seal(r, now, []byte("a memory value"), []byte("tenant/memory/field"))
	if err != nil {
		t.Fatal(err)
	}
	head := append([]byte{0xB5, 0x53, 0x01, 0x01, byte(len("s1:memory-1"))}, "s1:memory-1"...)
	if !bytes.HasPrefix(sealed, head) || len(sealed) != len(head)+12+len("a memory value")+16 {
		t.Fatalf("the sealed value is not FR-47: %x", sealed[:len(head)])
	}
	plaintext, opened, err := Open(r, now, sealed, []byte("tenant/memory/field"))
	if err != nil || string(plaintext) != "a memory value" {
		t.Fatalf("round trip: %v", err)
	}
	if opened != (Opened{CipherID: 1, KeyID: "s1:memory-1"}) {
		t.Fatalf("opened: %+v", opened)
	}
	refusesMovedValues(t, r, k, sealed)
}

func refusesMovedValues(t *testing.T, r ring, k SecretKey, sealed []byte) {
	t.Helper()
	if _, _, err := Open(r, now, sealed, []byte("other/memory/field")); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("a value moved to another field opened: %v", err)
	}
	moved := append([]byte(nil), sealed...)
	moved[len(moved)-1] ^= 1
	if _, _, err := Open(r, now, moved, []byte("tenant/memory/field")); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("a tampered value opened: %v", err)
	}
	newer := ring{current: secret(t, "s1:memory-2", aes), keys: []SecretKey{k}}
	if _, opened, err := Open(newer, now, sealed, []byte("tenant/memory/field")); err != nil || !opened.Stale {
		t.Fatalf("a value under an older key is not stale: %+v %v", opened, err)
	}
	if _, _, err := Open(ring{}, now, sealed, []byte("tenant/memory/field")); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("a value under an unknown key: %v", err)
	}
}

func TestAC7SealRefusesWrongKeys(t *testing.T) {
	ctx := []byte("c")
	cases := map[string]KeyRing{
		"no ring":         nil,
		"no current key":  ring{},
		"a mac key":       ring{current: secret(t, "s1:mac", "hmac-sha256")},
		"a raw key":       ring{current: RawSecret(make([]byte, 32))},
		"a short aes key": ring{current: &secretKey{id: "s1:short", alg: aes, material: make([]byte, 16)}},
		"a bad id":        ring{current: &secretKey{id: "has space", alg: aes, material: make([]byte, 32)}},
		"a foreign key":   ring{current: foreign{}},
	}
	for name, r := range cases {
		if _, err := Seal(r, now, []byte("p"), ctx); err == nil {
			t.Fatalf("Seal took %s", name)
		}
	}
}

type foreign struct{}

func (foreign) ID() KeyID         { return "s1:foreign" }
func (foreign) Algorithm() string { return aes }

func TestAC7UnknownCipherIsRefusedNotGuessed(t *testing.T) {
	k := secret(t, "s1:k", aes)
	r := ring{current: k, legacy: []SecretKey{k}}
	sealed, err := Seal(r, now, []byte("p"), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []byte{0x00, 0xFE, 0x7F} {
		bad := append([]byte(nil), sealed...)
		bad[3] = id
		if _, _, err := Open(r, now, bad, nil); !errors.Is(err, ErrUnknownCipher) {
			t.Fatalf("cipher id %d: %v", id, err)
		}
	}
}

func TestAC7LegacyValuesOpenUntilTheEndDate(t *testing.T) {
	old, k := secret(t, "s1:old", aes), secret(t, "s1:new", aes)
	legacy := legacySeal(t, old.(*secretKey).material, []byte("an old value"), []byte("ctx"))
	r := ring{current: k, legacy: []SecretKey{k, old}}
	plaintext, opened, err := Open(r, now, legacy, []byte("ctx"))
	want := Opened{Legacy: true, KeyID: "s1:old", Stale: true}
	if err != nil || string(plaintext) != "an old value" || opened != want {
		t.Fatalf("legacy open: %+v %v", opened, err)
	}
	if _, _, err := Open(r, now, legacy, []byte("other")); !errors.Is(err, ErrUnknownCipher) {
		t.Fatalf("a legacy value under another context: %v", err)
	}
	after := time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC)
	if _, _, err := Open(r, after, legacy, []byte("ctx")); !errors.Is(err, ErrUnknownCipher) {
		t.Fatalf("a legacy value opened after the end date: %v", err)
	}
}

// legacySeal writes the older untagged form, nonce || ciphertext with the context alone as additional data.
func legacySeal(t *testing.T, key, plaintext, context []byte) []byte {
	t.Helper()
	s, err := suite.Load()
	if err != nil {
		t.Fatal(err)
	}
	d, err := named[interface {
		NonceSize() int
		Seal(key, nonce, plaintext, ad []byte) ([]byte, error)
		Name() string
	}](suite.JobSeal, "", untagged)
	if err != nil || s == nil {
		t.Fatal(err)
	}
	nonce := bytes.Repeat([]byte{9}, d.NonceSize())
	body, err := d.Seal(key, nonce, plaintext, context)
	if err != nil {
		t.Fatal(err)
	}
	return append(nonce, body...)
}

func TestAC7StampsAndKeySplitting(t *testing.T) {
	jefe := RawSecret([]byte("Jefe"))
	want := "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"
	for _, stamp := range []func(SecretKey, []byte) ([]byte, error){MAC, KeyedDigest} {
		out, err := stamp(jefe, []byte("what do ya want for nothing?"))
		if err != nil || hex.EncodeToString(out) != want {
			t.Fatalf("stamp: %x %v", out, err)
		}
		if _, err := stamp(secret(t, "s1:seal", aes), nil); !errors.Is(err, ErrWrongKey) {
			t.Fatalf("a sealing key stamped: %v", err)
		}
		if _, err := stamp(nil, nil); !errors.Is(err, ErrWrongKey) {
			t.Fatalf("a nil key stamped: %v", err)
		}
	}
}

func TestAC7KeySplittingAndDigest(t *testing.T) {
	jefe := RawSecret([]byte("Jefe"))
	derived, err := DeriveKey(secret(t, "s1:held", "hkdf-sha256"), []byte("salt"), "held", 32)
	if err != nil || len(derived) != 32 {
		t.Fatalf("DeriveKey: %v", err)
	}
	if _, err := DeriveKey(jefe, nil, "x", 0); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("DeriveKey took length 0: %v", err)
	}
	sum, err := Digest([]byte("abc"))
	if err != nil || hex.EncodeToString(sum) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("Digest: %x %v", sum, err)
	}
}

func TestAC7NoSuiteRefusesEveryJob(t *testing.T) {
	broken := suiteEngine{suite: func() (*suite.Suite, error) { return nil, errors.New("bad suite") }}
	k := signingKey(t, suite.JobSignLongLived, AlgECDSAP256)
	errs := []error{}
	_, err := broken.sign(suite.JobSignLongLived, k, nil)
	errs = append(errs, err, broken.verify(suite.JobSignLongLived, k.Public(), nil, Signature{KeyID: k.ID()}))
	_, err = broken.seal(ring{}, now, nil, nil)
	errs = append(errs, err)
	_, _, err = broken.open(ring{}, now, nil, nil)
	errs = append(errs, err)
	_, err = broken.mac(suite.JobMAC, RawSecret([]byte("k")), nil)
	errs = append(errs, err)
	_, err = broken.deriveKey(RawSecret([]byte("k")), nil, "", 1)
	errs = append(errs, err)
	_, err = broken.digest(nil)
	errs = append(errs, err)
	_, _, err = broken.newSigningKey(suite.JobSignLongLived, AlgECDSAP256, "g", nil)
	errs = append(errs, err)
	for i, err := range errs {
		var refusal *Refusal
		if !errors.As(err, &refusal) || !errors.Is(err, ErrUnknownAlgorithm) {
			t.Fatalf("job %d did not refuse: %v", i, err)
		}
	}
}

func TestAC7NotBuiltRefusesEveryJob(t *testing.T) {
	saved := jobs
	jobs = notBuilt{}
	t.Cleanup(func() { jobs = saved })
	k := FromECDSA(mustECDSA(t), "g")
	errs := []error{
		Verify(suite.JobSignLongLived, k.Public(), nil, Signature{}), VerifyRequest(k.Public(), nil, Signature{}),
	}
	_, err := SignRequest(k, nil)
	errs = append(errs, err)
	_, err = Seal(ring{}, now, nil, nil)
	errs = append(errs, err)
	_, _, err = Open(ring{}, now, nil, nil)
	errs = append(errs, err)
	_, err = MAC(RawSecret([]byte("k")), nil)
	errs = append(errs, err)
	_, err = DeriveKey(RawSecret([]byte("k")), nil, "", 1)
	errs = append(errs, err)
	_, err = Digest(nil)
	errs = append(errs, err)
	_, _, err = NewSigningKey(suite.JobSignLongLived, AlgECDSAP256, "g", nil)
	errs = append(errs, err)
	_, err = ParsePrivate(AlgECDSAP256, nil, "g")
	errs = append(errs, err)
	for i, err := range errs {
		if !errors.Is(err, ErrNotBuilt) || !strings.HasPrefix(err.Error(), "The ") {
			t.Fatalf("job %d: %v", i, err)
		}
	}
}

func mustECDSA(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	raw, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAC7EveryKeyPrintsOnlyItsIDAndAlgorithm(t *testing.T) {
	ec := FromECDSA(mustECDSA(t), "g")
	ml := signingKey(t, suite.JobSignLongLived, AlgMLDSA65)
	sk := secret(t, "s1:printed", aes)
	for _, k := range []any{ec, ec.Public(), ml, sk, RawSecret([]byte("raw bytes"))} {
		js, err := json.Marshal(k)
		shown := fmt.Sprintf("%v|%+v|%#v|%s|%d", k, k, k, k, k) + string(js)
		if err != nil || !strings.Contains(shown, "key ") || strings.Contains(shown, "raw bytes") {
			t.Fatalf("printed: %s %v", shown, err)
		}
		if g, ok := k.(fmt.GoStringer); !ok || !strings.HasPrefix(g.GoString(), "key ") {
			t.Fatalf("GoString: %T", k)
		}
	}
	if sk.Algorithm() != aes || ec.Generation() != "g" {
		t.Fatal("the key accessors moved")
	}
}

func TestAC7PublicKeysParseByAlgorithm(t *testing.T) {
	ec := FromECDSA(mustECDSA(t), "g")
	block := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: ec.Public().Bytes})
	if k, err := ParsePublicPEM(block, "g"); err != nil || k.ID != ec.ID() {
		t.Fatalf("ParsePublicPEM: %v", err)
	}
	if _, err := ParsePublicPEM([]byte("no pem"), "g"); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("ParsePublicPEM took no PEM: %v", err)
	}
}

func TestAC7PublicKeysOfAnotherKindAreRefused(t *testing.T) {
	ec := FromECDSA(mustECDSA(t), "g")
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&p384.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	for alg, b := range map[string][]byte{AlgECDSAP256: der, AlgMLDSA65: ec.Public().Bytes} {
		if _, err := ParsePublic(alg, b, "g"); !errors.Is(err, ErrWrongKey) {
			t.Fatalf("ParsePublic %s took a wrong key: %v", alg, err)
		}
	}
	if _, err := ParsePublic(AlgECDSAP256, []byte("x"), "g"); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("ParsePublic took bytes that are no key: %v", err)
	}
	if _, err := ParsePublic("rsa", der, "g"); !errors.Is(err, ErrUnknownAlgorithm) {
		t.Fatalf("ParsePublic took rsa: %v", err)
	}
	if _, err := NewSecretKey("", aes, nil); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("NewSecretKey took an empty id: %v", err)
	}
}

// TestAC7AlgorithmWithNoDriverIsRefused runs the jobs under a suite naming algorithms this build has no driver for.
func TestAC7AlgorithmWithNoDriverIsRefused(t *testing.T) {
	odd := &suite.Suite{MAC: none, KeyedDigest: none, KDF: none, Digest: none}
	odd.Sealing.Cipher = none
	odd.Signing.LongLived = []string{none}
	odd.Signing.Request = AlgECDSAP256
	e := suiteEngine{suite: func() (*suite.Suite, error) { return odd, nil }}
	errs := []error{}
	_, _, err := e.newSigningKey(suite.JobSignLongLived, none, "g", nil)
	errs = append(errs, err)
	_, err = e.parsePrivate(none, nil, "g")
	errs = append(errs, err)
	_, err = e.mac(suite.JobMAC, RawSecret([]byte("k")), nil)
	errs = append(errs, err)
	_, err = e.deriveKey(RawSecret([]byte("k")), nil, "", 1)
	errs = append(errs, err)
	_, err = e.digest(nil)
	errs = append(errs, err)
	_, err = e.seal(ring{}, now, nil, nil)
	errs = append(errs, err)
	errs = append(errs, e.verify(suite.JobSignLongLived, PublicKey{ID: kx, Algorithm: none}, nil,
		Signature{KeyID: kx}))
	_, err = e.sign(suite.JobSignLongLived, &driverKey{public: PublicKey{ID: kx, Algorithm: none}}, nil)
	errs = append(errs, err)
	for i, err := range errs {
		if !errors.Is(err, ErrUnknownAlgorithm) {
			t.Fatalf("case %d: %v", i, err)
		}
	}
}

type outsider struct{ PrivateKey }

func TestAC7SigningRefusesKeysItCannotUse(t *testing.T) {
	ec := FromECDSA(mustECDSA(t), "g")
	if _, err := Sign(suite.JobSignLongLived, outsider{ec}, nil); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("a key from outside the package signed: %v", err)
	}
	if _, err := Sign(suite.JobSignLongLived, nil, nil); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("a nil key signed: %v", err)
	}
	bad := &driverKey{material: []byte("not a seed"), public: PublicKey{ID: kx, Algorithm: AlgMLDSA65}}
	if _, err := Sign(suite.JobSignLongLived, bad, nil); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("a bad seed signed: %v", err)
	}
	if _, _, err := NewSigningKey(suite.JobSeal, aes, "g", nil); !errors.Is(err, ErrUnknownAlgorithm) {
		t.Fatalf("the sealing job made a signing key: %v", err)
	}
	if _, _, err := NewSigningKey(suite.JobSignLongLived, AlgMLDSA65, "g", strings.NewReader("short")); err == nil {
		t.Fatal("a short random source made a key")
	}
	if _, err := ParsePrivate(aes, nil, "g"); !errors.Is(err, ErrUnknownAlgorithm) {
		t.Fatalf("ParsePrivate read a sealing key: %v", err)
	}
}

func TestAC7MalformedSealedValues(t *testing.T) {
	k := secret(t, "s1:k", aes)
	r := ring{current: k}
	head := []byte{0xB5, 0x53, 0x01, 0x01}
	noKeyID := append(append([]byte(nil), head...), 0)
	cases := map[string][]byte{
		"nothing":               nil,
		"no key id":             noKeyID,
		"a key id too long":     append(append([]byte(nil), head...), 40, 'a'),
		"a key id with a space": append(append([]byte(nil), head...), 3, 'a', ' ', 'b'),
		"too short for a nonce": append(append([]byte(nil), head...), 4, 's', '1', ':', 'k', 1),
		"a key the ring lacks":  append(append([]byte(nil), head...), 1, 'x', 1, 2, 3, 4, 5, 6),
	}
	for name, sealed := range cases {
		if _, _, err := Open(r, now, sealed, nil); err == nil {
			t.Fatalf("%s opened", name)
		}
	}
	if _, _, err := Open(nil, now, noKeyID, nil); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("a nil ring: %v", err)
	}
	wrongAlg := ring{current: k, keys: []SecretKey{secret(t, "s1:mac", "hmac-sha256")}}
	sealed, err := Seal(ring{current: &secretKey{id: "s1:mac", alg: aes, material: make([]byte, 32)}}, now, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(wrongAlg, now, sealed, nil); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("a mac key opened a sealed value: %v", err)
	}
}
