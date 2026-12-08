package egretpins

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
)

func envFrom(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func derOf(t *testing.T, key *ecdsa.PrivateKey) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(key.Public())
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func records(t *testing.T) string {
	t.Helper()
	g := twolock.Generation{ID: "g1"}
	for _, alg := range twolock.Required() {
		k, _, err := cryptojob.NewSigningKey(suite.JobSignLongLived, alg, g.ID, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		g.Keys = append(g.Keys, k)
	}
	raw, err := json.Marshal(g.Records(time.Now().Add(-time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestTheDocumentAndRootKeysArePinnedUnderTheirScheme(t *testing.T) {
	const documentKey, rootKey = "BAORI_EGRET_" + "DOCUMENT_KEY", "BAORI_EGRET_" + "ROOT_KEY"
	env := map[string]string{
		documentKey: base64.StdEncoding.EncodeToString(derOf(t, newKey(t))),
		rootKey:     base64.StdEncoding.EncodeToString(derOf(t, newKey(t))),
	}
	pinned, err := Pinned(envFrom(env))
	if err != nil || len(pinned.StatementKeys()) != 1 || pinned.StatementKeys()[0].ID != DefaultKid {
		t.Fatalf("got %+v, %v, want the document key pinned under %s", pinned.StatementKeys(), err, DefaultKid)
	}
	env["BAORI_EGRET_DOCUMENT_SCHEME"] = "rsa-pss-sha256"
	if _, err := Pinned(envFrom(env)); err == nil || !strings.Contains(err.Error(), "P-256") {
		t.Fatalf("a P-256 key declaring an RSA scheme gave %v", err)
	}
}

func TestAnUnreadableOrMissingKeyIsRefused(t *testing.T) {
	const documentKey, rootKey = "BAORI_EGRET_" + "DOCUMENT_KEY", "BAORI_EGRET_" + "ROOT_KEY"
	env := map[string]string{documentKey: base64.StdEncoding.EncodeToString([]byte("not a key"))}
	if _, err := Pinned(envFrom(env)); err == nil {
		t.Fatal("a document key that is not a key was pinned")
	}
	env[rootKey] = "not base64!"
	if _, err := Pinned(envFrom(env)); err == nil || !strings.Contains(err.Error(), "not base64") {
		t.Fatalf("an unreadable root key gave %v", err)
	}
	if _, err := Pinned(envFrom(nil)); err == nil || !strings.Contains(err.Error(), "BAORI_EGRET_DOCUMENT_KEY") {
		t.Fatalf("no document key gave %v", err)
	}
}

func TestPublishedKeyRecordsArePinnedByGeneration(t *testing.T) {
	pinned, err := Pinned(envFrom(map[string]string{KeyRecordsSetting: records(t)}))
	if err != nil || !pinned.Locked() || len(pinned.StatementKeys()) != len(twolock.Required()) {
		t.Fatalf("the published records pinned %d keys: %v", len(pinned.StatementKeys()), err)
	}
	for value, want := range map[string]string{"not json": "not a JSON list", "[]": "pinned Egret keys are refused"} {
		if _, err := Pinned(envFrom(map[string]string{KeyRecordsSetting: value})); err == nil ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("%q gave %v", value, err)
		}
	}
	if got := refusalSentence(errors.New("plain")); got != "plain" {
		t.Fatalf("a plain error read as %q", got)
	}
}

func TestTheImageKeyIsTheCosignKeyOrNone(t *testing.T) {
	if key, err := ImageKey(""); err != nil || key.ID != "" {
		t.Fatalf("no image key gave %+v, %v", key, err)
	}
	text := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: derOf(t, newKey(t))}))
	if key, err := ImageKey(text); err != nil || key.ID == "" {
		t.Fatalf("a cosign key gave %+v, %v", key, err)
	}
}
