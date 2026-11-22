package drivertest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// Signer signs images the way baori build and baori ship do: the one cosign simple-signing payload naming the digest,
// byte for byte, and an ECDSA P-256 signature over its SHA-256 in base64 ASN.1 DER.
type Signer struct {
	key *ecdsa.PrivateKey
}

// NewSigner makes a signer with a fresh key.
func NewSigner(t T) *Signer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("making a signing key: %v", err)
	}
	return &Signer{key: key}
}

// Public is the key a driver trusts to check this signer's images.
func (s *Signer) Public() *ecdsa.PublicKey {
	return &s.key.PublicKey
}

// PublicPEM is the public key as the cosign PEM file a customer configures.
func (s *Signer) PublicPEM(t T) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(s.Public())
	if err != nil {
		t.Fatalf("writing the public key: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

type payload struct {
	Critical critical `json:"critical"`
	Optional any      `json:"optional"`
}

type critical struct {
	Identity identity `json:"identity"`
	Image    image    `json:"image"`
	Type     string   `json:"type"`
}

type identity struct {
	Reference string `json:"docker-reference"`
}

type image struct {
	Digest string `json:"docker-manifest-digest"`
}

// Payload is the cosign simple-signing payload naming repository and digest.
func Payload(repository, digest string) []byte {
	document := payload{Critical: critical{
		Identity: identity{Reference: repository}, Image: image{Digest: digest}, Type: imagesig.SimpleSigningType,
	}}
	out, _ := json.Marshal(document)
	return out
}

// Image is a signed image of repository at digest.
func (s *Signer) Image(t T, repository, digest string) drivers.ImageRef {
	t.Helper()
	body := Payload(repository, digest)
	return drivers.ImageRef{
		Repository: repository, Digest: digest, Payload: body, Signature: s.Sign(t, body),
	}
}

// Sign signs body, in base64 ASN.1 DER.
func (s *Signer) Sign(t T, body []byte) []byte {
	t.Helper()
	sum := sha256.Sum256(body)
	der, err := ecdsa.SignASN1(rand.Reader, s.key, sum[:])
	if err != nil {
		t.Fatalf("signing: %v", err)
	}
	return []byte(base64.StdEncoding.EncodeToString(der))
}

// Digest is the nth release's digest, sha256:<64 hex>.
func Digest(n int) string {
	sum := sha256.Sum256([]byte("release " + strconv.Itoa(n)))
	return "sha256:" + hex.EncodeToString(sum[:])
}
