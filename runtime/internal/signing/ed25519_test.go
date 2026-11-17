package signing_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

const highLevelPEMBody = "MCowBQYDK2VwAyEAi2HR1srL4o18O8BRa7gVJY7G7bupbN3H9AwJrHCDiOg="

const ghlBody = `{"type":"ContactCreate","locationId":"loc-1","id":"c-1","webhookId":"wh-1"}`

func ed25519Pair(t *testing.T) (ed25519.PrivateKey, []byte) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return private, der
}

func ed25519Request(private ed25519.PrivateKey, key string) signing.Request {
	header := http.Header{}
	header.Set(signing.Ed25519SignatureHeader, base64.StdEncoding.EncodeToString(ed25519.Sign(private, []byte(ghlBody))))
	return signing.Request{
		Scheme: signing.SchemeEd25519, Secret: key, Header: header, Body: []byte(ghlBody),
		Now: time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC),
	}
}

func TestAC20AnEd25519SignatureOverTheRawBodyVerifiesUnderAPEMOrBase64Key(t *testing.T) {
	private, der := ed25519Pair(t)
	written := map[string]string{
		"base64": base64.StdEncoding.EncodeToString(der),
		"pem":    string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
	}
	for name, key := range written {
		r := ed25519Request(private, key)
		if err := signing.Verify(r); err != nil {
			t.Fatalf("a %s key: %v", name, err)
		}
		r.Now = r.Now.Add(365 * 24 * time.Hour)
		if err := signing.Verify(r); err != nil {
			t.Fatalf("no timestamp is signed, so no clock refuses it: %v", err)
		}
	}
}

func TestAC20AnEd25519DeliveryIsRefusedOnAnyChangeOrAMissingHeader(t *testing.T) {
	private, der := ed25519Pair(t)
	other, otherDER := ed25519Pair(t)
	r := ed25519Request(private, base64.StdEncoding.EncodeToString(der))
	cases := map[string]func(signing.Request) signing.Request{
		"an edited body": func(c signing.Request) signing.Request { c.Body = append(c.Body, ' '); return c },
		"another key": func(c signing.Request) signing.Request {
			c.Secret = base64.StdEncoding.EncodeToString(otherDER)
			return c
		},
		"another signer":  func(c signing.Request) signing.Request { return ed25519Request(other, c.Secret) },
		"a key not read":  func(c signing.Request) signing.Request { c.Secret = "not a key"; return c },
		"no key":          func(c signing.Request) signing.Request { c.Secret = ""; return c },
		"another scheme":  func(c signing.Request) signing.Request { c.Scheme = signing.SchemeHMAC; return c },
		"a short base64":  func(c signing.Request) signing.Request { return withGHLSignature(c, "c2hvcnQ=") },
		"not base64":      func(c signing.Request) signing.Request { return withGHLSignature(c, "%%%") },
		"no signature":    func(c signing.Request) signing.Request { return withGHLSignature(c, "") },
		"legacy RSA only": legacyRSAOnly,
	}
	for name, change := range cases {
		refused(t, change(r), name)
	}
}

func withGHLSignature(r signing.Request, value string) signing.Request {
	r.Header = r.Header.Clone()
	r.Header.Set(signing.Ed25519SignatureHeader, value)
	return r
}

func legacyRSAOnly(r signing.Request) signing.Request {
	r.Header = http.Header{"X-Wh-Signature": {r.Header.Get(signing.Ed25519SignatureHeader)}}
	return r
}

func TestAC20HighLevelsPublishedKeyIsReadAndNoOtherKindOfKeyIs(t *testing.T) {
	if key, ok := signing.PublicKey(highLevelPEMBody); !ok || len(key) != ed25519.PublicKeySize {
		t.Fatal("HighLevel's published key must read as an Ed25519 public key")
	}
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&rsaKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"an RSA key":      base64.StdEncoding.EncodeToString(der),
		"an RSA PEM":      string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
		"a raw key":       base64.StdEncoding.EncodeToString(make([]byte, ed25519.PublicKeySize)),
		"no key at all":   "",
		"a broken base64": "abc",
	} {
		if _, ok := signing.PublicKey(text); ok {
			t.Errorf("%s was read as an Ed25519 key", name)
		}
	}
}
