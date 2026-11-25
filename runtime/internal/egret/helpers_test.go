package egret

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

const (
	regAllowed    = "allowed"
	digestABC     = "sha256:abc"
	kidEgret1     = "egret-1"
	kidEgret2     = "egret-2"
	envProduction = "production"
	enrolCode     = "enrol-code"
	egretAddr     = "https://egret.example"
	keyEgretAddr  = "BAORI_EGRET_ADDR"
	keyConnState  = "BAORI_CONNECTOR_STATE"
	nameGuard     = "guard"
	heldDesired   = `{"payloadType":"desired"}`
	heldSnapshot  = `{"payloadType":"snapshot"}`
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
	Freshness
	Body string `json:"body,omitempty"`
}

// freshAt is the freshness of a document issued at a time, living thirty minutes, with a fresh nonce.
func freshAt(issued time.Time, seq int64) Freshness {
	return NewFreshness(issued, 30*time.Minute, seq)
}

// signEnv signs a document as a DSSE envelope under a P-256 key and key id.
func signEnv(t *testing.T, key *ecdsa.PrivateKey, kid string, pt dsse.PayloadType, document any) string {
	t.Helper()
	signer, err := dsse.NewSigner(kid, dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatalf("making a signer: %v", err)
	}
	envelope, err := SignDocument(signer, pt, document)
	if err != nil {
		t.Fatalf("signing a document: %v", err)
	}
	return string(envelope)
}

// signDoc signs a desired-state envelope issued at a time with a sequence.
func signDoc(t *testing.T, key *ecdsa.PrivateKey, kid string, issued time.Time, seq int64) string {
	t.Helper()
	return signEnv(t, key, kid, dsse.PayloadTypeC9DesiredState, docClaims{Freshness: freshAt(issued, seq)})
}

// compactJWS is a well-formed compact JWS of three base64url parts, as an old peer still sends.
func compactJWS() string {
	return strings.Join([]string{
		"eyJhbGciOiJFUzI1NiIsImtpZCI6ImVncmV0LTEifQ", "eyJjb250cmFjdF92ZXJzaW9uIjoiMSJ9", "c2lnbmF0dXJl",
	}, ".")
}

func codeOf(err error) string {
	var refusal Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	return ""
}

func pinnedOf(root, doc *ecdsa.PrivateKey, kid string) Pinned {
	return NewPinned(root.Public(), map[string]crypto.PublicKey{kid: doc.Public()})
}

func pkixDER(t *testing.T, public crypto.PublicKey) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatalf("marshalling a key: %v", err)
	}
	return der
}

// syncBodyOf reads the payload of a sync-call envelope a test recorded, without checking its signature.
func syncBodyOf(t *testing.T, raw []byte) SyncBody {
	t.Helper()
	var envelope dsse.Envelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("the sync call is not an envelope: %v", err)
	}
	if envelope.PayloadType != string(dsse.PayloadTypeC9SyncCall) {
		t.Fatalf("got payload type %q, want the sync-call type", envelope.PayloadType)
	}
	payload, _ := base64.StdEncoding.DecodeString(envelope.Payload)
	var body SyncBody
	if err := json.Unmarshal(payload, &body); err != nil {
		t.Fatalf("the sync body did not decode: %v", err)
	}
	return body
}
