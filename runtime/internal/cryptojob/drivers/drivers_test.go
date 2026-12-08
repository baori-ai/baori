package drivers_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/drivers"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/drivers/drivertest"
)

// @obligation AC-7

// TestAC7EveryDriverPassesTheHarness runs the shared harness on every release driver, found through the registry.
func TestAC7EveryDriverPassesTheHarness(t *testing.T) {
	ec, ml := drivers.ECDSAP256{}, drivers.MLDSA65{}
	others := map[string]driver.SignDriver{ec.Name(): ml, ml.Name(): ec}
	for _, name := range []string{
		"ecdsa-p256-sha256", "ml-dsa-65", "aes-256-gcm", "aes-256-gcm-untagged", "hmac-sha256", "hkdf-sha256", "sha256",
	} {
		d, ok := driver.Lookup(name)
		if !ok {
			t.Fatalf("%s is not registered", name)
		}
		t.Run(name, func(t *testing.T) { drivertest.Run(t, d, others[name]) })
	}
}

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestAC7DriversMatchTheirStandards checks published test vectors: RFC 4231 case 2, RFC 5869 case 1 and the
// FIPS 180-2 "abc" digest.
func TestAC7DriversMatchTheirStandards(t *testing.T) {
	mac := drivers.HMACSHA256{}.MAC([]byte("Jefe"), []byte("what do ya want for nothing?"))
	if want := "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"; hex.EncodeToString(mac) != want {
		t.Fatalf("hmac-sha256 RFC 4231 case 2: %x", mac)
	}
	okm, err := drivers.HKDFSHA256{}.Derive(unhex(t, "0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b"),
		unhex(t, "000102030405060708090a0b0c"), string(unhex(t, "f0f1f2f3f4f5f6f7f8f9")), 42)
	want := "3cb25f25faacd57a90434f64d0362f2a2d2d0a90cf1a5a4c5db02d56ecc4c5bf34007208d5b887185865"
	if err != nil || hex.EncodeToString(okm) != want {
		t.Fatalf("hkdf-sha256 RFC 5869 case 1: %x %v", okm, err)
	}
	sum := drivers.SHA256{}.Digest([]byte("abc"))
	if hex.EncodeToString(sum) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("sha256 abc: %x", sum)
	}
	for _, n := range []int{0, 255*32 + 1} {
		if _, err := (drivers.HKDFSHA256{}).Derive([]byte("s"), nil, "", n); err == nil {
			t.Fatalf("hkdf-sha256 took length %d", n)
		}
	}
}

// TestAC7MLDSAIsPureWithAnEmptyContext checks the FIPS 204 sizes and that the signature is pure ML-DSA-65 under an
// empty context: it verifies with no context and fails under any other.
func TestAC7MLDSAIsPureWithAnEmptyContext(t *testing.T) {
	d := drivers.MLDSA65{}
	seed := bytes.Repeat([]byte{7}, 32)
	private, public, err := d.NewKey(bytes.NewReader(seed))
	if err != nil || !bytes.Equal(private, seed) || len(public) != mldsa.MLDSA65PublicKeySize {
		t.Fatalf("ml-dsa-65 key: %d bytes, %v", len(public), err)
	}
	sig, err := d.Sign(private, []byte("m"))
	if err != nil || len(sig) != mldsa.MLDSA65SignatureSize {
		t.Fatalf("ml-dsa-65 signature: %d bytes, %v", len(sig), err)
	}
	pk, err := mldsa.NewPublicKey(mldsa.MLDSA65(), public)
	if err != nil {
		t.Fatal(err)
	}
	if mldsa.Verify(pk, []byte("m"), sig, nil) != nil {
		t.Fatal("the signature does not verify as pure ML-DSA-65 with no context")
	}
	if mldsa.Verify(pk, []byte("m"), sig, &mldsa.Options{Context: "baori"}) == nil {
		t.Fatal("the signature verified under a non-empty context")
	}
}

func TestAC7MLDSANeedsAFullSeed(t *testing.T) {
	seed := bytes.Repeat([]byte{7}, 32)
	_, public, err := (drivers.MLDSA65{}).NewKey(bytes.NewReader(seed))
	again, errPublic := (drivers.MLDSA65{}).Public(seed)
	if err != nil || errPublic != nil || !bytes.Equal(again, public) {
		t.Fatalf("Public of the seed: %v %v", err, errPublic)
	}
	if _, _, err := (drivers.MLDSA65{}).NewKey(bytes.NewReader([]byte{1})); err == nil {
		t.Fatal("a short seed reader made a key")
	}
	if _, _, err := (drivers.MLDSA65{}).NewKey(nil); err != nil {
		t.Fatalf("the default random source: %v", err)
	}
}

// TestAC7ECDSAEncodingsRoundTrip checks the PKCS#8 and SPKI encodings the key store keeps.
func TestAC7ECDSAEncodingsRoundTrip(t *testing.T) {
	d := drivers.ECDSAP256{}
	private, public, err := d.NewKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := d.Public(private); err != nil || !bytes.Equal(again, public) {
		t.Fatalf("Public of the PKCS#8 key: %v", err)
	}
	if _, err := d.Public([]byte("not a key")); err == nil {
		t.Fatal("Public took bytes that are no key")
	}
	if _, err := (drivers.MLDSA65{}).Public([]byte("short")); err == nil {
		t.Fatal("ml-dsa-65 Public took a short seed")
	}
}

// TestAC7SealCipherIDs pins the never-reused cipher ids of crypto/sealed-format.md.
func TestAC7SealCipherIDs(t *testing.T) {
	if (drivers.AESGCM{}).CipherID() != 0x01 || (drivers.AESGCMUntagged{}).CipherID() != 0x00 {
		t.Fatal("the cipher ids moved")
	}
	if _, err := (drivers.AESGCM{}).Seal(make([]byte, 32), make([]byte, 8), nil, nil); err == nil {
		t.Fatal("aes-256-gcm took an 8-byte nonce")
	}
}

type named string

func (n named) Name() string { return string(n) }

// TestAC7RegistryRefusesADuplicate checks Register, Lookup and Registered.
func TestAC7RegistryRefusesADuplicate(t *testing.T) {
	if !driver.Registered("ml-dsa-65") || driver.Registered("swap-drill") {
		t.Fatal("Registered does not match the release drivers")
	}
	if _, ok := driver.Lookup("rsa"); ok {
		t.Fatal("Lookup found an unregistered name")
	}
	driver.Register(named("drivers-test-only"))
	for _, d := range []driver.Driver{named("drivers-test-only"), named(""), nil} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("Register took %v", d)
				}
			}()
			driver.Register(d)
		}()
	}
}

// TestAC7SignDriversRefuseKeysOfAnotherCurve gives the ECDSA driver a P-384 key and the ML-DSA driver bad seeds.
func TestAC7SignDriversRefuseKeysOfAnotherCurve(t *testing.T) {
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	private, err := x509.MarshalPKCS8PrivateKey(p384)
	if err != nil {
		t.Fatal(err)
	}
	public, err := x509.MarshalPKIXPublicKey(&p384.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	d := drivers.ECDSAP256{}
	if _, err := d.Sign(private, []byte("m")); err == nil {
		t.Fatal("ecdsa-p256-sha256 signed with a P-384 key")
	}
	if _, err := d.Public(private); err == nil || d.Fits(public) {
		t.Fatal("ecdsa-p256-sha256 took a P-384 key")
	}
	if _, err := (drivers.MLDSA65{}).Sign([]byte("short"), []byte("m")); err == nil {
		t.Fatal("ml-dsa-65 signed with a short seed")
	}
}
