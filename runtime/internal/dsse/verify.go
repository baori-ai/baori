package dsse

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"math/big"
	"strings"
	"time"
)

// p1363Len is the length of a P-256 ECDSA signature in IEEE P1363 form: r and s as 32-byte big-endian integers.
const p1363Len = 64

// Refuse returns the refusal for a code with its fixed sentence. The sentence says the fix and never holds a key,
// payload bytes, a path or any other value read from the input, so a refusal can be shown and logged as it is.
func Refuse(code Code) *Refusal {
	return &Refusal{Code: code, Sentence: sentence(code)}
}

func sentence(code Code) string {
	sentences := map[Code]string{
		CodeWrongKey: "The signature names no trusted key; " +
			"sign with a key in the trusted key set or add its key entry first.",
		CodeChangedBytes: "The signature does not match the signed bytes under the key declared scheme; " +
			"sign the exact bytes again with that key.",
		CodeWrongPayloadType: "The envelope carries another payload type than this document expects; " +
			"sign it with the payload type of this document.",
		CodeTrustedRootExpired: "The trusted root in force has expired or cannot be read; " +
			"install a newer trusted root through a release or a trusted-root document.",
		CodeTrustedRootOlder: "The offered trusted root is not newer than the one in force or is not signed under it; " +
			"offer a root with a higher serial signed by a key the root in force names.",
		CodeIdentityNameOnly: "The keyless signer matches only by name; " +
			"pin and match the source repository and owner identifiers (Fulcio 1.15 and 1.17).",
		CodeIdentityMismatch: "The keyless signer is not the pinned identity; " +
			"sign from the pinned issuer and workflow or update the pin.",
		CodeUnsupportedKey: "The key is not supported; " +
			"use a P-256 key or an RSA key of at least 2048 bits whose declared scheme fits it.",
		CodeMalformedEnvelope: "The input is not a DSSE envelope; " +
			"send JSON with payloadType, base64 payload and at least one signature.",
		CodeJWSRefused: "A compact JWS is no longer accepted; update the sender to sign a DSSE envelope.",
	}
	if text, ok := sentences[code]; ok {
		return text
	}
	return "The signature check refused the document; send a DSSE envelope signed by a trusted key."
}

// NewVerifier returns the verifier for a key set. A nil key set trusts no key, so every envelope is wrong-key.
func NewVerifier(ks *KeySet) Verifier {
	return &verifier{keys: ks}
}

type verifier struct {
	keys *KeySet
}

// Verify checks, in this order: the shape (malformed-envelope, jws-refused), the payload type (wrong-payload-type),
// the signatures over the exact PAE bytes (wrong-key when no keyid names a trusted key, else changed-bytes), and only
// then that the verified payload is JSON (malformed-envelope). It returns the exact payload bytes, or a *Refusal and
// no bytes.
func (v *verifier) Verify(raw []byte, want PayloadType) ([]byte, error) {
	env, refusal := parseEnvelope(raw)
	if refusal != nil {
		return nil, refusal
	}
	if env.payloadType != string(want) {
		return nil, Refuse(CodeWrongPayloadType)
	}
	if refusal := v.checkSignatures(env); refusal != nil {
		return nil, refusal
	}
	if !json.Valid(env.payload) {
		return nil, Refuse(CodeMalformedEnvelope)
	}
	return env.payload, nil
}

func (v *verifier) checkSignatures(env *parsed) *Refusal {
	signed := PAE(env.payloadType, env.payload)
	named := false
	for _, one := range env.signatures {
		key, ok := v.keys.lookup(one.keyID)
		if !ok {
			continue
		}
		named = true
		if verifyUnder(key, signed, one.sig) {
			return nil
		}
	}
	if named {
		return Refuse(CodeChangedBytes)
	}
	return Refuse(CodeWrongKey)
}

// VerifyUnder verifies a signature over data under the key's declared scheme only; nothing in the data or the
// signature can choose another algorithm.
func VerifyUnder(key Key, data, sig []byte) bool {
	return verifyUnder(key, data, sig)
}

func verifyUnder(key Key, data, sig []byte) bool {
	if !Fits(key.Public, key.Scheme) {
		return false
	}
	digest := sha256.Sum256(data)
	switch key.Scheme {
	case SchemeECDSAP256SHA256:
		public, _ := key.Public.(*ecdsa.PublicKey)
		return verifyECDSA(public, digest[:], sig)
	case SchemeRSAPKCS1v15SHA256:
		public, _ := key.Public.(*rsa.PublicKey)
		return rsa.VerifyPKCS1v15(public, crypto.SHA256, digest[:], sig) == nil
	case SchemeRSAPSSSHA256:
		public, _ := key.Public.(*rsa.PublicKey)
		opts := &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256}
		return rsa.VerifyPSS(public, crypto.SHA256, digest[:], sig, opts) == nil
	}
	return false
}

// verifyECDSA accepts an ASN.1 DER signature, and a 64-byte IEEE P1363 one.
func verifyECDSA(public *ecdsa.PublicKey, digest, sig []byte) bool {
	if ecdsa.VerifyASN1(public, digest, sig) {
		return true
	}
	if len(sig) != p1363Len {
		return false
	}
	r := new(big.Int).SetBytes(sig[:p1363Len/2])
	s := new(big.Int).SetBytes(sig[p1363Len/2:])
	return ecdsa.Verify(public, digest, r, s)
}

// Audit is what one audit line records of a refusal: the code, the document type, the keyid the envelope named and
// the time. It holds no payload, no key material and no path.
type Audit struct {
	Code         Code   `json:"code"`
	DocumentType string `json:"document_type"`
	KeyID        string `json:"keyid"`
	At           string `json:"at"`
}

// maxAuditField bounds each audit field, so a crafted keyid cannot flood the log.
const maxAuditField = 128

// AuditLine is the JSON audit line of one refusal, so refusals can be counted by reason. The document type and keyid
// are reduced to printable id characters.
func AuditLine(r *Refusal, documentType, keyID string, at time.Time) string {
	line, err := json.Marshal(Audit{
		Code:         r.Code,
		DocumentType: printable(documentType),
		KeyID:        printable(keyID),
		At:           at.UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return `{"code":"` + string(r.Code) + `"}`
	}
	return string(line)
}

func printable(value string) string {
	var b strings.Builder
	for _, r := range value {
		if b.Len() >= maxAuditField {
			break
		}
		if isBase64URL(r) || strings.ContainsRune(".:+/", r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
