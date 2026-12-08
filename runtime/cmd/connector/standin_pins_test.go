package main

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/connector/egretpins"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// composeVar is one ${NAME:-default} reference of a compose value.
var composeVar = regexp.MustCompile(`\$\{([A-Z0-9_]+):-([^}]*)\}`)

// composeEnv is a service's environment in docker/compose.yaml, each ${NAME:-default} resolved from given, else its
// default, as compose resolves it for the proof.
func composeEnv(t *testing.T, service string, given map[string]string) map[string]string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("..", "..", "..", "docker", "compose.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	for _, line := range environmentLines(string(text), service) {
		name, value, _ := strings.Cut(line, ": ")
		env[name] = composeVar.ReplaceAllStringFunc(strings.Trim(value, "'"), func(ref string) string {
			parts := composeVar.FindStringSubmatch(ref)
			if v, ok := given[parts[1]]; ok {
				return v
			}
			return parts[2]
		})
	}
	if len(env) == 0 {
		t.Fatalf("docker/compose.yaml has no environment for %s", service)
	}
	return env
}

// environmentLines is the NAME: value lines of one service's environment block, comments left out.
func environmentLines(text, service string) []string {
	var lines []string
	inService, inEnv := false, false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " "))
		switch {
		case indent == 2 && strings.HasSuffix(line, ":"):
			inService, inEnv = trimmed == service+":", false
		case inService && indent == 4:
			inEnv = trimmed == "environment:"
		case inEnv && indent == 6 && !strings.HasPrefix(trimmed, "#"):
			lines = append(lines, trimmed)
		}
	}
	return lines
}

// withSecrets points each /run/secrets file a compose value names at a file holding the proof's secret of that name.
func withSecrets(t *testing.T, env map[string]string, secrets map[string]string) func(string) string {
	t.Helper()
	dir := t.TempDir()
	for name, value := range env {
		secret, ok := strings.CutPrefix(value, "/run/secrets/")
		if !ok {
			continue
		}
		path := filepath.Join(dir, secret)
		if err := os.WriteFile(path, []byte(secrets[secret]), 0o600); err != nil {
			t.Fatal(err)
		}
		env[name] = path
	}
	return func(key string) string { return env[key] }
}

// composeStatementSide is what the compose proof gives each side of the Egret statement: the stand-in's environment
// and the connector's pinned Egret keys, both from the keys the proof hands out run through docker/compose.yaml.
func composeStatementSide(t *testing.T) (map[string]string, egret.Pinned) {
	t.Helper()
	keys, err := newStandInKeys()
	if err != nil {
		t.Fatal(err)
	}
	given := map[string]string{}
	for _, pair := range keys.env() {
		name, value, _ := strings.Cut(pair, "=")
		given[name] = value
	}
	standIn := composeEnv(t, "stand-in-egret", given)
	if standIn["BAORI_STANDIN_DOCUMENT_KEY"] != keys.documentKey || standIn["BAORI_STANDIN_LOCK_KEY"] != keys.lockKey {
		t.Fatal("compose does not hand the stand-in the statement key and its ML-DSA-65 lock")
	}
	connector := withSecrets(t, composeEnv(t, "connector", given),
		map[string]string{"egret_document_key": keys.documentDER})
	pinned, err := egretpins.Pinned(connector)
	if err != nil || !pinned.Locked() {
		t.Fatalf("the compose connector does not pin Egret's key records: %v", err)
	}
	return standIn, pinned
}

// statementUnder is a stand-in statement signed by signer.
func statementUnder(t *testing.T, signer dsse.Signer, now time.Time) string {
	t.Helper()
	statement := egret.EgretStatement{Freshness: egret.NewFreshness(now, egret.MaxLifetime, 1)}
	raw, err := egret.SignDocument(signer, dsse.PayloadTypeC9EgretStatement, statement)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestComposeHandsTheStandInAndTheConnectorOneStatementGeneration guards the compose proof's Egret statement: the
// stand-in signs under both locks of its generation, so the connector must pin that generation's key records, not
// the one document key under egret-1. The keys the proof hands out, run through docker/compose.yaml, give a stand-in
// whose two-lock statement the connector accepts.
func TestComposeHandsTheStandInAndTheConnectorOneStatementGeneration(t *testing.T) {
	standIn, pinned := composeStatementSide(t)
	signer, err := dsse.NewLockSigner(standInGeneration(t, standIn))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	raw := statementUnder(t, signer, now)
	if _, err := egret.VerifyDocument(pinned, dsse.PayloadTypeC9EgretStatement, raw, now, nil); err != nil {
		t.Fatalf("the compose connector refused the stand-in's two-lock statement: %v", err)
	}
}

// TestComposeConnectorRefusesAStandInStatementUnderOneLock keeps the bar: the compose connector pins Egret's lasting
// key by both locks, so a statement under the ECDSA lock alone is refused.
func TestComposeConnectorRefusesAStandInStatementUnderOneLock(t *testing.T) {
	standIn, pinned := composeStatementSide(t)
	document := ecdsaOf(t, standIn)
	kid := string(cryptojob.FromECDSAPublic(&document.PublicKey, "").ID)
	one, err := dsse.NewSigner(kid, dsse.SchemeECDSAP256SHA256, document)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	raw := statementUnder(t, one, now)
	if _, err := egret.VerifyDocument(pinned, dsse.PayloadTypeC9EgretStatement, raw, now, nil); err == nil {
		t.Fatal("the compose connector accepted a statement under one lock")
	}
}

// standInGeneration loads the stand-in's two locks from its compose environment, as the stand-in loads them.
func standInGeneration(t *testing.T, env map[string]string) twolock.Generation {
	t.Helper()
	document := ecdsaOf(t, env)
	lock := cryptojob.FromECDSA(document, string(cryptojob.FromECDSAPublic(&document.PublicKey, "").ID))
	private, err := base64.StdEncoding.DecodeString(env["BAORI_STANDIN_LOCK_KEY"])
	if err != nil {
		t.Fatal(err)
	}
	pq, err := cryptojob.ParsePrivate(cryptojob.AlgMLDSA65, private, lock.Generation())
	if err != nil {
		t.Fatal(err)
	}
	return twolock.Generation{ID: lock.Generation(), Keys: []cryptojob.PrivateKey{lock, pq}}
}

func ecdsaOf(t *testing.T, env map[string]string) *ecdsa.PrivateKey {
	t.Helper()
	der, err := base64.StdEncoding.DecodeString(env["BAORI_STANDIN_DOCUMENT_KEY"])
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		t.Fatal(err)
	}
	document, ok := key.(*ecdsa.PrivateKey)
	if !ok {
		t.Fatal("the stand-in document key is not an ECDSA key")
	}
	return document
}
