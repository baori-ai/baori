package egret

import (
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

func signedWith(t *testing.T, fresh Freshness, pt dsse.PayloadType) (Pinned, string) {
	t.Helper()
	doc := newKey(t)
	return pinnedOf(newKey(t), doc, kidEgret1), signEnv(t, doc, kidEgret1, pt, docClaims{Freshness: fresh})
}

func freshness(issued, expires time.Time) Freshness {
	return Freshness{IssuedAt: utc(issued), ExpiresAt: utc(expires), Nonce: NewNonce(), Sequence: 1}
}

// @obligation AC-45
// AC-45: on an injected clock, documents issued 60 and 61 seconds ahead, read 60 and 61 seconds past expires_at, an
// identity statement and a confirmation living 5 minutes and 5 minutes 1 second, and a desired state living 1 hour and
// 1 hour 1 second: in each pair the first is accepted and the second refused with document-window.
func TestFreshnessBoundaries(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	for _, p := range boundaryPairs(now) {
		pinned, accepted := signedWith(t, p.accept, p.pt)
		if _, err := VerifyDocument(pinned, p.pt, accepted, now, nil); err != nil {
			t.Errorf("%s: got %v for the first, want accepted", p.name, err)
		}
		pinned, refused := signedWith(t, p.reject, p.pt)
		if _, err := VerifyDocument(pinned, p.pt, refused, now, nil); !errors.Is(err, ErrWindow) {
			t.Errorf("%s: got %v for the second, want document-window", p.name, err)
		}
	}
	backwards := freshness(now, now.Add(-time.Second))
	if err := backwards.Within(now, MaxLifetime); !errors.Is(err, ErrWindow) {
		t.Errorf("got %v for expires_at before issued_at, want document-window", err)
	}
	local := Freshness{IssuedAt: "2027-01-15T08:00:00+01:00", ExpiresAt: utc(now), Nonce: NewNonce(), Sequence: 1}
	if err := local.Within(now, MaxLifetime); !errors.Is(err, ErrShape) {
		t.Errorf("got %v for a time not in UTC, want document-shape", err)
	}
}

type boundaryPair struct {
	name           string
	pt             dsse.PayloadType
	accept, reject Freshness
}

// boundaryPairs are the AC-45 pairs: in each the first sits on the boundary and the second one second past it.
func boundaryPairs(now time.Time) []boundaryPair {
	ahead, past := 30*time.Minute, -30*time.Minute
	short := 5 * time.Minute
	return []boundaryPair{
		{
			"issued ahead", dsse.PayloadTypeC9DesiredState,
			freshness(now.Add(60*time.Second), now.Add(ahead)), freshness(now.Add(61*time.Second), now.Add(ahead)),
		},
		{
			"past expires_at", dsse.PayloadTypeC9DesiredState,
			freshness(now.Add(past), now.Add(-60*time.Second)), freshness(now.Add(past), now.Add(-61*time.Second)),
		},
		{
			"identity statement lifetime", dsse.PayloadTypeC9IdentityStatement,
			freshness(now, now.Add(short)), freshness(now, now.Add(short+time.Second)),
		},
		{
			"confirmation lifetime", dsse.PayloadTypeC9Confirmation,
			freshness(now, now.Add(short)), freshness(now, now.Add(short+time.Second)),
		},
		{
			"desired state lifetime", dsse.PayloadTypeC9DesiredState,
			freshness(now, now.Add(time.Hour)), freshness(now, now.Add(time.Hour+time.Second)),
		},
	}
}

// @obligation AC-46
// AC-46: a document whose nonce was already accepted is refused with document-replay while the nonce store holds it,
// and once the injected clock passes its expires_at plus 60 seconds the nonce is gone from the store.
func TestNonceReplayAndExpiry(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	fresh := freshness(now, now.Add(10*time.Minute))
	pinned, raw := signedWith(t, fresh, dsse.PayloadTypeC9DesiredState)
	verified, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, raw, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	ledger := Ledger{}.Record("e", verified, now)
	replay := verified
	replay.Fresh.Sequence = 2
	if err := ledger.Admit("e", replay, now); !errors.Is(err, ErrReplay) {
		t.Fatalf("got %v for a replayed nonce, want document-replay", err)
	}
	keep := now.Add(10*time.Minute + Skew)
	if ledger.Evict(keep).Size() != 1 || ledger.Admit("e", replay, keep) == nil {
		t.Fatal("the nonce left the store before its expires_at plus 60 seconds")
	}
	later := keep.Add(time.Second)
	if ledger.Evict(later).Size() != 0 {
		t.Fatal("the nonce stayed in the store past its expires_at plus 60 seconds")
	}
	if _, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, raw, later, nil); !errors.Is(err, ErrWindow) {
		t.Fatalf("got %v for the document after its nonce left, want document-window", err)
	}
	if next := ledger.Record("e", replay, later); next.Size() != 1 {
		t.Fatalf("recording evicted nothing: %v", next.Nonces)
	}
}

func TestFreshnessShape(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	good := NewFreshness(now, time.Minute, 1)
	if !good.shaped() || len(good.Nonce) != 22 {
		t.Fatalf("got %+v, want a shaped freshness with a 22-character nonce", good)
	}
	for name, bad := range map[string]Freshness{
		"short nonce":   {IssuedAt: good.IssuedAt, ExpiresAt: good.ExpiresAt, Nonce: "abc", Sequence: 1},
		"bad nonce":     {IssuedAt: good.IssuedAt, ExpiresAt: good.ExpiresAt, Nonce: "%%%%%%%%%%%%%%%%%%%%%%%", Sequence: 1},
		"zero sequence": {IssuedAt: good.IssuedAt, ExpiresAt: good.ExpiresAt, Nonce: good.Nonce},
		"no time":       {ExpiresAt: good.ExpiresAt, Nonce: good.Nonce, Sequence: 1},
	} {
		if bad.shaped() {
			t.Errorf("%s: got shaped, want refused", name)
		}
	}
	first, second := NewEnrolmentID(), NewEnrolmentID()
	if first == second || len(first) != len("enrol-")+32 {
		t.Fatal("enrolment ids are not fresh 128-bit ids")
	}
}
