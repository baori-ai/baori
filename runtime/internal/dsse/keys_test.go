package dsse_test

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

const (
	kitDir      = "../../../packages/contract/conformance/signing"
	kitIndex    = kitDir + "/index.json"
	kitTestKeys = kitDir + "/test-keys.json"
)

// kitKey is one key entry of the signing kit: its keyid, its declared scheme and its PKIX PEM.
type kitKey struct {
	KeyID     string `json:"keyid"`
	Scheme    string `json:"scheme"`
	PublicKey string `json:"public_key"`
}

// kitCase is one case of the signing kit index.
type kitCase struct {
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	PayloadType string   `json:"payload_type"`
	Keys        []string `json:"keys"`
	Verdict     string   `json:"verdict"`
	Code        string   `json:"code"`
	Criteria    string   `json:"criteria"`
	Input       *string  `json:"input"`
	InputParts  []string `json:"input_parts"`
}

type kit struct {
	Keys  map[string]kitKey `json:"keys"`
	Cases []kitCase         `json:"cases"`
}

func readKit(t *testing.T) kit {
	t.Helper()
	data, err := os.ReadFile(kitIndex)
	if err != nil {
		t.Fatalf("reading the signing kit: %v", err)
	}
	var out kit
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("reading the signing kit: %v", err)
	}
	return out
}

// kitEntry turns a kit key into a key entry, or the refusal of an unsupported key.
func kitEntry(t *testing.T, k kit, name string) (dsse.Key, error) {
	t.Helper()
	entry, ok := k.Keys[name]
	if !ok {
		t.Fatalf("the signing kit has no key %q", name)
	}
	return dsse.KeyFromPEM(entry.KeyID, dsse.Scheme(entry.Scheme), []byte(entry.PublicKey))
}

// kitPrivate reads one PKCS8 test key of the kit.
func kitPrivate(t *testing.T, name string) any {
	t.Helper()
	data, err := os.ReadFile(kitTestKeys)
	if err != nil {
		t.Fatalf("reading the kit test keys: %v", err)
	}
	var keys struct {
		PKCS8 map[string]string `json:"pkcs8"`
	}
	if err := json.Unmarshal(data, &keys); err != nil {
		t.Fatalf("reading the kit test keys: %v", err)
	}
	der, err := base64.StdEncoding.DecodeString(keys.PKCS8[name])
	if err != nil {
		t.Fatalf("decoding kit test key %q: %v", name, err)
	}
	key, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		t.Fatalf("parsing kit test key %q: %v", name, err)
	}
	return key
}

func mustKeySet(t *testing.T, keys ...dsse.Key) *dsse.KeySet {
	t.Helper()
	ks, err := dsse.NewKeySet(keys...)
	if err != nil {
		t.Fatalf("building the key set: %v", err)
	}
	return ks
}

// @obligation AC-29
func TestKeyBoundaries(t *testing.T) {
	k := readKit(t)
	for _, name := range []string{"rsa1024", "rsa2047", "p384", "ed25519", "rsa2048-as-ecdsa"} {
		_, err := kitEntry(t, k, name)
		if code := refusalCode(t, err); code != dsse.CodeUnsupportedKey {
			t.Errorf("AC-29 %s: got %q, want unsupported-key", name, code)
		}
	}
	for _, name := range []string{"rsa2048-pkcs1", "rsa2048-pss", "p256-trusted"} {
		key, err := kitEntry(t, k, name)
		if err != nil {
			t.Fatalf("AC-29 %s: got %v, want the key accepted", name, err)
		}
		mustKeySet(t, key)
	}
}

// @obligation AC-29
func TestNewKeySetRefusesKeysThatDoNotFitTheirScheme(t *testing.T) {
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatalf("generating P-384: %v", err)
	}
	edPublic, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generating Ed25519: %v", err)
	}
	_, p256 := newP256(t, "p256")
	rsaKey := kitPrivate(t, "rsa2048-pkcs1")
	rsaPublic := publicOf(t, rsaKey)
	refused := map[string]dsse.Key{
		"P-384":                {ID: "a", Scheme: dsse.SchemeECDSAP256SHA256, Public: &p384.PublicKey},
		"Ed25519":              {ID: "a", Scheme: dsse.SchemeECDSAP256SHA256, Public: edPublic},
		"RSA declared ECDSA":   {ID: "a", Scheme: dsse.SchemeECDSAP256SHA256, Public: rsaPublic},
		"P-256 declared RSA":   {ID: "a", Scheme: dsse.SchemeRSAPSSSHA256, Public: p256.Public},
		"unknown scheme":       {ID: "a", Scheme: "ed25519", Public: p256.Public},
		"empty scheme":         {ID: "a", Public: p256.Public},
		"no public key":        {ID: "a", Scheme: dsse.SchemeECDSAP256SHA256},
		"private key as value": {ID: "a", Scheme: dsse.SchemeRSAPKCS1v15SHA256, Public: rsaKey},
	}
	for name, key := range refused {
		_, err := dsse.NewKeySet(p256, key)
		if code := refusalCode(t, err); code != dsse.CodeUnsupportedKey {
			t.Errorf("%s: got %q, want unsupported-key", name, code)
		}
	}
	_, err = dsse.NewKeySet(p256, p256)
	if code := refusalCode(t, err); code != dsse.CodeUnsupportedKey {
		t.Errorf("a keyid named twice: got %q, want unsupported-key", code)
	}
}

func TestKeyFromPEMRefusesAnythingButOnePublicKey(t *testing.T) {
	k := readKit(t)
	pem := k.Keys["p256-trusted"].PublicKey
	for name, in := range map[string]string{
		"empty":       "",
		"two blocks":  pem + pem,
		"certificate": "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n",
		"bad DER":     "-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n",
	} {
		_, err := dsse.KeyFromPEM("a", dsse.SchemeECDSAP256SHA256, []byte(in))
		if code := refusalCode(t, err); code != dsse.CodeUnsupportedKey {
			t.Errorf("%s: got %q, want unsupported-key", name, code)
		}
	}
}
