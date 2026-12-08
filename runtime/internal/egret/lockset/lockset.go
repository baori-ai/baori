// Package lockset reads Egret's long-lived key records as pinned keys: the keys of one generation, the key id that
// names the generation that signed a document, and the key records a rotation of a whole generation names. Its
// errors are dsse refusals, or a plain error the caller reads as a malformed envelope.
package lockset

import (
	"crypto/x509"
	"encoding/base64"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// Entry is one lock of a generation as a rotation names it: its key id, the scheme it declares and its public key,
// an SPKI PEM for a P-256 lock and base64url raw bytes for an ML-DSA-65 lock.
type Entry struct {
	KeyID     string
	Scheme    string
	PublicKey string
}

// Keys gives the pinned key of each record, in record order. Records dsse.LockKeySet refuses, and a record whose key
// the set does not name, are unsupported-key.
func Keys(records []twolock.KeyRecord) ([]dsse.Key, error) {
	set, err := dsse.LockKeySet(records)
	if err != nil {
		return nil, err
	}
	keys := make([]dsse.Key, 0, len(records))
	for _, record := range records {
		public, ok := set.ByID(cryptojob.KeyID(record.KID))
		if !ok {
			return nil, dsse.Refuse(dsse.CodeUnsupportedKey)
		}
		keys = append(keys, dsse.LockKey(public))
	}
	return keys, nil
}

// Locked says whether keys were built from key records, not from plain keys.
func Locked(keys []dsse.Key) bool {
	if len(keys) == 0 {
		return false
	}
	_, ok := keys[0].Public.(cryptojob.PublicKey)
	return ok
}

// Signer names the generation that signed an envelope under keys built from key records by its ECDSA lock's key id,
// the id a reader pins. An envelope no whole generation signed names none.
func Signer(keys []dsse.Key, pt dsse.PayloadType, raw string, now time.Time) string {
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

// Records reads a rotation's entries as the key records of one generation valid from from. A P-256 entry's SPKI PEM
// becomes base64url DER, as a key record carries it; the generation is named by the first ECDSA entry's key id.
func Records(entries []Entry, from time.Time) ([]twolock.KeyRecord, error) {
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
			der, err := spki(entry)
			if err != nil {
				return nil, err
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

func spki(entry Entry) ([]byte, error) {
	key, err := dsse.KeyFromPEM(entry.KeyID, dsse.SchemeECDSAP256SHA256, []byte(entry.PublicKey))
	if err != nil {
		return nil, err
	}
	return x509.MarshalPKIXPublicKey(key.Public)
}
