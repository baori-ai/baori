package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// The modes the stand-in's next sync replies are in (AF-D164): no statement, a good statement with its key rotation,
// one signed by a key that is not pinned, one signed by a rotated-out key, one whose sequence is not above the last
// good, one reusing the last good statement's nonce, the first good reply captured and replayed byte for byte, and a
// statement sent as a compact JWS as an Egret not yet on DSSE would.
const (
	modeNone           = "none"
	modeGood           = "good"
	modeWrongSignature = "wrong-signature"
	modeRotatedOut     = "rotated-out"
	modeOlder          = "older"
	modeReplay         = "replay"
	modeCaptured       = "captured"
	modeJWS            = "jws"
)

// standInProject is the one project the stand-in's statements are for: a P- id with an uppercase ULID.
const standInProject = "P-01M8A2B3C4D5E6F7G8H9J0K1M2"

// keyUseStatement is the one key use a key rotation may name (key-rotation.json).
const keyUseStatement = "egret-statement"

// errUnknownMode is a mode request naming a mode the stand-in does not have.
var errUnknownMode = errors.New("the stand-in has no mode with that name; use none, good, wrong-signature, " +
	"rotated-out, older, replay, captured or jws")

// documents makes the statement and key rotation for each mode, with fresh freshness inside the signed bytes and a
// sequence that only moves forward, and remembers the freshness of the last good statement.
type documents struct {
	// generation is the statement key's generation: the ECDSA P-256 lock the connector pins and an ML-DSA-65 lock of
	// the same generation, each under its own key id (FR-43).
	generation twolock.Generation
	// kid is the key id of the ECDSA lock, the one a plain pin and the key rotation name the statement key by.
	kid         string
	signer      dsse.Signer
	stranger    dsse.Signer
	retired     dsse.Signer
	environment string
	// server is the server the statements are addressed to, the one the stand-in sets from the enrolled connector;
	// empty, before any connector enrolled, addresses them to the environment.
	server   string
	issued   int64
	lastGood egret.Freshness
	goods    int
	now      func() time.Time
}

// newDocuments makes the documents the stand-in signs under an ECDSA P-256 statement key whose generation is its own
// key id, with a fresh ML-DSA-65 key of that generation as the second lock.
func newDocuments(key cryptojob.PrivateKey, environment string, now func() time.Time) (*documents, error) {
	if key == nil || key.Algorithm() != cryptojob.AlgECDSAP256 || key.Generation() != string(key.ID()) {
		return nil, errors.New("the stand-in has no statement key of its own generation")
	}
	pq, _, err := cryptojob.NewSigningKey(suite.JobSignLongLived, cryptojob.AlgMLDSA65, key.Generation(), nil)
	if err != nil {
		return nil, err
	}
	return newLockedDocuments(key, pq, environment, now)
}

// newLockedDocuments makes the documents the stand-in signs under a statement key and the ML-DSA-65 lock of its
// generation, the pair a connector pins as Egret's key records.
func newLockedDocuments(key, pq cryptojob.PrivateKey, environment string, now func() time.Time) (*documents, error) {
	if key == nil || key.Algorithm() != cryptojob.AlgECDSAP256 || key.Generation() != string(key.ID()) {
		return nil, errors.New("the stand-in has no statement key of its own generation")
	}
	if pq == nil || pq.Algorithm() != cryptojob.AlgMLDSA65 || pq.Generation() != key.Generation() {
		return nil, errors.New("the stand-in's second lock is not an ML-DSA-65 key of the statement key's generation")
	}
	generation := twolock.Generation{ID: key.Generation(), Keys: []cryptojob.PrivateKey{key, pq}}
	signer, err := dsse.NewLockSigner(generation)
	if err != nil {
		return nil, err
	}
	stranger, strangerErr := strangerSigner(string(key.ID()))
	retired, retiredErr := freshSigner("retired")
	if err := errors.Join(strangerErr, retiredErr); err != nil {
		return nil, err
	}
	return &documents{
		generation: generation, kid: string(key.ID()), signer: signer, stranger: stranger, retired: retired,
		environment: environment, issued: now().Unix(), now: now,
	}, nil
}

// freshSigner is a two-lock signer over keys nobody pinned, so its signatures name keys the connector does not know.
func freshSigner(name string) (dsse.Signer, error) {
	g, err := twolock.NewGeneration(name, nil)
	if err != nil {
		return nil, err
	}
	return dsse.NewLockSigner(g)
}

// strangerSigner is a signer over keys nobody pinned that names its ECDSA lock by the pinned key id, so the connector
// finds the pinned key and the signature does not hold.
func strangerSigner(pinned string) (dsse.Signer, error) {
	inner, err := freshSigner("stranger")
	if err != nil {
		return nil, err
	}
	return impostor{Signer: inner, as: pinned}, nil
}

// impostor signs as a Signer does and renames the signature of its first lock to another key id.
type impostor struct {
	dsse.Signer
	as string
}

// KeyID is the key id the impostor signs as.
func (i impostor) KeyID() string { return i.as }

// Sign signs with the inner signer and names its first lock's signature by the impostor's key id.
func (i impostor) Sign(pt dsse.PayloadType, payload []byte) ([]byte, error) {
	raw, err := i.Signer.Sign(pt, payload)
	if err != nil {
		return nil, err
	}
	var envelope twolock.Envelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	for j := range envelope.Signatures {
		if envelope.Signatures[j].KeyID == i.Signer.KeyID() {
			envelope.Signatures[j].KeyID = i.as
		}
	}
	return json.Marshal(envelope)
}

// forMode makes the reply a mode's sync carries: the statement and its key rotation, each signed under the key the
// mode names, or no document at all for none. An unknown mode is refused with errUnknownMode.
func (d *documents) forMode(mode string) (egret.Reply, error) {
	signer := d.signer
	var fresh egret.Freshness
	switch mode {
	case modeNone:
		return egret.Reply{IntervalSeconds: 1, ContractVersion: egret.ContractVersion}, nil
	case modeGood:
		d.goods++
		d.lastGood = d.fresh(d.next())
		fresh = d.lastGood
	case modeWrongSignature:
		signer, fresh = d.stranger, d.fresh(d.next())
	case modeRotatedOut:
		signer, fresh = d.retired, d.fresh(d.next())
	case modeOlder:
		fresh = d.fresh(max(d.lastGood.Sequence-1, 1))
	case modeReplay:
		fresh = d.fresh(d.next())
		fresh.Nonce = d.lastGood.Nonce
	case modeJWS:
		fresh = d.fresh(d.next())
	default:
		return egret.Reply{}, errUnknownMode
	}
	return d.reply(mode, signer, d.statement(fresh))
}

// reply signs a mode's statement under the signer the mode names, as a compact JWS for the jws mode, and its key
// rotation under the same signer.
func (d *documents) reply(mode string, signer dsse.Signer, statement egret.EgretStatement) (egret.Reply, error) {
	reply := egret.Reply{IntervalSeconds: 1, ContractVersion: egret.ContractVersion}
	var err error
	if mode == modeJWS {
		reply.Statement, err = d.compact(statement)
	} else {
		reply.Statement, err = sign(signer, dsse.PayloadTypeC9EgretStatement, statement)
	}
	if err != nil {
		return egret.Reply{}, err
	}
	reply.KeyRotation, err = d.rotation(signer)
	return reply, err
}

// next is the next document sequence. It starts at the stand-in's start time in seconds, so a restarted stand-in
// still signs above what the connector applied.
func (d *documents) next() int64 {
	d.issued++
	return d.issued
}

// fresh is the freshness of a document issued now at a sequence, living the hour a C9 document may.
func (d *documents) fresh(sequence int64) egret.Freshness {
	return egret.NewFreshness(d.now(), egret.MaxLifetime, sequence)
}

// statement is the Egret statement the stand-in serves: the one project and server it is for, an active company and
// an audit checkpoint at its own sequence. It names no release, desired state or calls.
func (d *documents) statement(fresh egret.Freshness) egret.EgretStatement {
	return egret.EgretStatement{
		Audience:     egret.StatementAudience{Project: standInProject, Server: or(d.server, d.environment)},
		CompanyState: "active",
		AuditCheckpoint: egret.AuditCheckpoint{
			Sequence: fresh.Sequence, Digest: digestOf([]byte(d.environment)), IssuedAt: fresh.IssuedAt,
		},
		Freshness:       fresh,
		ContractVersion: egret.ContractVersion,
	}
}

// compact is a statement as a compact JWS, the form an Egret not yet on DSSE would send: a header naming the key, the
// payload and one ECDSA signature. The connector refuses it by its form.
func (d *documents) compact(statement egret.EgretStatement) (string, error) {
	head, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": d.kid})
	body, err := json.Marshal(statement)
	if err != nil {
		return "", err
	}
	text := base64.RawURLEncoding.EncodeToString(head) + "." + base64.RawURLEncoding.EncodeToString(body)
	signature, err := cryptojob.Sign(suite.JobSignLongLived, d.generation.Keys[0], []byte(text))
	if err != nil {
		return "", err
	}
	return text + "." + base64.RawURLEncoding.EncodeToString(signature.Value), nil
}

// rotation is the key rotation the stand-in serves beside its statement: the statement key's generation, named again
// as one entry per lock (the ECDSA key as its PEM, the ML-DSA key as its raw base64url), signed under the key the
// mode names.
func (d *documents) rotation(signer dsse.Signer) (string, error) {
	entries := make([]egret.KeyEntry, 0, len(d.generation.Keys))
	for _, k := range d.generation.Keys {
		public := k.Public()
		entry := egret.KeyEntry{KeyID: string(public.ID), Scheme: public.Algorithm}
		if public.Algorithm == cryptojob.AlgECDSAP256 {
			entry.PublicKey = publicPEM(public.Bytes)
		} else {
			entry.PublicKey = base64.RawURLEncoding.EncodeToString(public.Bytes)
		}
		entries = append(entries, entry)
	}
	document := egret.KeyRotation{
		KeyUse: keyUseStatement, Keys: entries, Freshness: d.fresh(d.next()), ContractVersion: egret.ContractVersion,
	}
	return sign(signer, dsse.PayloadTypeC9KeyRotation, document)
}

// publicPEM is a public key's SPKI DER as the PEM text a key entry carries.
func publicPEM(der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

// sign signs one document under its payload type, as the envelope's JSON text.
func sign(signer dsse.Signer, pt dsse.PayloadType, document any) (string, error) {
	envelope, err := egret.SignDocument(signer, pt, document)
	return string(envelope), err
}

func digestOf(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// lockKeyOf reads the stand-in's ML-DSA-65 lock from its private encoding in base64, as the lock of the statement
// key's generation, so the connector can pin the whole generation as key records.
func lockKeyOf(encoded string, key cryptojob.PrivateKey) (cryptojob.PrivateKey, error) {
	private, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	return cryptojob.ParsePrivate(cryptojob.AlgMLDSA65, private, key.Generation())
}

// documentKeyOf reads the stand-in's statement key from its PKCS8 DER base64. It is an ECDSA P-256 key, the one the
// connector pins; its generation is its own key id.
func documentKeyOf(encoded string) (cryptojob.PrivateKey, error) {
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	first, err := cryptojob.ParsePrivate(cryptojob.AlgECDSAP256, der, "")
	if err != nil {
		return nil, errors.New("the stand-in document key is not an ECDSA P-256 key")
	}
	return cryptojob.ParsePrivate(cryptojob.AlgECDSAP256, der, string(first.ID()))
}
