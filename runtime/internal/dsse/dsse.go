// Package dsse signs and verifies DSSE envelopes with keys the caller trusts. A key entry declares its scheme, and
// only that scheme checks a signature under the key; the envelope never chooses an algorithm. Verify checks the
// payload type and the signature over the exact PAE bytes before any caller reads the payload, and a refused
// envelope never yields its payload bytes.
//
// The payload types, refusal codes and schemes below are the enums of packages/contract/schema/common.json, in its
// order; dsse_test.go fails when a list here differs from common.json by one value or by order. PAE, NewKeySet,
// NewVerifier and NewSigner complete the API beside this file. Keyless Sigstore bundles are checked by the keyless
// package below this one, the only importer of sigstore-go; this package imports neither sigstore-go nor
// runtime/internal/signing.
package dsse

import "crypto"

// PayloadType is the DSSE payload type of one signed document.
type PayloadType string

// The payload types of $defs.payloadType in common.json, one per signed document.
const (
	PayloadTypeRelease              PayloadType = "application/vnd.baori.release.v1+json"
	PayloadTypeTrustPolicy          PayloadType = "application/vnd.baori.trust-policy.v1+json"
	PayloadTypeReceipt              PayloadType = "application/vnd.baori.receipt.v1+json"
	PayloadTypeC9DesiredState       PayloadType = "application/vnd.baori.c9.desired-state.v1+json"
	PayloadTypeC9PermissionSnapshot PayloadType = "application/vnd.baori.c9.permission-snapshot.v1+json"
	PayloadTypeC9CallsList          PayloadType = "application/vnd.baori.c9.calls-list.v1+json"
	PayloadTypeC9SyncCall           PayloadType = "application/vnd.baori.c9.sync-call.v1+json"
	PayloadTypeC9ObservedState      PayloadType = "application/vnd.baori.c9.observed-state.v1+json"
	PayloadTypeC9KeyRotation        PayloadType = "application/vnd.baori.c9.key-rotation.v1+json"
	PayloadTypeC9TrustedRoot        PayloadType = "application/vnd.baori.c9.trusted-root.v1+json"
	PayloadTypeC9IdentityStatement  PayloadType = "application/vnd.baori.c9.identity-statement.v1+json"
	PayloadTypeC9Confirmation       PayloadType = "application/vnd.baori.c9.confirmation.v1+json"
)

// Code names why a signature check refused a document.
type Code string

// The refusal codes of $defs.signatureRefusal in common.json.
const (
	CodeWrongKey           Code = "wrong-key"
	CodeChangedBytes       Code = "changed-bytes"
	CodeWrongPayloadType   Code = "wrong-payload-type"
	CodeTrustedRootExpired Code = "trusted-root-expired"
	CodeTrustedRootOlder   Code = "trusted-root-older"
	CodeIdentityNameOnly   Code = "identity-name-only"
	CodeIdentityMismatch   Code = "identity-mismatch"
	CodeUnsupportedKey     Code = "unsupported-key"
	CodeMalformedEnvelope  Code = "malformed-envelope"
	CodeJWSRefused         Code = "jws-refused"
)

// Scheme is how a trusted key signs. Only the key entry declares it, never the envelope.
type Scheme string

// The schemes of $defs.signatureScheme in common.json.
const (
	// SchemeECDSAP256SHA256 accepts ASN.1 DER and IEEE P1363 signatures.
	SchemeECDSAP256SHA256 Scheme = "ecdsa-p256-sha256"
	// SchemeRSAPKCS1v15SHA256 is RSA PKCS #1 v1.5 over SHA-256.
	SchemeRSAPKCS1v15SHA256 Scheme = "rsa-pkcs1v15-sha256"
	// SchemeRSAPSSSHA256 is RSA PSS over SHA-256 with a salt length equal to the hash length.
	SchemeRSAPSSSHA256 Scheme = "rsa-pss-sha256"
)

// Signature is one DSSE signature: the keyid of a trusted key and the standard base64 signature over the PAE bytes.
type Signature struct {
	KeyID string `json:"keyid"`
	Sig   string `json:"sig"`
}

// Envelope is a DSSE envelope as it travels. Payload is the standard base64 of the exact signed bytes.
type Envelope struct {
	PayloadType string      `json:"payloadType"`
	Payload     string      `json:"payload"`
	Signatures  []Signature `json:"signatures"`
}

// Refusal is the error a signature check returns. Sentence says what to fix and holds no key material, no payload
// bytes and no internal path.
type Refusal struct {
	Code     Code
	Sentence string
}

// Error returns the sentence.
func (r *Refusal) Error() string {
	return r.Sentence
}

// Key is one trusted public key: its id, the scheme it declares and the key itself. Only a P-256 ECDSA key or an RSA
// key of at least 2048 bits whose type fits the declared scheme is trusted.
type Key struct {
	ID     string
	Scheme Scheme
	Public crypto.PublicKey
}

// KeySet is the set of trusted keys by id. NewKeySet builds it and refuses an unsupported key.
type KeySet struct {
	keys map[string]Key
}

// Verifier checks an envelope against what the caller expects. Verify returns the exact payload bytes only after the
// payload type and a signature under a trusted key pass, or a *Refusal.
type Verifier interface {
	Verify(raw []byte, want PayloadType) ([]byte, error)
}

// Signer signs a payload under one key. Sign returns the envelope JSON.
type Signer interface {
	KeyID() string
	Sign(pt PayloadType, payload []byte) ([]byte, error)
}
