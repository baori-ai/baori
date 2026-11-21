package stepup

import (
	"context"
	"encoding/json"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

// ContractVersion is the protocol contract version a confirmation names.
const ContractVersion = "1"

// confirmLife is the longest a confirmation may live from its issue time to its expiry.
const confirmLife = 5 * time.Minute

// ConfirmationClaims are the claims of a signed confirmation, as packages/contract/schema/protocol/confirmation.json
// names them.
type ConfirmationClaims struct {
	Issuer          string   `json:"iss"`
	Audience        string   `json:"aud"`
	Subject         string   `json:"sub"`
	Challenge       string   `json:"challenge"`
	ActionDigest    string   `json:"action_digest"`
	AMR             []string `json:"amr"`
	AuthTime        int64    `json:"auth_time"`
	IssuedAt        int64    `json:"iat"`
	Expires         int64    `json:"exp"`
	ContractVersion string   `json:"contract_version"`
}

// SignedConfirmations verifies confirmations an issuer signs: its address, the one key set it is pinned to, and the
// name the guard gives its people, joined to the subject by #.
type SignedConfirmations struct {
	Issuer string
	Name   string
	Keys   signing.KeyLookup
}

// VerifyConfirmation checks the signature under the pinned keys, the issuer, the environment as audience, the
// challenge, the action digest, the person, a life of at most five minutes around now and the contract version.
func (s SignedConfirmations) VerifyConfirmation(_ context.Context, confirmation string, want Expected) (Signed, error) {
	if s.Keys == nil {
		return Signed{}, ErrConfirmation
	}
	payload, _, err := signing.VerifyJWT(confirmation, s.Keys)
	var c ConfirmationClaims
	if err != nil || json.Unmarshal(payload, &c) != nil || !c.holds(s, want) {
		return Signed{}, ErrConfirmation
	}
	return Signed{Person: s.Name + "#" + c.Subject, AuthTime: time.Unix(c.AuthTime, 0), AMR: c.AMR}, nil
}

func (c ConfirmationClaims) holds(s SignedConfirmations, want Expected) bool {
	return c.Issuer == s.Issuer && c.Audience == want.Environment && want.Environment != "" &&
		c.Challenge == want.Challenge && c.ActionDigest == want.Digest && s.Name+"#"+c.Subject == want.Person &&
		c.Subject != "" && c.ContractVersion == ContractVersion && c.within(want.Now)
}

// within says the confirmation lives at most five minutes and now falls in its life, give or take the tolerance.
func (c ConfirmationClaims) within(at time.Time) bool {
	slack := int64(confirmTolerance / time.Second)
	now := at.Unix()
	return c.Expires > 0 && c.Expires-c.IssuedAt <= int64(confirmLife/time.Second) && now <= c.Expires+slack &&
		now >= c.IssuedAt-slack
}
