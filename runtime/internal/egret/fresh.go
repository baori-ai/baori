package egret

import (
	"crypto/rand"
	"encoding/base64"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// Skew is how far a document's issued_at may be ahead of the receiver's clock, and how long past expires_at it is
// still read, so two clocks a little apart agree.
const Skew = 60 * time.Second

// The longest a signed document may live from issued_at to expires_at: an hour for a C9 document, and five minutes for
// the Egret sign-in identity statement and a step-up confirmation.
const (
	MaxLifetime   = time.Hour
	ShortLifetime = 5 * time.Minute
)

// nonceBytes is how many random bytes a nonce carries: 128 bits.
const nonceBytes = 16

// Freshness is what every signed C9 payload carries inside its signed bytes: when it was issued and expires in UTC, a
// nonce of at least 128 random bits, and a sequence that rises per enrolment, signer key id and document type. It is
// $defs.freshness of common.json.
type Freshness struct {
	IssuedAt  string `json:"issued_at"`
	ExpiresAt string `json:"expires_at"`
	Nonce     string `json:"nonce"`
	Sequence  int64  `json:"sequence"`
}

// NewFreshness returns the freshness of a document issued now that lives for a lifetime, with a fresh nonce and the
// sequence given.
func NewFreshness(now time.Time, lifetime time.Duration, sequence int64) Freshness {
	return Freshness{
		IssuedAt:  utc(now),
		ExpiresAt: utc(now.Add(lifetime)),
		Nonce:     NewNonce(),
		Sequence:  sequence,
	}
}

// NewNonce returns 128 random bits as base64url without padding.
func NewNonce() string {
	raw := make([]byte, nonceBytes)
	_, _ = rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}

func utc(at time.Time) string {
	return at.UTC().Format(time.RFC3339Nano)
}

// readUTC reads a time in UTC ending in Z, the utcTime of common.json; any other offset does not read.
func readUTC(text string) (time.Time, bool) {
	if !strings.HasSuffix(text, "Z") {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, text)
	return at, err == nil
}

// LifetimeOf is the longest lifetime a document of a payload type may have.
func LifetimeOf(pt dsse.PayloadType) time.Duration {
	if pt == dsse.PayloadTypeC9IdentityStatement || pt == dsse.PayloadTypeC9Confirmation {
		return ShortLifetime
	}
	return MaxLifetime
}

// shaped says whether the freshness fields are present and read: both times in UTC, a nonce of 22 to 128 base64url
// characters and a sequence of at least one.
func (f Freshness) shaped() bool {
	_, issuedOK := readUTC(f.IssuedAt)
	_, expiresOK := readUTC(f.ExpiresAt)
	return issuedOK && expiresOK && validNonce(f.Nonce) && f.Sequence >= 1
}

// noncePattern is the nonce of $defs.freshness: 22 to 128 base64url characters without padding.
var noncePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{22,128}$`)

func validNonce(nonce string) bool {
	return noncePattern.MatchString(nonce)
}

// Within checks the window at now: refused with document-window when issued_at is more than 60 seconds ahead, now is
// more than 60 seconds past expires_at, expires_at is before issued_at, or the document lives longer than the
// lifetime. A field that does not read is document-shape.
func (f Freshness) Within(now time.Time, lifetime time.Duration) error {
	issued, issuedOK := readUTC(f.IssuedAt)
	expires, expiresOK := readUTC(f.ExpiresAt)
	if !issuedOK || !expiresOK {
		return ErrShape
	}
	if issued.After(now.Add(Skew)) || now.After(expires.Add(Skew)) || expires.Before(issued) ||
		expires.Sub(issued) > lifetime {
		return ErrWindow
	}
	return nil
}

// keepUntil is when a nonce may leave the store: 60 seconds after its document expires, past which the window check
// refuses the document anyway.
func (f Freshness) keepUntil() time.Time {
	expires, _ := readUTC(f.ExpiresAt)
	return expires.Add(Skew)
}

// Ledger is what a receiver keeps to refuse a replayed or older document: the last sequence per enrolment, signer key
// id and document type, and each nonce seen until its document expires plus 60 seconds. It is persisted with the rest
// of the state, so a restart never accepts an older document. Every method returns a new ledger and leaves the
// receiver unchanged, so a state copied before a change still compares apart.
type Ledger struct {
	Sequences map[string]int64  `json:"sequences,omitempty"`
	Nonces    map[string]string `json:"nonces,omitempty"`
}

// counterKey names one sequence counter: an enrolment, a signer key id and a document type.
func counterKey(enrolment, keyID string, pt dsse.PayloadType) string {
	return enrolment + "\n" + keyID + "\n" + string(pt)
}

// Last is the last sequence accepted for an enrolment, signer key id and document type, zero before the first.
func (l Ledger) Last(enrolment, keyID string, pt dsse.PayloadType) int64 {
	return l.Sequences[counterKey(enrolment, keyID, pt)]
}

// Admit checks, in this order, that the nonce was not seen before (document-replay) and that the sequence is above the
// last accepted for the enrolment, signer and document type (document-older). It records nothing.
func (l Ledger) Admit(enrolment string, v Verified, now time.Time) error {
	if until, seen := l.Nonces[v.Fresh.Nonce]; seen && !expired(until, now) {
		return ErrReplay
	}
	if v.Fresh.Sequence <= l.Last(enrolment, v.KeyID, v.Type) {
		return ErrOlder
	}
	return nil
}

// Record returns the ledger with the document's nonce kept until it expires plus 60 seconds and its sequence as the
// last accepted, and with every nonce whose time has passed dropped.
func (l Ledger) Record(enrolment string, v Verified, now time.Time) Ledger {
	next := l.Evict(now)
	if next.Sequences == nil {
		next.Sequences = map[string]int64{}
	}
	if next.Nonces == nil {
		next.Nonces = map[string]string{}
	}
	next.Sequences[counterKey(enrolment, v.KeyID, v.Type)] = v.Fresh.Sequence
	next.Nonces[v.Fresh.Nonce] = utc(v.Fresh.keepUntil())
	return next
}

// Next returns the ledger with the outbound sequence of an enrolment, signer and document type raised by one, and that
// sequence, so every document this side signs rises across restarts.
func (l Ledger) Next(enrolment, keyID string, pt dsse.PayloadType) (Ledger, int64) {
	next := l.copied()
	if next.Sequences == nil {
		next.Sequences = map[string]int64{}
	}
	key := "out\n" + counterKey(enrolment, keyID, pt)
	next.Sequences[key]++
	return next, next.Sequences[key]
}

// Evict returns the ledger without the nonces whose time has passed.
func (l Ledger) Evict(now time.Time) Ledger {
	next := l.copied()
	for nonce, until := range next.Nonces {
		if expired(until, now) {
			delete(next.Nonces, nonce)
		}
	}
	return next
}

// ReEnrolled returns the ledger with every counter of any other enrolment deleted, so a re-enrolled connector starts
// each sequence again and the old enrolment's counters are gone.
func (l Ledger) ReEnrolled(enrolment string) Ledger {
	next := l.copied()
	for key := range next.Sequences {
		if !strings.HasPrefix(key, enrolment+"\n") && !strings.HasPrefix(key, "out\n"+enrolment+"\n") {
			delete(next.Sequences, key)
		}
	}
	return next
}

// Size is how many nonces the ledger holds.
func (l Ledger) Size() int {
	return len(l.Nonces)
}

func (l Ledger) copied() Ledger {
	next := Ledger{}
	if l.Sequences != nil {
		next.Sequences = maps.Clone(l.Sequences)
	}
	if l.Nonces != nil {
		next.Nonces = maps.Clone(l.Nonces)
	}
	return next
}

func expired(until string, now time.Time) bool {
	at, ok := readUTC(until)
	return !ok || now.After(at)
}

// NewEnrolmentID returns a fresh enrolment id: 128 random bits as hex, prefixed so it reads as an id.
func NewEnrolmentID() string {
	raw := make([]byte, nonceBytes)
	_, _ = rand.Read(raw)
	id := "enrol-"
	for _, b := range raw {
		id += strconv.FormatUint(uint64(b)|0x100, 16)[1:]
	}
	return id
}
