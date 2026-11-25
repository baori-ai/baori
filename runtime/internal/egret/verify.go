package egret

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// rootKeyID is the key id the root key is pinned under when it is given as a bare public key.
const rootKeyID = "egret-root"

// Pinned is the set of Egret keys a document is checked against: the document keys, each with the scheme its key
// entry declares, and the root key that alone may sign a rotation of the set. The set changes by no other means.
type Pinned struct {
	keys []dsse.Key
	root *dsse.Key
}

// NewPinnedKeys returns a pinned set over the document key entries and the root key entry, which may be nil. A key
// that is not supported, or a key id named twice, refuses the set with the dsse code.
func NewPinnedKeys(root *dsse.Key, keys ...dsse.Key) (Pinned, error) {
	if _, err := dsse.NewKeySet(keys...); err != nil {
		return Pinned{}, signatureRefusal(err)
	}
	if root != nil {
		if _, err := dsse.NewKeySet(*root); err != nil {
			return Pinned{}, signatureRefusal(err)
		}
	}
	return Pinned{keys: slices.Clone(keys), root: root}, nil
}

// NewPinned returns a pinned set over P-256 document keys by key id and a P-256 root key, each declaring
// ecdsa-p256-sha256. Any other key is left out of the set, so a document under it is refused.
func NewPinned(root crypto.PublicKey, keys map[string]crypto.PublicKey) Pinned {
	pinned := Pinned{}
	for _, kid := range sortedKeys(keys) {
		if isP256(keys[kid]) {
			pinned.keys = append(pinned.keys, dsse.Key{ID: kid, Scheme: dsse.SchemeECDSAP256SHA256, Public: keys[kid]})
		}
	}
	if isP256(root) {
		pinned.root = &dsse.Key{ID: rootKeyID, Scheme: dsse.SchemeECDSAP256SHA256, Public: root}
	}
	return pinned
}

func isP256(public crypto.PublicKey) bool {
	key, ok := public.(*ecdsa.PublicKey)
	return ok && key.Curve == elliptic.P256()
}

func sortedKeys(keys map[string]crypto.PublicKey) []string {
	ids := make([]string, 0, len(keys))
	for kid := range keys {
		ids = append(ids, kid)
	}
	slices.Sort(ids)
	return ids
}

// Verified is a document whose signature passed: its exact payload bytes, the payload type it was verified under, the
// key id of the pinned key that signed it and the freshness it carries.
type Verified struct {
	Payload []byte
	Type    dsse.PayloadType
	KeyID   string
	Fresh   Freshness
}

// VerifyDocument checks one signed C9 document, in this order: the DSSE envelope's payload type and signature under a
// pinned key through dsse.Verifier (a compact JWS is jws-refused, and any signature failure reports its dsse code),
// then the shape (document-shape: freshness that does not read, or a payload into does not hold without an unknown
// field), then the window with 60 seconds of skew and the lifetime of the payload type (document-window). Nothing
// reads the payload before the signature passes. When into is not nil it is filled from the payload. Replay and
// sequence are the Ledger's checks, made after this one.
func VerifyDocument(pinned Pinned, pt dsse.PayloadType, raw string, now time.Time, into any) (Verified, error) {
	return verifyUnder(pinned.keys, pt, raw, now, into)
}

// VerifyKept checks a signed document this runtime accepted before and kept on disk, read again after a restart: the
// payload type, the signature under a pinned key and the shape, in VerifyDocument's order, but not the window. Its
// expiry and freshness were checked when it was accepted, so a kept document holds after a restart exactly as it holds
// while the runtime runs; its sequence still orders it against any newer one.
func VerifyKept(pinned Pinned, pt dsse.PayloadType, raw string, into any) (Verified, error) {
	return verifyShape(pinned.keys, pt, raw, into)
}

func verifyUnder(keys []dsse.Key, pt dsse.PayloadType, raw string, now time.Time, into any) (Verified, error) {
	verified, err := verifyShape(keys, pt, raw, into)
	if err != nil {
		return Verified{}, err
	}
	if err := verified.Fresh.Within(now, LifetimeOf(pt)); err != nil {
		return Verified{}, err
	}
	return verified, nil
}

func verifyShape(keys []dsse.Key, pt dsse.PayloadType, raw string, into any) (Verified, error) {
	set, err := dsse.NewKeySet(keys...)
	if err != nil {
		return Verified{}, signatureRefusal(err)
	}
	payload, err := dsse.NewVerifier(set).Verify([]byte(raw), pt)
	if err != nil {
		return Verified{}, signatureRefusal(err)
	}
	verified := Verified{Payload: payload, Type: pt, KeyID: signerOf(keys, pt, raw)}
	if json.Unmarshal(payload, &verified.Fresh) != nil || !verified.Fresh.shaped() {
		return Verified{}, ErrShape
	}
	if into != nil && strictDecode(payload, into) != nil {
		return Verified{}, ErrShape
	}
	return verified, nil
}

// signerOf names the pinned key that signed an envelope the full set already accepted, by verifying it under each key
// alone through dsse.Verifier, so the sequence is kept per signer.
func signerOf(keys []dsse.Key, pt dsse.PayloadType, raw string) string {
	for _, key := range keys {
		one, err := dsse.NewKeySet(key)
		if err != nil {
			continue
		}
		if _, err := dsse.NewVerifier(one).Verify([]byte(raw), pt); err == nil {
			return key.ID
		}
	}
	return ""
}

func strictDecode(payload []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	return decoder.Decode(into)
}

// signatureRefusal turns a dsse refusal into the connector's named refusal carrying the dsse code, so a signature
// failure is counted under Signature by its own reason.
func signatureRefusal(err error) error {
	var refusal *dsse.Refusal
	if errors.As(err, &refusal) {
		return Refusal{Code: string(refusal.Code)}
	}
	return Refusal{Code: string(dsse.CodeMalformedEnvelope)}
}

// IsSignatureCode says whether a refusal code is one of the dsse signature codes.
func IsSignatureCode(code string) bool {
	return slices.Contains(signatureCodes(), dsse.Code(code))
}

func signatureCodes() []dsse.Code {
	return []dsse.Code{
		dsse.CodeWrongKey, dsse.CodeChangedBytes, dsse.CodeWrongPayloadType, dsse.CodeTrustedRootExpired,
		dsse.CodeTrustedRootOlder, dsse.CodeIdentityNameOnly, dsse.CodeIdentityMismatch, dsse.CodeUnsupportedKey,
		dsse.CodeMalformedEnvelope, dsse.CodeJWSRefused,
	}
}

// KeyRotation is the signed rotation of the pinned document keys: the new key entries, each declaring its scheme. It
// is the key-rotation.json shape.
type KeyRotation struct {
	Keys []KeyEntry `json:"keys"`
	Freshness
	ContractVersion string `json:"contract_version"`
}

// KeyEntry is one trusted key as a document carries it: its id, the scheme it declares and its SPKI PEM. It is
// $defs.keyEntry of common.json.
type KeyEntry struct {
	KeyID     string `json:"keyid"`
	Scheme    string `json:"scheme"`
	PublicKey string `json:"public_key"`
}

// maxRotationKeys is the most document keys one rotation may pin.
const maxRotationKeys = 8

// Rotate returns the pinned set a key-rotation envelope names, when it is signed by the root key alone, in its window,
// and its sequence is above the last rotation applied. A rotation signed by any other key, out of its window, not
// newer than the last applied, or naming an unsupported key is refused and the set is unchanged, so an old rotation
// cannot reinstate a retired document key. It gives the new set and the rotation's sequence.
func (p Pinned) Rotate(raw string, now time.Time, last int64) (Pinned, int64, error) {
	if p.root == nil {
		return Pinned{}, 0, Refusal{Code: string(dsse.CodeWrongKey)}
	}
	var rotation KeyRotation
	verified, err := verifyUnder([]dsse.Key{*p.root}, dsse.PayloadTypeC9KeyRotation, raw, now, &rotation)
	if err != nil {
		return Pinned{}, 0, err
	}
	if verified.Fresh.Sequence <= last {
		return Pinned{}, 0, ErrOlder
	}
	if rotation.ContractVersion != ContractVersion || len(rotation.Keys) == 0 || len(rotation.Keys) > maxRotationKeys {
		return Pinned{}, 0, ErrShape
	}
	keys := make([]dsse.Key, 0, len(rotation.Keys))
	for _, entry := range rotation.Keys {
		key, err := dsse.KeyFromPEM(entry.KeyID, dsse.Scheme(entry.Scheme), []byte(entry.PublicKey))
		if err != nil {
			return Pinned{}, 0, signatureRefusal(err)
		}
		keys = append(keys, key)
	}
	rotated, err := NewPinnedKeys(p.root, keys...)
	if err != nil {
		return Pinned{}, 0, err
	}
	return rotated, verified.Fresh.Sequence, nil
}

// Sentence says what to fix for a refusal, holding no value the refusal was about. A compact JWS tells the operator to
// update, since this release accepts DSSE envelopes alone.
func (r Refusal) Sentence() string {
	if r.Code == string(dsse.CodeJWSRefused) {
		return "A compact JWS is no longer accepted; update the connector and Egret to a release that signs DSSE " +
			"envelopes, then sync again."
	}
	if IsSignatureCode(r.Code) {
		return dsse.Refuse(dsse.Code(r.Code)).Sentence
	}
	sentences := map[string]string{
		ErrWindow.Code:          "The document is outside its window; check both clocks and send a document issued now.",
		ErrReplay.Code:          "The document was seen before; send a new document with a fresh nonce.",
		ErrOlder.Code:           "The document is not newer than the last applied; send one with a higher sequence.",
		ErrShape.Code:           "The document does not have its schema shape; send the shape of its schema version.",
		ErrContractVersion.Code: "The other side speaks another contract version; update the older side.",
		ErrRootUnreadable.Code: "The trusted root this connector saved does not read; restore the connector's state " +
			"file from a backup or enrol the connector again, then sync again.",
	}
	if text, ok := sentences[r.Code]; ok {
		return text
	}
	return "The connector refused this; see the reason code in the connector log."
}
