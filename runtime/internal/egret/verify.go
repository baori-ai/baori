package egret

import (
	"bytes"
	"crypto"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// rootKeyID is the key id the root key is pinned under when it is given as a bare public key.
const rootKeyID = "egret-root"

// Pinned is the set of Egret keys a document is checked against: the document keys, each with the scheme its key
// entry declares, and the root key that alone may sign a rotation of the set. The set changes by no other means.
type Pinned struct {
	keys    []dsse.Key
	root    *dsse.Key
	retired []retiredKey
}

// retiredKey is a statement key a rotation replaced: it still verifies a statement issued before until, and none after.
type retiredKey struct {
	keys  []dsse.Key
	until time.Time
}

// StatementKeys gives the statement keys in force, a copy: what a viewing link Egret signed is verified under.
func (p Pinned) StatementKeys() []dsse.Key {
	return slices.Clone(p.keys)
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

// NewPinnedLocks returns a pinned set over Egret's long-lived key records (FR-48, AC-68): its documents and
// statements then verify by generation, and only a whole generation (every lock of the suite's signing.longLived)
// passes. A record whose kid is not the id of its key, a key named twice or an empty list refuses the set with
// unsupported-key. The root key stays one entry. A pinned set built from plain keys (NewPinned, NewPinnedKeys) keeps
// the one-signature rule, as a customer's own key does (C4).
func NewPinnedLocks(root *dsse.Key, records []twolock.KeyRecord) (Pinned, error) {
	set, err := dsse.LockKeySet(records)
	if err != nil {
		return Pinned{}, signatureRefusal(err)
	}
	keys := make([]dsse.Key, 0, len(records))
	for _, record := range records {
		key, ok := lockKeyOf(set, record.KID)
		if !ok {
			return Pinned{}, Refusal{Code: string(dsse.CodeUnsupportedKey)}
		}
		keys = append(keys, key)
	}
	return NewPinnedKeys(root, keys...)
}

func lockKeyOf(set *dsse.KeySet, kid string) (dsse.Key, bool) {
	public, ok := set.ByID(cryptojob.KeyID(kid))
	if !ok {
		return dsse.Key{}, false
	}
	return dsse.LockKey(public), true
}

// Locked says whether the set verifies by generation: it is built from key records, not from plain keys.
func (p Pinned) Locked() bool {
	return locked(p.keys)
}

func locked(keys []dsse.Key) bool {
	return len(keys) > 0 && isLock(keys[0])
}

func isLock(key dsse.Key) bool {
	_, ok := key.Public.(cryptojob.PublicKey)
	return ok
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

// isP256 says whether a public key is an ECDSA P-256 key, by reading its SPKI through the crypto jobs' key reader.
func isP256(public crypto.PublicKey) bool {
	if public == nil {
		return false
	}
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		return false
	}
	_, err = cryptojob.ParsePublic(cryptojob.AlgECDSAP256, der, "")
	return err == nil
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
	return verifyShape(pinned.keys, pt, raw, into, time.Now())
}

func verifyUnder(keys []dsse.Key, pt dsse.PayloadType, raw string, now time.Time, into any) (Verified, error) {
	verified, err := verifyShape(keys, pt, raw, into, now)
	if err != nil {
		return Verified{}, err
	}
	if err := verified.Fresh.Within(now, LifetimeOf(pt)); err != nil {
		return Verified{}, err
	}
	return verified, nil
}

// verifyShape checks the signature under the keys at now, then the shape. Under keys built from key records the
// signature is the two-lock rule: only a whole generation passes, and now is the time key validity is read at.
func verifyShape(keys []dsse.Key, pt dsse.PayloadType, raw string, into any, now time.Time) (Verified, error) {
	set, err := dsse.NewKeySet(keys...)
	if err != nil {
		return Verified{}, signatureRefusal(err)
	}
	payload, err := dsse.NewVerifierAt(set, func() time.Time { return now }).Verify([]byte(raw), pt)
	if err != nil {
		return Verified{}, signatureRefusal(err)
	}
	verified := Verified{Payload: payload, Type: pt, KeyID: signerOf(keys, pt, raw, now)}
	if json.Unmarshal(payload, &verified.Fresh) != nil || !verified.Fresh.shaped() {
		return Verified{}, ErrShape
	}
	if into != nil && strictDecode(payload, into) != nil {
		return Verified{}, ErrShape
	}
	return verified, nil
}

// signerOf names the pinned key that signed an envelope the full set already accepted, so the sequence is kept per
// signer. Under plain keys it verifies the envelope under each key alone through dsse.Verifier. Under key records
// the signer is the generation that passed, named by its ECDSA lock, the lock that keeps the id a reader pins.
func signerOf(keys []dsse.Key, pt dsse.PayloadType, raw string, now time.Time) string {
	if locked(keys) {
		return generationSigner(keys, pt, raw, now)
	}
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

func generationSigner(keys []dsse.Key, pt dsse.PayloadType, raw string, now time.Time) string {
	set, err := dsse.NewKeySet(keys...)
	if err != nil {
		return ""
	}
	_, generation, err := dsse.VerifyLocks([]byte(raw), pt, set, now)
	if err != nil {
		return ""
	}
	for _, key := range keys {
		if lock, ok := key.Public.(cryptojob.PublicKey); ok && lock.Generation == generation &&
			lock.Algorithm == cryptojob.AlgECDSAP256 {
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

// KeyRotation is the signed rotation of Egret's statement key (AF-D164): the key it rotates, which is always the
// statement key, and the one new key entry with the scheme it declares. It is the key-rotation.json shape.
type KeyRotation struct {
	KeyUse string     `json:"key_use"`
	Keys   []KeyEntry `json:"keys"`
	Freshness
	ContractVersion string `json:"contract_version"`
}

// KeyEntry is one trusted key as a document carries it: its id, the scheme it declares and its SPKI PEM. It is
// $defs.keyEntry of common.json.
type KeyEntry struct {
	KeyID     string `json:"keyid"`
	Scheme    string `json:"scheme"`
	PublicKey string `json:"public_key"`
	// Locks is not part of a rotation document: a rotation of key records names every lock of the generation as its own
	// entry, and the connector keeps the locks after the first here, so a restart pins the whole generation. A document
	// that carries it is document-shape.
	Locks []KeyEntry `json:"locks,omitempty"`
}

// statementKeyUse is the only key a rotation may change.
const statementKeyUse = "egret-statement"

// The refusals of the statement path: a rotation of any key but the statement key, or of more than one key, and a
// statement past its window.
var (
	ErrStatementKeyOnly = Refusal{Code: "statement-key-only"}
	ErrStatementExpired = Refusal{Code: "statement-expired"}
	// ErrStatementAudience refuses a statement addressed to another server or project. Its code is chain's
	// CodeStatementAudienceMismatch; a test holds the two equal.
	ErrStatementAudience = Refusal{Code: "statement-audience-mismatch"}
)

// Rotate applies a rotation of Egret's statement key: a key-rotation envelope signed by the statement key in force,
// in its window, with a sequence above the last rotation applied, rotating the statement key (key_use egret-statement)
// to exactly one new key. Any other key use or key count is statement-key-only; an old rotation is document-older, so
// it cannot reinstate a retired key. The replaced key is kept only for statements issued before the rotation. It gives
// the new set and the rotation to persist, whose Sequence is the rotation's own.
func (p Pinned) Rotate(raw string, now time.Time, last int64) (Pinned, Rotated, error) {
	var rotation KeyRotation
	verified, err := verifyUnder(p.keys, dsse.PayloadTypeC9KeyRotation, raw, now, &rotation)
	if err != nil {
		return Pinned{}, Rotated{}, err
	}
	if verified.Fresh.Sequence <= last {
		return Pinned{}, Rotated{}, ErrOlder
	}
	if rotation.ContractVersion != ContractVersion {
		return Pinned{}, Rotated{}, ErrShape
	}
	if rotation.KeyUse != statementKeyUse || len(rotation.Keys) != p.rotationKeys() {
		return Pinned{}, Rotated{}, ErrStatementKeyOnly
	}
	if slices.ContainsFunc(rotation.Keys, func(entry KeyEntry) bool { return len(entry.Locks) > 0 }) {
		return Pinned{}, Rotated{}, ErrShape
	}
	first := rotation.Keys[0]
	first.Locks = slices.Clone(rotation.Keys[1:])
	applied := Rotated{Key: first, IssuedAt: verified.Fresh.IssuedAt, Sequence: verified.Fresh.Sequence}
	rotated, err := p.with(applied)
	if err != nil {
		return Pinned{}, Rotated{}, err
	}
	return rotated, applied, nil
}

// rotationKeys is how many key entries a rotation carries: one under plain keys, and one per lock of the suite under
// key records, since a generation rotates whole.
func (p Pinned) rotationKeys() int {
	if p.Locked() {
		return len(twolock.Required())
	}
	return 1
}

// WithRotations is the pinned set after the rotations a state kept, oldest first, so a restart pins the statement key
// in force and keeps each replaced key for the statements issued before its rotation. A kept rotation that no longer
// reads is skipped.
func (p Pinned) WithRotations(rotations []Rotated) Pinned {
	for _, rotation := range rotations {
		if rotated, err := p.with(rotation); err == nil {
			p = rotated
		}
	}
	return p
}

// with is the set after one rotation: the new key in force, and each key it replaced retired at the rotation's issue.
func (p Pinned) with(rotation Rotated) (Pinned, error) {
	until, ok := readUTC(rotation.IssuedAt)
	if !ok {
		return Pinned{}, ErrShape
	}
	keys, err := p.rotatedKeys(rotation, until)
	if err != nil {
		return Pinned{}, err
	}
	next := Pinned{keys: keys, root: p.root, retired: slices.Clone(p.retired)}
	next.retired = append(next.retired, retiredKey{keys: slices.Clone(p.keys), until: until})
	return next, nil
}

// rotatedKeys is the key entries a rotation puts in force: the one key it names, or under key records the whole
// generation it names, whose id is its ECDSA lock's key id and whose keys are valid from the rotation less the skew.
func (p Pinned) rotatedKeys(rotation Rotated, issued time.Time) ([]dsse.Key, error) {
	if !p.Locked() {
		key, err := dsse.KeyFromPEM(rotation.Key.KeyID, dsse.Scheme(rotation.Key.Scheme), []byte(rotation.Key.PublicKey))
		if err != nil {
			return nil, signatureRefusal(err)
		}
		return []dsse.Key{key}, nil
	}
	entries := append([]KeyEntry{rotation.Key}, rotation.Key.Locks...)
	entries[0].Locks = nil
	records, err := lockRecords(entries, issued.Add(-Skew))
	if err != nil {
		return nil, err
	}
	set, err := dsse.LockKeySet(records)
	if err != nil {
		return nil, signatureRefusal(err)
	}
	keys := make([]dsse.Key, 0, len(records))
	for _, record := range records {
		key, ok := lockKeyOf(set, record.KID)
		if !ok {
			return nil, Refusal{Code: string(dsse.CodeUnsupportedKey)}
		}
		keys = append(keys, key)
	}
	return keys, nil
}

// lockRecords reads a rotation's key entries as the key records of one generation. A P-256 entry carries its SPKI PEM
// and an ML-DSA-65 entry its raw public key as base64url, as a key record does; the generation is named by the
// first ECDSA entry's key id, and each entry's key id must be the id its key gives (FR-43).
func lockRecords(entries []KeyEntry, from time.Time) ([]twolock.KeyRecord, error) {
	generation := ""
	for _, entry := range entries {
		if entry.Scheme == string(dsse.SchemeECDSAP256SHA256) {
			generation = entry.KeyID
			break
		}
	}
	records := make([]twolock.KeyRecord, 0, len(entries))
	for _, entry := range entries {
		pub := entry.PublicKey
		if entry.Scheme == string(dsse.SchemeECDSAP256SHA256) {
			key, err := dsse.KeyFromPEM(entry.KeyID, dsse.SchemeECDSAP256SHA256, []byte(entry.PublicKey))
			if err != nil {
				return nil, signatureRefusal(err)
			}
			der, err := x509.MarshalPKIXPublicKey(key.Public)
			if err != nil {
				return nil, signatureRefusal(err)
			}
			pub = base64.RawURLEncoding.EncodeToString(der)
		}
		records = append(records, twolock.KeyRecord{
			KID: entry.KeyID, Alg: entry.Scheme, Pub: pub, Generation: generation,
			ValidFrom: from.UTC().Format(time.RFC3339),
		})
	}
	return records, nil
}

// VerifyStatement checks a signed Egret statement: its signature under the statement key in force, or under a key a
// rotation replaced when the statement was issued before that rotation (a statement issued later under a retired key
// is refused with the dsse code); then the closed statement shape (document-shape), then its window, refused with
// statement-expired. Nothing reads the payload before the signature passes. Its audit checkpoint is checked against
// the last recorded by the caller.
func VerifyStatement(pinned Pinned, raw string, now time.Time) (Verified, EgretStatement, error) {
	return verifyStatement(pinned, nil, raw, now)
}

// VerifyStatementFor is VerifyStatement that also checks who the statement is for: after its signature and shape, and
// before its window, the audience it names must be for expected: always this server's name, and its project once
// expected names one (a trust policy in force does). A statement for another server, or for another project once
// there is one, is refused with statement-audience-mismatch. An expected audience with no server is not set, so it
// fails closed: every statement is refused.
func VerifyStatementFor(pinned Pinned, expected StatementAudience, raw string, now time.Time) (Verified,
	EgretStatement, error,
) {
	return verifyStatement(pinned, &expected, raw, now)
}

func verifyStatement(pinned Pinned, expected *StatementAudience, raw string, now time.Time) (Verified,
	EgretStatement, error,
) {
	verified, err := verifyShape(pinned.keys, dsse.PayloadTypeC9EgretStatement, raw, nil, now)
	if err != nil {
		verified, err = pinned.verifyRetired(raw, now, err)
	}
	if err != nil {
		return Verified{}, EgretStatement{}, err
	}
	statement, err := ReadEgretStatement(verified.Payload)
	if err != nil {
		return Verified{}, EgretStatement{}, ErrShape
	}
	if expected != nil && !expected.Names(statement.Audience) {
		return Verified{}, EgretStatement{}, ErrStatementAudience
	}
	if verified.Fresh.Within(now, LifetimeOf(dsse.PayloadTypeC9EgretStatement)) != nil {
		return Verified{}, EgretStatement{}, ErrStatementExpired
	}
	return verified, statement, nil
}

// verifyRetired verifies a statement under each retired key whose rotation came after the statement was issued. With
// none, the first refusal stands.
func (p Pinned) verifyRetired(raw string, now time.Time, first error) (Verified, error) {
	for _, old := range p.retired {
		verified, err := verifyShape(old.keys, dsse.PayloadTypeC9EgretStatement, raw, nil, now)
		if err != nil {
			continue
		}
		if issued, ok := readUTC(verified.Fresh.IssuedAt); ok && issued.Before(old.until) {
			return verified, nil
		}
	}
	return Verified{}, first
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
		ErrStatementAudience.Code: "This statement is for another server or project; let Egret send one for this " +
			"server and project.",
		ErrWindow.Code:          "The document is outside its window; check both clocks and send a document issued now.",
		ErrReplay.Code:          "The document was seen before; send a new document with a fresh nonce.",
		ErrOlder.Code:           "The document is not newer than the last applied; send one with a higher sequence.",
		ErrShape.Code:           "The document does not have its schema shape; send the shape of its schema version.",
		ErrContractVersion.Code: "The other side speaks another contract version; update the older side.",
		ErrFieldRefused.Code: "Egret sent a field this connector no longer takes; update Egret so it sends only the " +
			"statement and the key rotation.",
		ErrRootUnreadable.Code: "The trusted root this connector saved does not read; restore the connector's state " +
			"file from a backup or enrol the connector again, then sync again.",
	}
	if text, ok := sentences[r.Code]; ok {
		return text
	}
	return "The connector refused this; see the reason code in the connector log."
}
