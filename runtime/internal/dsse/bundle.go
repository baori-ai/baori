package dsse

import (
	"encoding/json"
	"slices"
	"time"
)

// The payload types of the Egret chain and the runtime road (common.json 1.0.0): the production approval statement,
// the erase request, the Egret statement, the people document, the rollback request, the viewing link, the pull
// request, the run log read, the store agent licence (AF-D169), the config version of one agent in one environment,
// the location request the gate route takes, the gate request that asks one operation of it and the presence-signed
// key export statement (FR-36).
const (
	PayloadTypeApprovalStatement PayloadType = "application/vnd.baori.approval-statement.v1+json"
	PayloadTypeEraseRequest      PayloadType = "application/vnd.baori.erase-request.v1+json"
	PayloadTypeC9EgretStatement  PayloadType = "application/vnd.baori.c9.egret-statement.v1+json"
	PayloadTypePeopleDocument    PayloadType = "application/vnd.baori.people-document.v1+json"
	PayloadTypeRollbackRequest   PayloadType = "application/vnd.baori.rollback-request.v1+json"
	PayloadTypeC9ViewLink        PayloadType = "application/vnd.baori.c9.view-link.v1+json"
	PayloadTypePullRequest       PayloadType = "application/vnd.baori.pull-request.v1+json"
	PayloadTypeRunLogRead        PayloadType = "application/vnd.baori.run-log-read.v1+json"
	PayloadTypeLicence           PayloadType = "application/vnd.baori.licence.v1+json"
	PayloadTypeConfigVersion     PayloadType = "application/vnd.baori.config-version.v1+json"
	PayloadTypeLocationRequest   PayloadType = "application/vnd.baori.location-request.v1+json"
	PayloadTypeGateRequest       PayloadType = "application/vnd.baori.gate-request.v1+json"
	PayloadTypeCryptoExport      PayloadType = "application/vnd.baori.crypto-export.v1+json"
)

// BundleMediaType is the media type of a Sigstore bundle v0.3, the only one EnvelopeOfBundle reads.
const BundleMediaType = "application/vnd.dev.sigstore.bundle.v0.3+json"

// bundle is the part of a Sigstore bundle this package reads. Verification material is never read: the keys come
// from the caller's KeySet alone, so a key or certificate carried inside the bundle is never trusted.
type bundle struct {
	MediaType    string          `json:"mediaType"`
	DSSEEnvelope json.RawMessage `json:"dsseEnvelope"`
}

// EnvelopeOfBundle reads the DSSE envelope out of the exact bytes of a Sigstore bundle v0.3, as the TypeScript
// dsseBundleOf writes it. The envelope may hold up to eight signatures, one per co-signer. It verifies nothing; a
// bundle that is not JSON, not v0.3 or holds no well-formed envelope is malformed-envelope.
func EnvelopeOfBundle(raw []byte) (Envelope, error) {
	env, refusal := envelopeIn(raw)
	if refusal != nil {
		return Envelope{}, refusal
	}
	var out Envelope
	if err := json.Unmarshal(env, &out); err != nil {
		return Envelope{}, Refuse(CodeMalformedEnvelope)
	}
	return out, nil
}

func envelopeIn(raw []byte) (json.RawMessage, *Refusal) {
	var b bundle
	if err := json.Unmarshal(raw, &b); err != nil || b.MediaType != BundleMediaType || len(b.DSSEEnvelope) == 0 {
		return nil, Refuse(CodeMalformedEnvelope)
	}
	if _, refusal := parseEnvelope(b.DSSEEnvelope); refusal != nil {
		return nil, refusal
	}
	return b.DSSEEnvelope, nil
}

// VerifyBundle verifies the envelope of a Sigstore bundle under the caller's keys, in this order: the bundle and
// envelope shape (malformed-envelope), the payload type before the payload is read (wrong-payload-type), then every
// signature over the exact PAE bytes. A signature naming a trusted key that does not verify refuses the bundle
// (changed-bytes); signatures naming unknown keys are skipped; no verified signature is wrong-key. It returns the
// exact payload bytes and each distinct key id whose signature verified, in envelope order, so a key that signs twice
// counts once toward signers_required. Under a two-lock key set (see LockKeySet) it follows the two-lock rule at the
// time of the check, as VerifyBundleAt does.
func VerifyBundle(raw []byte, ks *KeySet, payloadType string) ([]byte, []string, error) {
	return VerifyBundleAt(raw, ks, payloadType, time.Now())
}

// VerifyBundleAt is VerifyBundle with the time a two-lock check reads key validity against. Under a two-lock key set
// only a whole generation passes (FR-49): the keyids returned are that generation's locks, one per lock, and their
// generation is ByID of any of them; a key of an algorithm the suite does not know is unsupported-key; no whole
// generation is changed-bytes when a keyid names a key of the set, else wrong-key. Under a plain key set now is not
// read.
func VerifyBundleAt(raw []byte, ks *KeySet, payloadType string, now time.Time) ([]byte, []string, error) {
	inner, refusal := envelopeIn(raw)
	if refusal != nil {
		return nil, nil, refusal
	}
	env, refusal := parseEnvelope(inner)
	if refusal != nil {
		return nil, nil, refusal
	}
	if env.payloadType != payloadType {
		return nil, nil, Refuse(CodeWrongPayloadType)
	}
	var keyIDs []string
	if ks.locked() {
		_, keyIDs, refusal = checkLocks(env, ks, now)
	} else {
		keyIDs, refusal = verifiedKeys(env, ks)
	}
	if refusal != nil {
		return nil, nil, refusal
	}
	if !json.Valid(env.payload) {
		return nil, nil, Refuse(CodeMalformedEnvelope)
	}
	return env.payload, keyIDs, nil
}

func verifiedKeys(env *parsed, ks *KeySet) ([]string, *Refusal) {
	signed := PAE(env.payloadType, env.payload)
	var keyIDs []string
	for _, one := range env.signatures {
		key, ok := ks.lookup(one.keyID)
		if !ok {
			continue
		}
		if !verifyUnder(key, signed, one.sig) {
			return nil, Refuse(CodeChangedBytes)
		}
		if !slices.Contains(keyIDs, one.keyID) {
			keyIDs = append(keyIDs, one.keyID)
		}
	}
	if len(keyIDs) == 0 {
		return nil, Refuse(CodeWrongKey)
	}
	return keyIDs, nil
}
