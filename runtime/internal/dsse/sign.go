package dsse

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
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

// NewLockSigner returns the signer of a long-lived document (FR-11, FR-48): every envelope it signs carries one
// signature entry per lock of the suite's signing.longLived, each naming its key id, all from generation g. A
// generation that is not whole (a lock missing, two keys of one lock, a key of another generation or of an algorithm
// the suite does not sign long-lived documents with) is unsupported-key.
func NewLockSigner(g twolock.Generation) (Signer, error) {
	required := twolock.Required()
	if g.ID == "" || len(required) == 0 || len(g.Keys) != len(required) {
		return nil, Refuse(CodeUnsupportedKey)
	}
	seen := make([]string, 0, len(g.Keys))
	for _, k := range g.Keys {
		if k == nil || k.Generation() != g.ID || !slices.Contains(required, k.Algorithm()) ||
			slices.Contains(seen, k.Algorithm()) {
			return nil, Refuse(CodeUnsupportedKey)
		}
		seen = append(seen, k.Algorithm())
	}
	return &lockSigner{generation: g, first: required[0]}, nil
}

type lockSigner struct {
	generation twolock.Generation
	first      string
}

// KeyID returns the key id of the generation's first lock in suite order (the ECDSA P-256 lock), so a reader that
// names one signer key still finds it. Every signature of the envelope names its own key id.
func (s *lockSigner) KeyID() string {
	for _, k := range s.generation.Keys {
		if k.Algorithm() == s.first {
			return string(k.ID())
		}
	}
	return ""
}

// Sign signs the PAE bytes of the exact payload with every lock of the generation and returns the envelope JSON.
func (s *lockSigner) Sign(pt PayloadType, payload []byte) ([]byte, error) {
	if pt == "" {
		return nil, errors.New("name the payload type of the document to sign")
	}
	env, err := twolock.SignEnvelope(s.generation, string(pt), payload)
	if err != nil {
		return nil, errors.New("the signing keys could not sign; check that every lock key of the generation is present")
	}
	return env, nil
}
