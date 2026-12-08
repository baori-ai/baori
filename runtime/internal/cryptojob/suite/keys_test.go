package suite_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

func TestKeyIDsFollowTheFormula(t *testing.T) {
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	k := cryptojob.FromECDSA(ec, "g1")
	pub := k.Public()
	sum := sha256.Sum256(append([]byte("ecdsa-p256-sha256\x00"), pub.Bytes...))
	if want := cryptojob.KeyID("k1:" + hex.EncodeToString(sum[:16])); k.ID() != want || pub.ID != want {
		t.Errorf("key id %s, want %s", k.ID(), want)
	}
	if k.Algorithm() != cryptojob.AlgECDSAP256 || k.Generation() != "g1" {
		t.Errorf("algorithm or generation wrong: %s", k)
	}
	block := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub.Bytes})
	if parsed, err := cryptojob.ParsePublicPEM(block, "g1"); err != nil || parsed.ID != pub.ID {
		t.Errorf("ParsePublicPEM: %v", err)
	}
}

func printsMaterial(shown any) bool {
	text, _ := json.Marshal(shown)
	for _, out := range []string{fmt.Sprint(shown), fmt.Sprintf("%#v", shown), fmt.Sprintf("%+v", shown), string(text)} {
		if strings.Contains(out, "0123") || strings.Contains(out, "derived") || strings.Contains(out, "D:") {
			return true
		}
	}
	return false
}

func TestKeysPrintOnlyTheirIDAndAlgorithm(t *testing.T) {
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	k := cryptojob.FromECDSA(ec, "g1")
	secret, err := cryptojob.NewSecretKey(secretID, aesGCM, []byte("0123456789abcdef0123456789abcdef"))
	if err != nil || secret.ID() != secretID || secret.Algorithm() != aesGCM {
		t.Fatalf("NewSecretKey: %v", err)
	}
	raw := cryptojob.RawSecret([]byte("derived"))
	stored := keystore.Key{Entry: keystore.Entry{ID: secretID, Algorithm: aesGCM}}
	for _, shown := range []any{k, k.Public(), secret, raw, stored} {
		if printsMaterial(shown) {
			t.Errorf("a key printed material: %s", shown)
		}
	}
	if fmt.Sprint(secret) != "key s1:abc (aes-256-gcm)" || fmt.Sprint(raw) != "key raw (raw)" {
		t.Errorf("printed %s and %s", secret, raw)
	}
}

func TestParsePublicRefusesWrongKeys(t *testing.T) {
	junk := []byte("not a key")
	for name, err := range map[string]error{
		"pem":     func() error { _, err := cryptojob.ParsePublicPEM([]byte("x"), "g1"); return err }(),
		"ecdsa":   func() error { _, err := cryptojob.ParsePublic(cryptojob.AlgECDSAP256, junk, "g1"); return err }(),
		"ml-dsa":  func() error { _, err := cryptojob.ParsePublic(cryptojob.AlgMLDSA65, junk, "g1"); return err }(),
		"unknown": func() error { _, err := cryptojob.ParsePublic("rsa", junk, "g1"); return err }(),
		"long id": func() error {
			_, err := cryptojob.NewSecretKey(cryptojob.KeyID(strings.Repeat("a", 33)), "x", nil)
			return err
		}(),
	} {
		var refusal *cryptojob.Refusal
		if !errors.As(err, &refusal) {
			t.Errorf("%s: got %v, want a Refusal", name, err)
		}
	}
	p384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&p384.PublicKey)
	if _, err := cryptojob.ParsePublic(cryptojob.AlgECDSAP256, der, "g1"); !errors.Is(err, cryptojob.ErrWrongKey) {
		t.Errorf("a P-384 key must be refused: %v", err)
	}
	k, err := cryptojob.ParsePublic(cryptojob.AlgMLDSA65, make([]byte, 1952), "g2")
	if err != nil || k.Algorithm != cryptojob.AlgMLDSA65 {
		t.Errorf("a 1952-byte ML-DSA-65 key must parse: %v", err)
	}
}

func TestEveryJobRunsOnTheRealDrivers(t *testing.T) {
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	k := cryptojob.FromECDSA(ec, "g1")
	raw := cryptojob.RawSecret(nil)
	_, sign := cryptojob.Sign(suite.JobSignLongLived, k, nil)
	_, signRequest := cryptojob.SignRequest(k, nil)
	_, seal := cryptojob.Seal(nil, time.Now(), nil, nil)
	_, _, open := cryptojob.Open(nil, time.Now(), nil, nil)
	_, mac := cryptojob.MAC(raw, nil)
	_, keyed := cryptojob.KeyedDigest(raw, nil)
	_, derive := cryptojob.DeriveKey(raw, nil, "", 32)
	_, digest := cryptojob.Digest(nil)
	_, _, newKey := cryptojob.NewSigningKey(suite.JobSignLongLived, cryptojob.AlgMLDSA65, "g1", rand.Reader)
	_, parse := cryptojob.ParsePrivate(cryptojob.AlgMLDSA65, nil, "g1")
	verify := cryptojob.Verify(suite.JobSignLongLived, k.Public(), nil, cryptojob.Signature{})
	verifyRequest := cryptojob.VerifyRequest(k.Public(), nil, cryptojob.Signature{})
	for i, err := range []error{
		sign, verify, signRequest, verifyRequest, seal, open, mac, keyed, derive, digest, newKey, parse,
	} {
		if errors.Is(err, cryptojob.ErrNotBuilt) {
			t.Errorf("job %d still answers the not-built stub: %v", i, err)
		}
		if err != nil && !strings.HasPrefix(err.Error(), "The ") {
			t.Errorf("job %d: %q is not one sentence naming the job", i, err)
		}
	}
	named := &cryptojob.Refusal{
		Job: suite.JobSeal, KeyID: secretID, Reason: "open it with the right key", Err: cryptojob.ErrWrongKey,
	}
	if named.Error() != "The sealing job refused key s1:abc: open it with the right key." {
		t.Errorf("refusal sentence = %q", named.Error())
	}
}

func TestAKeyIsGatedByItsAnnounceTime(t *testing.T) {
	now := time.Now()
	later := now.Add(time.Hour)
	key := keystore.Key{Entry: keystore.Entry{ID: secretID, Algorithm: aesGCM, AnnounceAt: &later}}
	if _, err := key.Signer(now); !errors.Is(err, keystore.ErrNotAnnounced) {
		t.Errorf("Signer before announce: %v", err)
	}
	if _, err := key.Secret(now, false); !errors.Is(err, keystore.ErrNotAnnounced) {
		t.Errorf("Secret for sealing before announce: %v", err)
	}
	if s, err := key.Secret(now, true); err != nil || s.ID() != secretID {
		t.Errorf("Secret for opening before announce: %v", err)
	}
	if _, err := key.Signer(later); errors.Is(err, keystore.ErrNotAnnounced) {
		t.Errorf("Signer after announce is still gated: %v", err)
	}
}
