package signing_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	airtableHeader = "X-Airtable-Content-MAC"
	airtableText   = "fixture-airtable-mac-\x00\xff-planted-17"
	airtableBody   = `{"base":{"id":"appFixture000001"},"webhook":{"id":"achFixture000001"},` +
		`"timestamp":"2026-11-17T09:00:00.000Z"}`
)

func airtableMAC(key []byte, body string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(body))
	return "hmac-sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func airtablePing(secret, value string, decoded bool) signing.Request {
	sent := http.Header{}
	if value != "" {
		sent.Set(airtableHeader, value)
	}
	return signing.Request{
		Scheme: signing.SchemeHMAC, Secret: secret, Header: sent, Body: []byte(airtableBody),
		Now: time.Unix(1763370000, 0),
		Headers: signing.Headers{
			Signature: airtableHeader, Encoding: signing.EncodingHex, Prefix: "hmac-sha256=", Unstamped: true,
			SecretBase64: decoded,
		},
	}
}

func TestAC20TheHMACSchemeKeysAirtablesPingWithTheDecodedMacSecret(t *testing.T) {
	secret := base64.StdEncoding.EncodeToString([]byte(airtableText))
	good := airtableMAC([]byte(airtableText), airtableBody)
	if err := signing.Verify(airtablePing(secret, good, true)); err != nil {
		t.Fatalf("a valid Airtable MAC was refused: %v", err)
	}
	for why, r := range map[string]signing.Request{
		"a wrong key":           airtablePing(secret, airtableMAC([]byte("fake-x"), airtableBody), true),
		"an absent MAC":         airtablePing(secret, "", true),
		"an altered body":       airtablePing(secret, airtableMAC([]byte(airtableText), "{}"), true),
		"no prefix":             airtablePing(secret, good[len("hmac-sha256="):], true),
		"the secret undecoded":  airtablePing(secret, good, false),
		"a secret not base64":   airtablePing("not base64 !", good, true),
		"keyed with the base64": airtablePing(secret, airtableMAC([]byte(secret), airtableBody), true),
	} {
		refused(t, r, why)
	}
}

func TestAC20AnUndecodedSecretStillKeysTheHMACAsItIs(t *testing.T) {
	plain := "fixture-plain-key"
	if err := signing.Verify(airtablePing(plain, airtableMAC([]byte(plain), airtableBody), false)); err != nil {
		t.Fatalf("a route naming no secret encoding must key with the text as it is: %v", err)
	}
}
