package egret

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"os"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	regAllowed    = "allowed"
	digestABC     = "sha256:abc"
	kidEgret1     = "egret-1"
	envProduction = "production"
	enrolCode     = "enrol-code"
	egretAddr     = "https://egret.example"
	keyEgretAddr  = "BAORI_EGRET_ADDR"
	keyConnState  = "BAORI_CONNECTOR_STATE"
	nameGuard     = "guard"
	tokenDesired  = "desired-token"
	tokenSnapshot = "snapshot-token"
	tokenABC      = "a.b.c"
	keyContract   = "contract_version"
)

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time {
	return c.now
}

func (c fixedClock) Sleep(_ context.Context, _ time.Duration) error {
	return nil
}

func writeFile(path, body string) error {
	return os.WriteFile(path, []byte(body), 0o600)
}

func pkixBase64(t *testing.T, public crypto.PublicKey) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatalf("marshalling a key: %v", err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("making a key: %v", err)
	}
	return key
}

type docClaims struct {
	signing.Window
	IssuedAt int64  `json:"iat"`
	Body     string `json:"body,omitempty"`
}

func signDoc(t *testing.T, key *ecdsa.PrivateKey, kid string, issued time.Time, now time.Time) string {
	t.Helper()
	claims := docClaims{
		Window:   signing.Window{Expires: now.Add(time.Hour).Unix(), NotBefore: now.Add(-time.Hour).Unix()},
		IssuedAt: issued.Unix(),
	}
	token, err := signing.SignJWT(key, kid, claims)
	if err != nil {
		t.Fatalf("signing a document: %v", err)
	}
	return token
}

func pinnedOf(root, doc *ecdsa.PrivateKey, kid string) Pinned {
	return NewPinned(root.Public(), map[string]crypto.PublicKey{kid: doc.Public()})
}
