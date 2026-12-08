package cryptojob

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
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
