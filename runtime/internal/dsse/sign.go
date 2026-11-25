package dsse

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
)

// NewSigner returns a signer for a private key under its declared scheme. The key may live in hardware behind
// crypto.Signer. A key whose public half does not fit the scheme is unsupported-key.
func NewSigner(id string, scheme Scheme, key crypto.Signer) (Signer, error) {
	if key == nil || !Fits(key.Public(), scheme) {
		return nil, Refuse(CodeUnsupportedKey)
	}
	return &signer{id: id, scheme: scheme, key: key}, nil
}

type signer struct {
	id     string
	scheme Scheme
	key    crypto.Signer
}

// KeyID returns the keyid every signature of this signer names.
func (s *signer) KeyID() string {
	return s.id
}

// Sign signs the PAE bytes of the exact payload and returns the envelope JSON. ECDSA signatures are ASN.1 DER.
func (s *signer) Sign(pt PayloadType, payload []byte) ([]byte, error) {
	if pt == "" {
		return nil, errors.New("name the payload type of the document to sign")
	}
	digest := sha256.Sum256(PAE(string(pt), payload))
	var opts crypto.SignerOpts = crypto.SHA256
	if s.scheme == SchemeRSAPSSSHA256 {
		opts = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256}
	}
	sig, err := s.key.Sign(rand.Reader, digest[:], opts)
	if err != nil {
		return nil, errors.New("the signing key could not sign; check that the key is present and unlocked")
	}
	return json.Marshal(Envelope{
		PayloadType: string(pt),
		Payload:     base64.StdEncoding.EncodeToString(payload),
		Signatures:  []Signature{{KeyID: s.id, Sig: base64.StdEncoding.EncodeToString(sig)}},
	})
}
