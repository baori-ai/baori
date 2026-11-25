// Package stepup is the console's step-up and action-bound confirmation. A guarded action is never done on the
// strength of a session: each of the closed list of kinds is asked again every time, through a single-use challenge
// naming a digest of the exact action, the environment, the person and an expiry of minutes, redeemed once with a
// confirmation that names that challenge and that digest. Freshness is read from the identity statement's auth_time
// and amr, never from the session's bounds. Every clock rule reads the injected clock. No confirmation, body or secret
// value is ever logged, audited or part of an error.
package stepup

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// Kind is one kind of guarded action, from the closed list.
type Kind string

// The closed list of guarded action kinds. Each is asked again every time, with no window reuse.
const (
	KindSecret             Kind = "secret"
	KindProductionChange   Kind = "production-change"
	KindDeploy             Kind = "deploy"
	KindDelete             Kind = "delete"
	KindApproverChange     Kind = "approver-change"
	KindCloudAccountChange Kind = "cloud-account-change"
	KindSubjectShow        Kind = "subject-show"
	KindSubjectErase       Kind = "subject-erase"
	KindSubjectCorrect     Kind = "subject-correct"
	KindHighRiskApproval   Kind = "high-risk-approval"
)

// Kinds is the closed list, in its fixed order.
func Kinds() []Kind {
	return []Kind{
		KindSecret, KindProductionChange, KindDeploy, KindDelete, KindApproverChange, KindCloudAccountChange,
		KindSubjectShow, KindSubjectErase, KindSubjectCorrect, KindHighRiskApproval,
	}
}

// Valid says the kind is on the closed list.
func (k Kind) Valid() bool {
	return slices.Contains(Kinds(), k)
}

// Action is the exact action a confirmation is bound to: its kind, its target and the SHA-256 of its canonical body.
type Action struct {
	Kind     Kind
	Target   string
	BodyHash string
}

// Digest is the lowercase hex SHA-256 of an action in one environment, each part on its own line, so a confirmation
// for one action, target, body or environment never matches another.
func Digest(a Action, environment string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		"baori-step-up-1", string(a.Kind), a.Target, a.BodyHash, environment,
	}, "\n")))
	return hex.EncodeToString(sum[:])
}

// BodyHash is the lowercase hex SHA-256 of a request body in canonical form: a JSON body is decoded and written again
// with its keys sorted and no spaces, any other body is hashed as it came.
func BodyHash(body []byte) string {
	canonical := body
	var value any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if decoder.Decode(&value) == nil && !decoder.More() {
		if written, err := json.Marshal(value); err == nil {
			canonical = written
		}
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

// The defaults of a gate whose config names none.
const (
	DefaultIdleWindow   = 60 * time.Minute
	DefaultMaxWindow    = 8 * time.Hour
	DefaultChallengeTTL = 5 * time.Minute
	DefaultPromptPath   = "/console/step-up"
	MethodPasskey       = "webauthn"
)

// confirmTolerance is how much earlier than its challenge a confirmation's auth_time may be, for clock skew.
const confirmTolerance = 60 * time.Second

// Config is a gate's policy: the idle window and the most a sign-in vouches for, measured from auth_time, how long a
// challenge lives, the accepted methods with the passkey first, the one environment digests are bound to, the path of
// the step-up prompt, and where audit records go.
type Config struct {
	IdleWindow     time.Duration
	MaxWindow      time.Duration
	ChallengeTTL   time.Duration
	PasskeyMethods []string
	Environment    string
	PromptPath     string
	Audit          func(AuditRecord)
}

func (c Config) withDefaults() Config {
	if c.IdleWindow <= 0 {
		c.IdleWindow = DefaultIdleWindow
	}
	if c.MaxWindow <= 0 {
		c.MaxWindow = DefaultMaxWindow
	}
	if c.ChallengeTTL <= 0 {
		c.ChallengeTTL = DefaultChallengeTTL
	}
	if len(c.PasskeyMethods) == 0 {
		c.PasskeyMethods = []string{MethodPasskey, "hwk", "uv"}
	}
	if c.PromptPath == "" {
		c.PromptPath = DefaultPromptPath
	}
	return c
}

// Record is one challenge as the store keeps it: who it is for, the digest it is bound to, when it was made and
// expires, whether it was used, and a confirmation held for it server side, never shown to a browser.
type Record struct {
	ID           string
	Person       string
	Digest       string
	Kind         Kind
	Target       string
	CreatedAt    time.Time
	ExpiresAt    time.Time
	Used         bool
	Confirmation string
}

// Store keeps challenges. UseChallenge marks a challenge used in one write and says false when it already was, so two
// redeems racing each other let exactly one through.
type Store interface {
	SaveChallenge(ctx context.Context, r Record) error
	Challenge(ctx context.Context, id string) (Record, error)
	HoldConfirmation(ctx context.Context, id, confirmation string) error
	UseChallenge(ctx context.Context, id string) (bool, error)
}

// Expected is what a confirmation must name: the challenge, the action digest, the person and the environment, at now.
type Expected struct {
	Challenge   string
	Digest      string
	Person      string
	Environment string
	Now         time.Time
}

// Signed is how and when a person signed in, as an identity statement or a confirmation says: the person, auth_time,
// amr, the last time they were active in the console, and the verified signed document it came from, when one did,
// whose nonce the gate refuses a second time.
type Signed struct {
	Person     string
	AuthTime   time.Time
	AMR        []string
	LastActive time.Time
	Document   egret.Verified
}

// ConfirmationVerifier checks a confirmation against what it must name and gives how the person confirmed.
type ConfirmationVerifier interface {
	VerifyConfirmation(ctx context.Context, confirmation string, want Expected) (Signed, error)
}

// Challenge is a challenge as a caller sees it: its id, the digest it is bound to, the prompt address and its expiry.
type Challenge struct {
	ID        string
	Digest    string
	URL       string
	ExpiresAt time.Time
}

// The ways a redeem is refused, each with the HTTP code the gate answers with.
var (
	ErrMismatch     = errors.New("confirmation_mismatch")
	ErrUsed         = errors.New("challenge_used")
	ErrExpired      = errors.New("challenge_expired")
	ErrUnknown      = errors.New("challenge_unknown")
	ErrInvalidKind  = errors.New("the action kind is not on the closed list")
	ErrNoPerson     = errors.New("no signed-in person")
	ErrConfirmation = errors.New("the confirmation does not verify")
	ErrReplay       = errors.New(CodeReplay)
	ErrOlder        = errors.New(CodeOlder)
	ErrJWSRefused   = errors.New(CodeJWSRefused)
)

// The answer codes of a confirmation refused by the nonce and sequence rule or sent as a compact JWS.
const (
	CodeReplay     = "document-replay"
	CodeOlder      = "document-older"
	CodeJWSRefused = "jws-refused"
)

// SentenceJWS is what a person whose confirmation came as a compact JWS is told: this release takes DSSE alone, so
// they sign in again, and an administrator updates Egret when it repeats.
const SentenceJWS = "This confirmation came in a format this runtime no longer accepts; sign in again to confirm, " +
	"and if this repeats, ask your administrator to update Egret."

// Gate is the step-up policy over a store, a clock, a confirmation verifier and the ledger of confirmations taken.
type Gate struct {
	cfg     Config
	store   Store
	clock   seams.Clock
	verify  ConfirmationVerifier
	replays *Replays
}

// New returns a gate with the config's defaults filled in.
func New(cfg Config, store Store, clock seams.Clock, verify ConfirmationVerifier) *Gate {
	return &Gate{cfg: cfg.withDefaults(), store: store, clock: clock, verify: verify, replays: &Replays{}}
}

// Config is the gate's policy with its defaults.
func (g *Gate) Config() Config {
	return g.cfg
}

// Challenge makes a single-use challenge for one person and one action, bound to the action's digest in the gate's
// environment, expiring after the challenge lifetime.
func (g *Gate) Challenge(ctx context.Context, person string, a Action) (Challenge, error) {
	if !a.Kind.Valid() {
		return Challenge{}, ErrInvalidKind
	}
	if person == "" {
		return Challenge{}, ErrNoPerson
	}
	id := randomID()
	now := g.clock.Now()
	record := Record{
		ID: id, Person: person, Digest: Digest(a, g.cfg.Environment), Kind: a.Kind, Target: a.Target,
		CreatedAt: now, ExpiresAt: now.Add(g.cfg.ChallengeTTL),
	}
	if err := g.store.SaveChallenge(ctx, record); err != nil {
		return Challenge{}, err
	}
	g.audit(AuditRecord{Who: person, Kind: a.Kind, Target: a.Target, Outcome: OutcomeAsked, At: now})
	return Challenge{
		ID: id, Digest: record.Digest, ExpiresAt: record.ExpiresAt,
		URL: g.cfg.PromptPath + "?challenge=" + url.QueryEscape(id),
	}, nil
}

// Redeem spends a challenge on one action with a confirmation: another action is a mismatch and leaves the challenge
// as it was, a used challenge is used, a late one expired, and a confirmation that does not name this challenge, this
// digest and this person, or that was not made by an accepted method after the challenge, is a mismatch. A signed
// confirmation is taken once: offered again, as a double submit or a back-and-resubmit, it is document-replay by its
// nonce, so the action runs once, and a fresh step-up for the same person still succeeds.
func (g *Gate) Redeem(ctx context.Context, challengeID, confirmation string, a Action) error {
	record, err := g.store.Challenge(ctx, challengeID)
	if err != nil {
		return ErrUnknown
	}
	now := g.clock.Now()
	refused := func(cause error) error {
		g.audit(AuditRecord{Who: record.Person, Kind: a.Kind, Target: a.Target, Outcome: cause.Error(), At: now})
		return cause
	}
	if confirmation == "" {
		confirmation = record.Confirmation
	}
	switch {
	case Digest(a, g.cfg.Environment) != record.Digest:
		return refused(ErrMismatch)
	case record.Used:
		return refused(g.usedOrReplayed(ctx, confirmation, record, now))
	case !now.Before(record.ExpiresAt):
		return refused(ErrExpired)
	}
	signed, err := g.confirmed(ctx, confirmation, record, now)
	if err != nil {
		return refused(err)
	}
	if err := g.replays.Take(record.Person, signed.Document, now); err != nil {
		return refused(ledgerError(err))
	}
	if first, err := g.store.UseChallenge(ctx, challengeID); err != nil || !first {
		return refused(ErrUsed)
	}
	g.audit(AuditRecord{
		Who: record.Person, Kind: a.Kind, Target: a.Target, Outcome: OutcomeConfirmed, Method: firstOf(signed.AMR),
		At: now,
	})
	return nil
}

// usedOrReplayed is why a used challenge is refused: document-replay when the confirmation offered is one the gate
// already took, else used.
func (g *Gate) usedOrReplayed(ctx context.Context, confirmation string, record Record, now time.Time) error {
	if confirmation == "" {
		return ErrUsed
	}
	signed, err := g.confirmed(ctx, confirmation, record, now)
	if err == nil && g.replays.Seen(record.Person, signed.Document, now) {
		return ErrReplay
	}
	return ErrUsed
}

// ledgerError is the gate's error for a confirmation the ledger refused.
func ledgerError(err error) error {
	if errors.Is(err, egret.ErrReplay) {
		return ErrReplay
	}
	return ErrOlder
}

func (g *Gate) confirmed(ctx context.Context, confirmation string, record Record, now time.Time) (Signed, error) {
	if confirmation == "" || g.verify == nil {
		return Signed{}, ErrMismatch
	}
	signed, err := g.verify.VerifyConfirmation(ctx, confirmation, Expected{
		Challenge: record.ID, Digest: record.Digest, Person: record.Person, Environment: g.cfg.Environment, Now: now,
	})
	if errors.Is(err, ErrJWSRefused) {
		return Signed{}, ErrJWSRefused
	}
	if err != nil || signed.Person != record.Person || !g.accepted(signed.AMR) ||
		signed.AuthTime.Before(record.CreatedAt.Add(-confirmTolerance)) || signed.AuthTime.After(now.Add(confirmTolerance)) {
		return Signed{}, ErrMismatch
	}
	return signed, nil
}

// accepted says a sign-in used one of the gate's methods.
func (g *Gate) accepted(amr []string) bool {
	return slices.ContainsFunc(amr, func(method string) bool { return slices.Contains(g.cfg.PasskeyMethods, method) })
}

// Bound gives the challenge record of an id, the action it restates and the digest it is bound to, never its held
// confirmation.
func (g *Gate) Bound(ctx context.Context, challengeID string) (Record, error) {
	record, err := g.store.Challenge(ctx, challengeID)
	if err != nil {
		return Record{}, ErrUnknown
	}
	record.Confirmation = ""
	return record, nil
}

// Hold keeps a confirmation fetched server side for a challenge, so the browser only ever carries the challenge id.
func (g *Gate) Hold(ctx context.Context, challengeID, confirmation string) error {
	return g.store.HoldConfirmation(ctx, challengeID, confirmation)
}

// Verdict is how fresh a sign-in is judged.
type Verdict int

// The verdicts: fresh enough, asked to step up, or asked to sign in again.
const (
	VerdictFresh Verdict = iota
	VerdictStepUp
	VerdictSignIn
)

// Judge reads freshness from auth_time and amr alone: no auth time, no accepted method or a sign-in at least the most
// a sign-in vouches for is a new sign-in; idle at least the idle window since the later of auth_time and the last
// activity is a step-up; anything else is fresh. Session bounds play no part.
func (g *Gate) Judge(s Signed) Verdict {
	now := g.clock.Now()
	if s.AuthTime.IsZero() || s.AuthTime.After(now.Add(confirmTolerance)) || !g.accepted(s.AMR) ||
		now.Sub(s.AuthTime) >= g.cfg.MaxWindow {
		return VerdictSignIn
	}
	active := s.AuthTime
	if s.LastActive.After(active) {
		active = s.LastActive
	}
	if now.Sub(active) >= g.cfg.IdleWindow {
		return VerdictStepUp
	}
	return VerdictFresh
}

func randomID() string {
	raw := make([]byte, 24)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

func firstOf(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
