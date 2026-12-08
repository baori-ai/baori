package cryptojob

import (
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

	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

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

func TestFromPublicAcceptsAnECDSAKeyAndRefusesOthers(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := FromPublic(&key.PublicKey, "g1")
	if !ok || got.ID != FromECDSAPublic(&key.PublicKey, "g1").ID || got.Generation != "g1" {
		t.Fatalf("an ecdsa public key was not adapted: %+v %v", got, ok)
	}
	if _, ok := FromPublic("not a key", "g1"); ok {
		t.Fatal("a value that is not an ecdsa public key was accepted")
	}
}
