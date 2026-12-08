package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

func TestAnUnnamedRefusalIsAMalformedEnvelope(t *testing.T) {
	w := httptest.NewRecorder()
	refuse(w, errors.New("other"))
	var body map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusUnauthorized || body[keyCode] != string(dsse.CodeMalformedEnvelope) {
		t.Fatalf("got %d %v, want 401 malformed-envelope", w.Code, body)
	}
}

func TestAStandInThatCannotStartExitsOne(t *testing.T) {
	if code := runMain(nil, lookup(nil), func(*http.Server) error { return nil }); code != 1 {
		t.Fatalf("got exit %d, want 1", code)
	}
}

func TestAConfirmedKeyThatDoesNotReadEnrolsNothing(t *testing.T) {
	env, _ := standInEnv(t)
	now := time.Now()
	for name, public := range map[string]string{"not base64": "%%%", "not a key": "AAAA"} {
		stand, err := newStandIn(lookup(env), time.Now)
		if err != nil {
			t.Fatal(err)
		}
		code := stand.registry.Issue(stand.environment, now)
		if err := stand.registry.Redeem(stand.environment, code, public, now); err != nil {
			t.Fatal(err)
		}
		if err := stand.registry.Confirm(stand.environment, "a", "b", "a", "b", now); err != nil {
			t.Fatal(err)
		}
		if stand.connectorKey() != nil {
			t.Errorf("%s: a key that does not read was enrolled", name)
		}
	}
}

// @obligation UE-35
// TestAStandInWithAKeyOtherThanP256StartsNothing proves the statement signer refuses a document key that is not a P-256
// key, so a stand-in built with another curve never serves a statement, and a stand-in whose serve succeeds exits zero.
func TestAStandInWithAKeyOtherThanP256StartsNothing(t *testing.T) {
	wrong, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(wrong)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := documentKeyOf(base64.StdEncoding.EncodeToString(der)); err == nil {
		t.Fatal("a P-384 document key was taken for the statement signer")
	}
	if _, err := newDocuments(nil, "production", time.Now); err == nil {
		t.Fatal("no statement key made a statement signer")
	}
	env, _ := standInEnv(t)
	cert, key, _ := tlsPair(t)
	env["BAORI_STANDIN_TLS_CERT"], env[keyTLSKey] = cert, key
	served := runMain(nil, lookup(env), func(*http.Server) error { return nil })
	if served != 0 {
		t.Fatalf("a stand-in that serves exited %d, want 0", served)
	}
}
