package main

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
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
	"github.com/baori-ai/baori/runtime/internal/signing"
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

// pinnedKid is the key id the connector pins the stand-in's statement key under; retiredKid is a rotated-out one.
const (
	pinnedKid  = "egret-1"
	retiredKid = "egret-0"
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
	key         *ecdsa.PrivateKey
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

func newDocuments(key *ecdsa.PrivateKey, environment string, now func() time.Time) (*documents, error) {
	signer, err := lockSignerOf(key, pinnedKid)
	if err != nil {
		return nil, err
	}
	stranger, strangerErr := freshSigner(pinnedKid)
	retired, retiredErr := freshSigner(retiredKid)
	if err := errors.Join(strangerErr, retiredErr); err != nil {
		return nil, err
	}
	return &documents{
		key: key, signer: signer, stranger: stranger, retired: retired, environment: environment,
		issued: now().Unix(), now: now,
	}, nil
}

// lockSignerOf is the two-lock signer of a statement key: the ECDSA P-256 key the connector pins under kid and a
// fresh ML-DSA-65 key of the same generation.
func lockSignerOf(key *ecdsa.PrivateKey, kid string) (dsse.Signer, error) {
	if key == nil {
		return nil, errors.New("the stand-in has no statement key")
	}
	lock := cryptojob.FromECDSA(key, kid)
	if _, err := cryptojob.ParsePublic(cryptojob.AlgECDSAP256, lock.Public().Bytes, kid); err != nil {
		return nil, err
	}
	pq, _, err := cryptojob.NewSigningKey(suite.JobSignLongLived, cryptojob.AlgMLDSA65, kid, nil)
	if err != nil {
		return nil, err
	}
	g := twolock.Generation{ID: kid, Keys: []cryptojob.PrivateKey{lock, pq}}
	return lockSigner{keys: g, kid: kid}, nil
}

// freshSigner is a two-lock signer under a key id over keys nobody pinned.
func freshSigner(kid string) (dsse.Signer, error) {
	g, err := twolock.NewGeneration(kid, nil)
	if err != nil {
		return nil, err
	}
	return lockSigner{keys: g, kid: kid}, nil
}

// lockSigner signs the stand-in's documents with both long-lived locks (FR-11, FR-48): one DSSE signature per suite
// signing.longLived algorithm over the PAE, each naming its key. The ECDSA lock is named by the key id the connector
// pins (egret-1), as Egret's key rotation names it; the other locks are named by their own key ids.
type lockSigner struct {
	keys twolock.Generation
	kid  string
}

// KeyID is the key id the connector pins the ECDSA lock under.
func (s lockSigner) KeyID() string { return s.kid }

// Sign signs the payload's PAE with every lock and returns the envelope JSON.
func (s lockSigner) Sign(pt dsse.PayloadType, payload []byte) ([]byte, error) {
	if pt == "" {
		return nil, errors.New("name the payload type of the document to sign")
	}
	sigs, err := twolock.Sign(s.keys, twolock.PAE(string(pt), payload))
	if err != nil {
		return nil, err
	}
	wire := twolock.ToWire(sigs)
	for _, k := range s.keys.Keys {
		for j := range wire {
			if k.Algorithm() == cryptojob.AlgECDSAP256 && wire[j].KeyID == string(k.ID()) {
				wire[j].KeyID = s.kid
			}
		}
	}
	return json.Marshal(twolock.Envelope{
		PayloadType: string(pt), Payload: base64.StdEncoding.EncodeToString(payload), Signatures: wire,
	})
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
		reply.Statement, err = signing.SignJWT(d.key, pinnedKid, statement)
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

// rotation is the key rotation the stand-in serves beside its statement: the statement key, named again as the one
// new key, signed under the key the mode names.
func (d *documents) rotation(signer dsse.Signer) (string, error) {
	pemKey, err := publicPEM(d.key.Public())
	if err != nil {
		return "", err
	}
	document := egret.KeyRotation{
		KeyUse: keyUseStatement,
		Keys: []egret.KeyEntry{{
			KeyID: pinnedKid, Scheme: string(dsse.SchemeECDSAP256SHA256), PublicKey: pemKey,
		}},
		Freshness:       d.fresh(d.next()),
		ContractVersion: egret.ContractVersion,
	}
	return sign(signer, dsse.PayloadTypeC9KeyRotation, document)
}

// publicPEM is a public key as the PEM text a key entry carries.
func publicPEM(public crypto.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})), nil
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

// documentKeyOf reads the stand-in's statement key from its PKCS8 DER base64. It is an ECDSA P-256 key, the one the
// connector pins under egret-1.
func documentKeyOf(encoded string) (*ecdsa.PrivateKey, error) {
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("the stand-in document key is not an ECDSA P-256 key")
	}
	return key, nil
}
