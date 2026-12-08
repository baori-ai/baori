// Package egret is Egret as a named issuer of the console sign-in, the brief-37 exchange. The browser only ever carries
// a one-time code back from Egret; the guard exchanges it by calling Egret itself, signed with the connector key and
// with the secret part of the attempt it kept on the server, and gets an identity statement Egret signs with its
// pinned token key as a DSSE envelope with payload type application/vnd.baori.c9.identity-statement.v1+json. The
// envelope is verified before the statement is read; then it is checked for the environment as audience, the company,
// the attempt, a life of at most five minutes with 60 seconds of skew, a nonce not seen before and a sequence above the
// last for the person, a permission snapshot no older than the last seen, and when and how the person signed in. A
// statement sent as a compact JWS is refused with jws-refused and a sentence telling the person to sign in again. The
// statement proves who; what they may do comes from the guard's own verified snapshot. No code, secret, statement or
// confirmation is ever logged, kept past its use or part of an error.
package egret

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	baoriegret "github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ContractVersion is the connector-link contract version a statement names.
const ContractVersion = "1"

// The refusal codes of a statement, each a word only.
const (
	CodeSignature     = "bad-signature"
	CodeWrongIssuer   = "wrong-issuer"
	CodeWrongAudience = "wrong-audience"
	CodeWrongCompany  = "wrong-company"
	CodeWrongAttempt  = "wrong-attempt"
	CodeExpired       = "expired"
	CodeShape         = "document-shape"
	CodeReplay        = "document-replay"
	CodeOlder         = "document-older"
	CodeJWSRefused    = "jws-refused"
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

// Sentence says what the person does next. A statement sent as a compact JWS came from an Egret not yet on DSSE: the
// person signs in again, and an administrator updates Egret when it repeats.
func (r Refusal) Sentence() string {
	if r.Code == CodeJWSRefused {
		return "This sign-in came in a format this runtime no longer accepts; sign in again, and if this repeats, " +
			"ask your administrator to update Egret."
	}
	return "The sign-in was refused; sign in again."
}

// Statement is the identity statement as packages/contract/schema/protocol/identity-statement.json names its claims,
// with the freshness inside the signed bytes.
type Statement struct {
	Issuer          string   `json:"iss"`
	Audience        string   `json:"aud"`
	Subject         string   `json:"sub"`
	Company         string   `json:"company"`
	SnapshotVersion string   `json:"snapshot_version"`
	AuthTime        int64    `json:"auth_time"`
	AMR             []string `json:"amr"`
	Attempt         string   `json:"attempt"`
	baoriegret.Freshness
	ContractVersion string `json:"contract_version"`
}

// Options wire the Egret issuer: the console config naming it, Egret's pinned token keys, the connector key the
// exchange is signed with, the fenced network to Egret, the clock, the guard's own verified snapshot version, and the
// holder of step-up confirmations with the digest of each challenge.
type Options struct {
	Console  callers.Console
	Keys     signing.KeyLookup
	Key      cryptojob.PrivateKey
	Network  http.RoundTripper
	Now      func() time.Time
	Snapshot func() string
	Holder   console.Holder
	Digest   func(challengeID string) (string, error)
}

// Issuer is Egret as the console's issuer, with the newest snapshot version a statement named and the ledger of
// statements taken. It is the console's Exchanger.
type Issuer struct {
	options Options
	mu      sync.Mutex
	seen    uint64
	replays stepup.Replays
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

// Verify checks a statement for a started sign-in and gives the person it names, with when and how they signed in:
// the envelope first, then the claims, then the nonce and sequence, then the snapshot version.
func (i *Issuer) Verify(envelope string, started store.ConsolePending) (callers.Person, error) {
	var said Statement
	now := i.options.Now()
	verified, err := stepup.VerifyEgret(i.options.Keys, dsse.PayloadTypeC9IdentityStatement, envelope, now, &said)
	if err != nil {
		return callers.Person{}, Refusal{Code: codeOf(err)}
	}
	if code := i.refusal(said, started); code != "" {
		return callers.Person{}, Refusal{Code: code}
	}
	person := i.options.Console.Issuer.Name + "#" + said.Subject
	if err := i.replays.Take(person, verified, now); err != nil {
		return callers.Person{}, Refusal{Code: codeOf(err)}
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
		{said.ContractVersion == ContractVersion, CodeVersion},
		{said.AuthTime > 0 && len(said.AMR) > 0 && said.Subject != "", CodeNoMethod},
	}
	for _, check := range checks {
		if !check.holds {
			return check.code
		}
	}
	return ""
}

// codeOf is the refusal code of a statement that did not verify or was taken before: jws-refused for a compact JWS,
// expired outside its window, document-shape, document-replay or document-older by name, and bad-signature for every
// other signature refusal.
func codeOf(err error) string {
	named := map[baoriegret.Refusal]string{
		{Code: string(dsse.CodeJWSRefused)}: CodeJWSRefused, baoriegret.ErrWindow: CodeExpired,
		baoriegret.ErrShape: CodeShape, baoriegret.ErrReplay: CodeReplay, baoriegret.ErrOlder: CodeOlder,
	}
	var refusal baoriegret.Refusal
	if errors.As(err, &refusal) {
		if code, ok := named[refusal]; ok {
			return code
		}
	}
	return CodeSignature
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
