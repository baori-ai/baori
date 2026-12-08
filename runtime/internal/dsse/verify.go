package dsse

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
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

// NewVerifier returns the verifier for a key set. A nil key set trusts no key, so every envelope is wrong-key. Under a
// two-lock key set (see LockKeySet) the verifier follows the two-lock rule at the time of each check.
func NewVerifier(ks *KeySet) Verifier {
	return &verifier{keys: ks, now: time.Now}
}

// NewVerifierAt is NewVerifier with the clock a two-lock check reads key validity against.
func NewVerifierAt(ks *KeySet, now func() time.Time) Verifier {
	if now == nil {
		now = time.Now
	}
	return &verifier{keys: ks, now: now}
}

type verifier struct {
	keys *KeySet
	now  func() time.Time
}

// Verify checks, in this order: the shape (malformed-envelope, jws-refused), the payload type (wrong-payload-type),
// the signatures over the exact PAE bytes (wrong-key when no keyid names a trusted key, else changed-bytes), and only
// then that the verified payload is JSON (malformed-envelope). It returns the exact payload bytes, or a *Refusal and
// no bytes. Under a plain key set one valid signature of a trusted key passes (a customer-held key, C4); under a
// two-lock key set only a whole generation passes, as in VerifyLocks.
func (v *verifier) Verify(raw []byte, want PayloadType) ([]byte, error) {
	if v.keys.locked() {
		payload, _, err := VerifyLocks(raw, want, v.keys, v.now())
		return payload, err
	}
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

// VerifyLocks checks a long-lived document by the two-lock rule (FR-49, D170) under a two-lock key set at now, in the
// order Verify keeps: shape, payload type, the locks over the exact PAE bytes, then that the payload is JSON. The
// locks required are the verifier's own suite signing.longLived; each key's algorithm and generation come from its
// key record, never from the envelope or its label. It returns the payload and the generation that passed. A plain
// key set is unsupported-key, so the one-signature rule is never used for a long-lived document; a key of an
// algorithm the suite does not know is unsupported-key; no whole generation is wrong-key when no keyid names a key
// of the set, else changed-bytes.
func VerifyLocks(raw []byte, want PayloadType, ks *KeySet, now time.Time) ([]byte, string, error) {
	if !ks.locked() {
		return nil, "", Refuse(CodeUnsupportedKey)
	}
	env, refusal := parseEnvelope(raw)
	if refusal != nil {
		return nil, "", refusal
	}
	if env.payloadType != string(want) {
		return nil, "", Refuse(CodeWrongPayloadType)
	}
	generation, _, refusal := checkLocks(env, ks, now)
	if refusal != nil {
		return nil, "", refusal
	}
	if !json.Valid(env.payload) {
		return nil, "", Refuse(CodeMalformedEnvelope)
	}
	return env.payload, generation, nil
}

// checkLocks runs the two-lock rule of cryptojob/twolock over an envelope's signatures and gives the generation that
// passed and the distinct keyids of its locks, in envelope order.
func checkLocks(env *parsed, ks *KeySet, now time.Time) (string, []string, *Refusal) {
	sigs := make([]cryptojob.Signature, 0, len(env.signatures))
	named := false
	for _, one := range env.signatures {
		if _, ok := ks.ByID(cryptojob.KeyID(one.keyID)); ok {
			named = true
		}
		sigs = append(sigs, cryptojob.Signature{KeyID: cryptojob.KeyID(one.keyID), Value: one.sig})
	}
	generation, err := twolock.Verify(ks, PAE(env.payloadType, env.payload), sigs, now)
	switch {
	case errors.Is(err, cryptojob.ErrUnknownAlgorithm):
		return "", nil, Refuse(CodeUnsupportedKey)
	case err != nil && named:
		return "", nil, Refuse(CodeChangedBytes)
	case err != nil:
		return "", nil, Refuse(CodeWrongKey)
	}
	return generation, lockIDs(env, ks, generation), nil
}

// lockIDs is the distinct keyids of the generation's locks, in envelope order.
func lockIDs(env *parsed, ks *KeySet, generation string) []string {
	required := twolock.Required()
	var keyIDs []string
	for _, one := range env.signatures {
		k, ok := ks.ByID(cryptojob.KeyID(one.keyID))
		if ok && k.Generation == generation && slices.Contains(required, k.Algorithm) &&
			!slices.Contains(keyIDs, one.keyID) {
			keyIDs = append(keyIDs, one.keyID)
		}
	}
	return keyIDs
}

// VerifyUnder verifies a signature over data under the key's declared scheme only; nothing in the data or the
// signature can choose another algorithm. It checks one signature: under a lock key (ecdsa-p256-sha256 or ml-dsa-65)
// it checks that one lock through the signing.longLived job, and a long-lived document passes only when VerifyLocks
// or VerifyBundle under a two-lock set finds every lock of one generation.
func VerifyUnder(key Key, data, sig []byte) bool {
	return verifyUnder(key, data, sig)
}

func verifyUnder(key Key, data, sig []byte) bool {
	if !Fits(key.Public, key.Scheme) {
		return false
	}
	if lock, ok := key.Public.(cryptojob.PublicKey); ok {
		return cryptojob.Verify(suite.JobSignLongLived, lock, data, cryptojob.Signature{KeyID: lock.ID, Value: sig}) == nil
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
	case SchemeMLDSA65: // only a lock key fits ml-dsa-65, and it is checked above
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
