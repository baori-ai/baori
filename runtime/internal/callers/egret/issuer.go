// Package egret is Egret as a named issuer of the console sign-in, the brief-37 exchange. The browser only ever carries
// a one-time code back from Egret; the guard exchanges it by calling Egret itself, signed with the connector key and
// with the secret part of the attempt it kept on the server, and gets an identity statement signed with Egret's
// pinned token key. The statement is checked for the environment as audience, the company, the attempt and nonce, a
// life of at most five minutes, a permission snapshot no older than the last seen, and when and how the person signed
// in. The statement proves who; what they may do comes from the guard's own verified snapshot. No code, secret,
// statement or confirmation is ever logged, kept past its use or part of an error.
package egret

import (
	"crypto/ecdsa"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ContractVersion is the connector-link contract version a statement names.
const ContractVersion = "1"

// The bounds of a statement: its longest life, and the clock tolerance either way.
const (
	statementLife = 5 * time.Minute
	tolerance     = 60 * time.Second
)

// The refusal codes of a statement, each a word only.
const (
	CodeSignature     = "bad-signature"
	CodeWrongIssuer   = "wrong-issuer"
	CodeWrongAudience = "wrong-audience"
	CodeWrongCompany  = "wrong-company"
	CodeWrongAttempt  = "wrong-attempt"
	CodeWrongNonce    = "wrong-nonce"
	CodeExpired       = "expired"
	CodeStaleSnapshot = "stale-snapshot"
	CodeNoMethod      = "no-auth-method"
	CodeVersion       = "wrong-contract-version"
	CodeExchange      = "exchange-refused"
)

// Refusal is a refused statement or exchange, by its code alone.
type Refusal struct {
	Code string
}

func (r Refusal) Error() string {
	return "the Egret sign-in was refused: " + r.Code
}

// Statement is the identity statement as packages/contract/schema/protocol/identity-statement.json names its claims.
type Statement struct {
	Issuer          string   `json:"iss"`
	Audience        string   `json:"aud"`
	Subject         string   `json:"sub"`
	Company         string   `json:"company"`
	SnapshotVersion string   `json:"snapshot_version"`
	AuthTime        int64    `json:"auth_time"`
	AMR             []string `json:"amr"`
	Nonce           string   `json:"nonce"`
	Attempt         string   `json:"attempt"`
	IssuedAt        int64    `json:"iat"`
	Expires         int64    `json:"exp"`
	ContractVersion string   `json:"contract_version"`
}

// Options wire the Egret issuer: the console config naming it, Egret's pinned token keys, the connector key the
// exchange is signed with, the fenced network to Egret, the clock, the guard's own verified snapshot version, and the
// holder of step-up confirmations with the digest of each challenge.
type Options struct {
	Console  callers.Console
	Keys     signing.KeyLookup
	Key      *ecdsa.PrivateKey
	Network  http.RoundTripper
	Now      func() time.Time
	Snapshot func() string
	Holder   console.Holder
	Digest   func(challengeID string) (string, error)
}

// Issuer is Egret as the console's issuer. It is the console's Exchanger.
type Issuer struct {
	options Options
	mu      sync.Mutex
	seen    uint64
}

// New returns the Egret issuer.
func New(options Options) *Issuer {
	if options.Now == nil {
		options.Now = time.Now
	}
	return &Issuer{options: options}
}

var _ console.Exchanger = (*Issuer)(nil)

// Attempt is the attempt id a started sign-in answers: the digest of its state, which Egret computes from the state the
// browser carried, so the secret part never leaves the guard.
func Attempt(started store.ConsolePending) string {
	return started.Digest
}

// Verify checks a statement for a started sign-in and gives the person it names, with when and how they signed in.
func (i *Issuer) Verify(token string, started store.ConsolePending) (callers.Person, error) {
	if i.options.Keys == nil {
		return callers.Person{}, Refusal{Code: CodeSignature}
	}
	payload, _, err := signing.VerifyJWT(token, i.options.Keys)
	var said Statement
	if err != nil || json.Unmarshal(payload, &said) != nil {
		return callers.Person{}, Refusal{Code: CodeSignature}
	}
	if code := i.refusal(said, started); code != "" {
		return callers.Person{}, Refusal{Code: code}
	}
	if !i.fresher(said.SnapshotVersion) {
		return callers.Person{}, Refusal{Code: CodeStaleSnapshot}
	}
	return callers.Person{
		Kind: callers.KindUser, Issuer: i.options.Console.Issuer.Name, Subject: said.Subject,
		AuthTime: time.Unix(said.AuthTime, 0), AMR: said.AMR,
	}, nil
}

// refusal is the first claim of a statement that does not hold, as its code, or nothing when every claim holds.
func (i *Issuer) refusal(said Statement, started store.ConsolePending) string {
	c := i.options.Console
	checks := []struct {
		holds bool
		code  string
	}{
		{said.Issuer == c.Issuer.URL && c.Issuer.URL != "", CodeWrongIssuer},
		{said.Audience == c.Environment && c.Environment != "", CodeWrongAudience},
		{said.Company == c.Company && c.Company != "", CodeWrongCompany},
		{said.Attempt == Attempt(started) && said.Attempt != "", CodeWrongAttempt},
		{said.Nonce == started.Nonce && said.Nonce != "", CodeWrongNonce},
		{said.ContractVersion == ContractVersion, CodeVersion},
		{i.within(said), CodeExpired},
		{said.AuthTime > 0 && len(said.AMR) > 0 && said.Subject != "", CodeNoMethod},
	}
	for _, check := range checks {
		if !check.holds {
			return check.code
		}
	}
	return ""
}

// within says the statement lives at most five minutes and now falls in its life, give or take the tolerance.
func (i *Issuer) within(said Statement) bool {
	now := i.options.Now()
	issued, expires := time.Unix(said.IssuedAt, 0), time.Unix(said.Expires, 0)
	return said.Expires > said.IssuedAt && expires.Sub(issued) <= statementLife &&
		!now.Before(issued.Add(-tolerance)) && !now.After(expires.Add(tolerance))
}

// fresher says a statement's snapshot version is no older than the guard's own verified snapshot nor the newest any
// statement named, and remembers it as the newest.
func (i *Issuer) fresher(version string) bool {
	named, err := strconv.ParseUint(version, 10, 64)
	if err != nil {
		return false
	}
	if i.options.Snapshot != nil {
		own, err := strconv.ParseUint(i.options.Snapshot(), 10, 64)
		if err == nil && named < own {
			return false
		}
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if named < i.seen {
		return false
	}
	i.seen = named
	return true
}

// readLimited reads at most limit bytes of an answer.
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, limit))
}
