package drivertest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// Signer signs images the way baori build and baori ship do: the one cosign simple-signing payload naming the digest,
// byte for byte, and an ECDSA P-256 signature over its SHA-256 in base64 ASN.1 DER.
type Signer struct {
	key cryptojob.PrivateKey
}

// NewSigner makes a signer with a fresh key.
func NewSigner(t T) *Signer {
	t.Helper()
	key, _, err := cryptojob.NewSigningKey(suite.JobSignRequest, cryptojob.AlgECDSAP256, "test", nil)
	if err != nil {
		t.Fatalf("making a signing key: %v", err)
	}
	return &Signer{key: key}
}

// SignerOf makes a signer around an existing key, such as a release generation's ECDSA key.
func SignerOf(key cryptojob.PrivateKey) *Signer { return &Signer{key: key} }

// Public is the key a driver trusts to check this signer's images.
func (s *Signer) Public() cryptojob.PublicKey {
	return s.key.Public()
}

// PublicPEM is the public key as the cosign PEM file a customer configures.
func (s *Signer) PublicPEM(t T) []byte {
	t.Helper()
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: s.Public().Bytes})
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
	signed, err := cryptojob.Sign(suite.JobSignRequest, s.key, body)
	if err != nil {
		t.Fatalf("signing: %v", err)
	}
	return []byte(base64.StdEncoding.EncodeToString(signed.Value))
}

// Digest is the nth release's digest, sha256:<64 hex>.
func Digest(n int) string {
	sum := sha256.Sum256([]byte("release " + strconv.Itoa(n)))
	return "sha256:" + hex.EncodeToString(sum[:])
}
