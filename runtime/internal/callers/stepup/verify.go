package stepup

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// ContractVersion is the protocol contract version a confirmation names.
const ContractVersion = "1"

// maxNamedKeys is the most distinct key ids of one envelope looked up in the issuer's key set, so an envelope naming
// many keys cannot make the guard fetch the key set again and again.
const maxNamedKeys = 4

// ConfirmationClaims are the claims of a signed confirmation, as packages/contract/schema/protocol/confirmation.json
// names them, with the freshness inside the signed bytes. It travels as a DSSE envelope with payload type
// application/vnd.baori.c9.confirmation.v1+json and lives at most five minutes.
type ConfirmationClaims struct {
	Issuer       string   `json:"iss"`
	Audience     string   `json:"aud"`
	Subject      string   `json:"sub"`
	Challenge    string   `json:"challenge"`
	ActionDigest string   `json:"action_digest"`
	AMR          []string `json:"amr"`
	AuthTime     int64    `json:"auth_time"`
	egret.Freshness
	ContractVersion string `json:"contract_version"`
}

// SignedConfirmations verifies confirmations an issuer signs: its address, the one key set it is pinned to, and the
// name the guard gives its people, joined to the subject by #.
type SignedConfirmations struct {
	Issuer string
	Name   string
	Keys   signing.KeyLookup
}

// VerifyConfirmation checks, in this order, the DSSE envelope's payload type and signature under the pinned keys with
// the shape and the five-minute window around now (a compact JWS is ErrJWSRefused), then the issuer, the environment
// as audience, the challenge, the action digest, the person and the contract version. The verified document rides on
// the answer, so the gate refuses its nonce a second time.
func (s SignedConfirmations) VerifyConfirmation(_ context.Context, confirmation string, want Expected) (Signed, error) {
	var c ConfirmationClaims
	verified, err := VerifyEgret(s.Keys, dsse.PayloadTypeC9Confirmation, confirmation, want.Now, &c)
	if IsJWS(err) {
		return Signed{}, ErrJWSRefused
	}
	if err != nil || !c.holds(s, want) {
		return Signed{}, ErrConfirmation
	}
	return Signed{
		Person: s.Name + "#" + c.Subject, AuthTime: time.Unix(c.AuthTime, 0), AMR: c.AMR, Document: verified,
	}, nil
}

func (c ConfirmationClaims) holds(s SignedConfirmations, want Expected) bool {
	return c.Issuer == s.Issuer && c.Audience == want.Environment && want.Environment != "" &&
		c.Challenge == want.Challenge && c.ActionDigest == want.Digest && s.Name+"#"+c.Subject == want.Person &&
		c.Subject != "" && c.ContractVersion == ContractVersion
}

// VerifyEgret checks one document Egret signs with its token key, an identity statement or a confirmation, through
// egret.VerifyDocument: the DSSE payload type and signature, then the shape, then the window with 60 seconds of skew
// and the five-minute lifetime of the payload type. The keys the envelope names are looked up in the issuer's one key
// set; only a P-256 key is taken, under ecdsa-p256-sha256, so the key entry decides the algorithm, never the envelope.
// Nothing reads the payload before the signature passes.
func VerifyEgret(keys signing.KeyLookup, pt dsse.PayloadType, raw string, now time.Time, into any) (egret.Verified,
	error,
) {
	pinned, err := egret.NewPinnedKeys(nil, namedKeys(keys, raw)...)
	if err != nil {
		return egret.Verified{}, err
	}
	return egret.VerifyDocument(pinned, pt, raw, now, into)
}

// namedKeys gives the key entries of the key ids an envelope's signatures name that the issuer's key set holds as
// P-256 keys. Only the key ids are read here; the signatures and the payload are dsse's to check.
func namedKeys(keys signing.KeyLookup, raw string) []dsse.Key {
	var named struct {
		Signatures []struct {
			KeyID string `json:"keyid"`
		} `json:"signatures"`
	}
	if keys == nil || json.Unmarshal([]byte(raw), &named) != nil {
		return nil
	}
	var entries []dsse.Key
	seen := map[string]bool{}
	for _, signature := range named.Signatures {
		if seen[signature.KeyID] || len(seen) == maxNamedKeys {
			continue
		}
		seen[signature.KeyID] = true
		jwk, err := keys(signature.KeyID)
		if err == nil && dsse.Fits(jwk.Public, dsse.SchemeECDSAP256SHA256) {
			entries = append(entries, dsse.Key{ID: signature.KeyID, Scheme: dsse.SchemeECDSAP256SHA256, Public: jwk.Public})
		}
	}
	return entries
}

// IsJWS says whether a refusal is jws-refused: the document came as a compact JWS, which this release no longer takes.
func IsJWS(err error) bool {
	var refusal egret.Refusal
	return errors.As(err, &refusal) && refusal.Code == string(dsse.CodeJWSRefused)
}

// Replays is the ledger of the documents Egret signs for people: each nonce kept until its document expires plus 60
// seconds, and the last sequence per person, signer and document type. It lives in this guard process; the durable
// single use of a challenge is the challenge store's.
type Replays struct {
	mu     sync.Mutex
	ledger egret.Ledger
}

// Take refuses a document whose nonce was seen before (egret.ErrReplay) or whose sequence is not above the last taken
// for the person (egret.ErrOlder), else records it. A document with no freshness, from a verifier that signs none, is
// taken as it is.
func (r *Replays) Take(person string, document egret.Verified, now time.Time) error {
	if document.Fresh.Nonce == "" {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.ledger.Admit(person, document, now); err != nil {
		return err
	}
	r.ledger = r.ledger.Record(person, document, now)
	return nil
}

// Seen says whether a document's nonce is still held, recording nothing.
func (r *Replays) Seen(person string, document egret.Verified, now time.Time) bool {
	if document.Fresh.Nonce == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return errors.Is(r.ledger.Admit(person, document, now), egret.ErrReplay)
}
