package twolock

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
)

// maxSignatures bounds the signatures one envelope may carry, so a crafted envelope cannot make Verify try many keys.
const maxSignatures = 8

// NewGeneration makes a generation of fresh keys: one key per suite signing.longLived algorithm, from r (nil is the
// system's random source). It is for tests, the stand-in Egret and signers whose keys live only in their process;
// keys kept across restarts come from the key store.
func NewGeneration(id string, r io.Reader) (Generation, error) {
	algs, err := required()
	if err != nil {
		return Generation{}, err
	}
	g := Generation{ID: id}
	for _, alg := range algs {
		k, _, err := cryptojob.NewSigningKey(job, alg, id, r)
		if err != nil {
			return Generation{}, err
		}
		g.Keys = append(g.Keys, k)
	}
	return g, nil
}

// Public is the generation's public keys as a key set, each valid from validFrom.
func (g Generation) Public(validFrom time.Time) Keys {
	keys := Keys{}
	for _, k := range g.Keys {
		public := k.Public()
		public.ValidFrom = validFrom
		keys[public.ID] = public
	}
	return keys
}

// Records is the generation's key records (FR-48), each valid from validFrom, in the generation's key order.
func (g Generation) Records(validFrom time.Time) []KeyRecord {
	records := make([]KeyRecord, 0, len(g.Keys))
	for _, k := range g.Keys {
		public := k.Public()
		public.ValidFrom = validFrom
		records = append(records, RecordOf(public))
	}
	return records
}

// KeyRecord is a public key as it travels (FR-48): its key id, algorithm, the base64url public key (SPKI DER for
// ECDSA, the raw 1952 bytes for ML-DSA-65), its generation and its validity.
type KeyRecord struct {
	KID        string  `json:"kid"`
	Alg        string  `json:"alg"`
	Pub        string  `json:"pub"`
	Generation string  `json:"generation"`
	ValidFrom  string  `json:"validFrom"`
	ValidTo    *string `json:"validTo,omitempty"`
}

// RecordOf is the key record of a public key.
func RecordOf(k cryptojob.PublicKey) KeyRecord {
	record := KeyRecord{
		KID: string(k.ID), Alg: k.Algorithm, Pub: base64.RawURLEncoding.EncodeToString(k.Bytes),
		Generation: k.Generation, ValidFrom: k.ValidFrom.UTC().Format(time.RFC3339),
	}
	if k.ValidTo != nil {
		to := k.ValidTo.UTC().Format(time.RFC3339)
		record.ValidTo = &to
	}
	return record
}

// Keys is a key set by key id.
type Keys map[cryptojob.KeyID]cryptojob.PublicKey

// ByID resolves a key id.
func (k Keys) ByID(id cryptojob.KeyID) (cryptojob.PublicKey, bool) {
	public, ok := k[id]
	return public, ok
}

// KeysOf reads key records into a key set. Each record's key id must be the one its algorithm and public key give
// (FR-43), and no key id may be named twice. A record of an algorithm this build does not know is kept as it is, so
// Verify refuses an envelope it signs instead of skipping it.
func KeysOf(records []KeyRecord) (Keys, error) {
	keys := Keys{}
	for _, r := range records {
		k, err := r.public()
		if err != nil {
			return nil, err
		}
		if _, twice := keys[k.ID]; twice {
			return nil, refuse(k.ID, cryptojob.ErrWrongKey, "two key records name the key; give each key once")
		}
		keys[k.ID] = k
	}
	return keys, nil
}

// ParseRecords reads a JSON list of key records into a key set.
func ParseRecords(data []byte) (Keys, error) {
	var records []KeyRecord
	if err := json.Unmarshal(data, &records); err != nil || len(records) == 0 {
		return nil, refuse("", cryptojob.ErrWrongKey, "the key records are not a JSON list of key records")
	}
	return KeysOf(records)
}

func (r KeyRecord) public() (cryptojob.PublicKey, error) {
	id := cryptojob.KeyID(r.KID)
	bad := func(reason string) (cryptojob.PublicKey, error) {
		return cryptojob.PublicKey{}, refuse(id, cryptojob.ErrWrongKey, reason)
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(strings.TrimRight(r.Pub, "="))
	if err != nil || len(raw) == 0 {
		return bad("the key record's pub is not base64url")
	}
	if r.Generation == "" {
		return bad("the key record names no generation")
	}
	k := cryptojob.PublicKey{ID: id, Algorithm: r.Alg, Generation: r.Generation, Bytes: raw}
	if parsed, err := cryptojob.ParsePublic(r.Alg, raw, r.Generation); err == nil {
		k = parsed
	} else if known(r.Alg) {
		return bad("the key record's pub is not a " + r.Alg + " public key")
	}
	if k.ID != cryptojob.PublicKeyID(r.Alg, raw) || k.ID != id {
		return bad("the key record's kid is not the id of its public key")
	}
	return r.dated(k)
}

// dated sets k's validity from the record's validFrom and validTo.
func (r KeyRecord) dated(k cryptojob.PublicKey) (cryptojob.PublicKey, error) {
	from, err := time.Parse(time.RFC3339, r.ValidFrom)
	if err != nil {
		return cryptojob.PublicKey{}, refuse(k.ID, cryptojob.ErrWrongKey,
			"the key record's validFrom is not an RFC 3339 time")
	}
	k.ValidFrom = from
	if r.ValidTo != nil {
		to, err := time.Parse(time.RFC3339, *r.ValidTo)
		if err != nil {
			return cryptojob.PublicKey{}, refuse(k.ID, cryptojob.ErrWrongKey,
				"the key record's validTo is not an RFC 3339 time")
		}
		k.ValidTo = &to
	}
	return k, nil
}

// known says whether this build parses public keys of alg.
func known(alg string) bool { return alg == cryptojob.AlgECDSAP256 || alg == cryptojob.AlgMLDSA65 }

// WireSignature is one DSSE signature as it travels: the key id and the standard base64 signature over the PAE bytes.
type WireSignature struct {
	KeyID string `json:"keyid"`
	Sig   string `json:"sig"`
}

// Envelope is the DSSE envelope (FR-48): one signature entry per lock, no new fields.
type Envelope struct {
	PayloadType string          `json:"payloadType"`
	Payload     string          `json:"payload"`
	Signatures  []WireSignature `json:"signatures"`
}

// PAE is the DSSE v1 pre-authentication encoding: "DSSEv1 <len type> <type> <len body> <body>". Every lock signs
// these bytes, never the payload alone.
func PAE(payloadType string, payload []byte) []byte {
	head := "DSSEv1 " + strconv.Itoa(len(payloadType)) + " " + payloadType + " " + strconv.Itoa(len(payload)) + " "
	return append([]byte(head), payload...)
}

// ToWire writes signatures in their DSSE form.
func ToWire(sigs []cryptojob.Signature) []WireSignature {
	out := make([]WireSignature, 0, len(sigs))
	for _, s := range sigs {
		out = append(out, WireSignature{KeyID: string(s.KeyID), Sig: base64.StdEncoding.EncodeToString(s.Value)})
	}
	return out
}

// FromWire reads DSSE signatures: at most eight, each a strict standard base64 signature.
func FromWire(wire []WireSignature) ([]cryptojob.Signature, error) {
	if len(wire) > maxSignatures {
		return nil, refuse("", cryptojob.ErrBadSignature, "the envelope carries more than eight signatures")
	}
	out := make([]cryptojob.Signature, 0, len(wire))
	for _, w := range wire {
		value, err := base64.StdEncoding.Strict().DecodeString(w.Sig)
		if err != nil || len(value) == 0 || strings.ContainsAny(w.Sig, "\r\n") {
			return nil, refuse(cryptojob.KeyID(w.KeyID), cryptojob.ErrBadSignature,
				"the signature is not standard base64")
		}
		out = append(out, cryptojob.Signature{KeyID: cryptojob.KeyID(w.KeyID), Value: value})
	}
	return out, nil
}

// SignEnvelope signs payload under payloadType with every lock of g and gives the envelope JSON.
func SignEnvelope(g Generation, payloadType string, payload []byte) ([]byte, error) {
	if payloadType == "" {
		return nil, refuse("", cryptojob.ErrWrongKey, "name the payload type of the document to sign")
	}
	sigs, err := Sign(g, PAE(payloadType, payload))
	if err != nil {
		return nil, err
	}
	return json.Marshal(Envelope{
		PayloadType: payloadType, Payload: base64.StdEncoding.EncodeToString(payload), Signatures: ToWire(sigs),
	})
}

// OpenEnvelope checks an envelope of payloadType under keys at now by the two-lock rule and gives its payload and
// the generation that passed. A refused envelope never yields its payload.
func OpenEnvelope(keys KeySet, raw []byte, payloadType string, now time.Time) ([]byte, string, error) {
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, "", refuse("", cryptojob.ErrBadSignature, "the envelope is not a DSSE envelope")
	}
	if env.PayloadType != payloadType {
		return nil, "", refuse("", cryptojob.ErrBadSignature,
			"the envelope carries another payload type than this document expects")
	}
	payload, err := base64.StdEncoding.Strict().DecodeString(env.Payload)
	if err != nil {
		return nil, "", refuse("", cryptojob.ErrBadSignature, "the envelope's payload is not standard base64")
	}
	sigs, err := FromWire(env.Signatures)
	if err != nil {
		return nil, "", err
	}
	generation, err := Verify(keys, PAE(payloadType, payload), sigs, now)
	if err != nil {
		return nil, "", err
	}
	return payload, generation, nil
}

// Required is the suite's signing.longLived algorithms, the locks every long-lived signature carries.
func Required() []string {
	algs, _ := required()
	return algs
}
