// Package seamstest holds the shared contract tests of the frozen seams: every fake in seams and every real
// implementation a slice lands runs the same test, so the fake a slice codes against behaves as the real store does.
// Each test starts from an empty store unless it says otherwise and never sleeps; time moves through the clock the
// caller injects.
package seamstest

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The digests the contract tests store under.
const (
	digestA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	digestB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// T is the part of testing.TB a contract test uses; a *testing.T is one.
type T interface {
	Helper()
	Fatalf(format string, args ...any)
}

// Expect fails the test with the message when ok is false.
func Expect(t T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}

// IsCode reports whether an error is an egret refusal carrying the code.
func IsCode(err error, code string) bool {
	var refusal egret.Refusal
	return errors.As(err, &refusal) && refusal.Code == code
}

// PeopleStore proves an empty people store is write-once by digest: a stored document reads back, the same bytes
// again are nil, other bytes under the same digest are seams.ErrExists and an unknown digest is seams.ErrNotFound.
func PeopleStore(t T, store seams.PeopleStore) {
	t.Helper()
	ctx := context.Background()
	doc := seams.PeopleDocument{
		Digest: digestA, Project: "01J0000000000000000000000A", Environment: "staging",
		People: []string{"qa@example.test"}, Payload: []byte(`{"people":["qa@example.test"]}`), Bundle: []byte("bundle"),
	}
	_, err := store.Get(ctx, digestA)
	Expect(t, errors.Is(err, seams.ErrNotFound), "got %v for an unknown digest, want seams.ErrNotFound", err)
	err = store.Put(ctx, doc)
	Expect(t, err == nil, "got %v storing a document, want it stored", err)
	err = store.Put(ctx, doc)
	Expect(t, err == nil, "got %v storing the same bytes again, want nil", err)
	other := doc
	other.Payload = []byte(`{"people":[]}`)
	err = store.Put(ctx, other)
	Expect(t, errors.Is(err, seams.ErrExists), "got %v storing other bytes under the digest, want ErrExists", err)
	got, err := store.Get(ctx, digestA)
	Expect(t, err == nil && bytes.Equal(got.Payload, doc.Payload) && len(got.People) == 1 &&
		got.Environment == "staging", "got %+v, %v, want the first document back", got, err)
}

// Passkey is what the passkey contract test needs besides the verifier: how a registered credential answers a
// challenge, how an unregistered one does, and how the injected clock moves forward.
type Passkey struct {
	Answer       func(seams.Challenge) seams.Assertion
	Unregistered func(seams.Challenge) seams.Assertion
	Advance      func(time.Duration)
}

// PasskeyVerifier proves a challenge is 32 bytes bound to its purpose and binding for two minutes, a registered
// answer gives the person once and the second use is passkey-challenge-spent, an unregistered credential is
// passkey-not-registered, and another binding or a late answer is refused.
func PasskeyVerifier(t T, verifier seams.PasskeyVerifier, with Passkey) {
	t.Helper()
	ctx := context.Background()
	challenge, err := verifier.Challenge(ctx, seams.PurposeGoLive, digestA)
	Expect(t, err == nil && len(challenge.Bytes) == 32 && challenge.Purpose == seams.PurposeGoLive &&
		challenge.Binding == digestA && challenge.ID != "",
		"got %+v, %v, want a 32-byte challenge bound to go-live and the digest", challenge, err)
	person, err := verifier.Verify(ctx, seams.PurposeGoLive, digestA, with.Answer(challenge))
	Expect(t, err == nil && person != "", "got %q, %v for a registered answer, want the person", person, err)
	_, err = verifier.Verify(ctx, seams.PurposeGoLive, digestA, with.Answer(challenge))
	Expect(t, IsCode(err, chain.CodePasskeyChallengeSpent), "got %v for a spent challenge", err)
	unknown, _ := verifier.Challenge(ctx, seams.PurposeView, "nonce-1")
	_, err = verifier.Verify(ctx, seams.PurposeView, "nonce-1", with.Unregistered(unknown))
	Expect(t, IsCode(err, chain.CodePasskeyNotRegistered), "got %v for an unregistered credential", err)
	other, _ := verifier.Challenge(ctx, seams.PurposeWidening, digestA)
	_, err = verifier.Verify(ctx, seams.PurposeWidening, digestB, with.Answer(other))
	Expect(t, err != nil, "got an answer for another binding accepted, want it refused")
	late, _ := verifier.Challenge(ctx, seams.PurposeShow, digestA)
	with.Advance(2*time.Minute + time.Second)
	_, err = verifier.Verify(ctx, seams.PurposeShow, digestA, with.Answer(late))
	Expect(t, err != nil, "got an answer after two minutes accepted, want it refused")
}

// TryCounter proves an empty counter counts 0 for an unknown environment, counts each failed try, keeps environments
// apart and resets to 0 on a live success.
func TryCounter(t T, counter seams.TryCounter) {
	t.Helper()
	ctx := context.Background()
	n, err := counter.Count(ctx, "staging")
	Expect(t, err == nil && n == 0, "got %d, %v for an unknown environment, want 0", n, err)
	for want := 1; want <= 3; want++ {
		n, err = counter.Failed(ctx, "staging")
		Expect(t, err == nil && n == want, "got %d, %v, want %d", n, err, want)
	}
	n, _ = counter.Failed(ctx, "qa")
	Expect(t, n == 1, "got %d for another environment, want 1", n)
	err = counter.Live(ctx, "staging")
	Expect(t, err == nil, "got %v resetting on a live success", err)
	n, _ = counter.Count(ctx, "staging")
	Expect(t, n == 0, "got %d after a live success, want 0", n)
	n, _ = counter.Count(ctx, "qa")
	Expect(t, n == 1, "got %d for the other environment after a reset, want 1", n)
}

// GoLiveConfirmations proves a release waits in its environment, a release that does not wait cannot be confirmed,
// a confirmation is kept and a second one of the same digest is nil and changes nothing.
func GoLiveConfirmations(t T, confirmations seams.GoLiveConfirmations, now time.Time) {
	t.Helper()
	ctx := context.Background()
	_, ok, err := confirmations.Waiting(ctx, digestA)
	Expect(t, !ok && err == nil, "got a release waiting before Wait (%v)", err)
	first := seams.Confirmation{ReleaseDigest: digestA, Environment: "production", Person: "person-a", At: now}
	Expect(t, confirmations.Confirm(ctx, first) != nil, "got a release that does not wait confirmed")
	Expect(t, confirmations.Wait(ctx, "production", digestA) == nil, "got Wait refused")
	environment, ok, err := confirmations.Waiting(ctx, digestA)
	Expect(t, ok && err == nil && environment == "production", "got %q, %v, %v, want it waiting in production",
		environment, ok, err)
	_, ok, _ = confirmations.Confirmed(ctx, digestA)
	Expect(t, !ok, "got a release confirmed before Confirm")
	Expect(t, confirmations.Confirm(ctx, first) == nil, "got the first confirmation refused")
	second := first
	second.Person, second.At = "person-b", now.Add(time.Minute)
	Expect(t, confirmations.Confirm(ctx, second) == nil, "got a second confirmation refused, want nil")
	got, ok, err := confirmations.Confirmed(ctx, digestA)
	Expect(t, ok && err == nil && got.Person == "person-a" && got.At.Equal(now),
		"got %+v, %v, %v, want the first confirmation kept", got, ok, err)
}

// PendingWidenings proves an empty store holds no widening, a new hold replaces the waiting one, another digest is
// seams.ErrNotFound and confirming the waiting one gives its signed policy and leaves none waiting.
func PendingWidenings(t T, widenings seams.PendingWidenings, now time.Time) {
	t.Helper()
	ctx := context.Background()
	_, ok, err := widenings.Waiting(ctx)
	Expect(t, !ok && err == nil, "got a widening waiting in an empty store (%v)", err)
	first := seams.Widening{Digest: digestA, Signed: chain.Signed{Digest: digestA}, PeopleAdded: 1, StoredAt: now}
	second := seams.Widening{Digest: digestB, Signed: chain.Signed{Digest: digestB}, LimitsRaised: true, StoredAt: now}
	Expect(t, widenings.Hold(ctx, first) == nil && widenings.Hold(ctx, second) == nil, "got a hold refused")
	got, ok, _ := widenings.Waiting(ctx)
	Expect(t, ok && got.Digest == digestB, "got %+v, want the second widening waiting", got)
	_, err = widenings.Confirm(ctx, digestA, "person-a")
	Expect(t, errors.Is(err, seams.ErrNotFound), "got %v confirming a replaced widening, want ErrNotFound", err)
	signed, err := widenings.Confirm(ctx, digestB, "person-a")
	Expect(t, err == nil && signed.Digest == digestB, "got %+v, %v, want the waiting policy", signed, err)
	_, ok, _ = widenings.Waiting(ctx)
	Expect(t, !ok, "got a widening still waiting after it was confirmed")
}

// ApprovedReleases proves Last gives at most n and at most 5 releases of the one environment, newest first. The
// releases store holds at least six releases approved for the environment.
func ApprovedReleases(t T, releases seams.ApprovedReleases, environment string) {
	t.Helper()
	ctx := context.Background()
	five, err := releases.Last(ctx, environment, 9)
	Expect(t, err == nil && len(five) == 5, "got %d releases, %v, want 5 at most", len(five), err)
	for i, release := range five {
		Expect(t, release.Environment == environment && (i == 0 || release.Sequence < five[i-1].Sequence),
			"got %+v at %d, want releases of %s newest first", release, i, environment)
	}
	two, _ := releases.Last(ctx, environment, 2)
	Expect(t, len(two) == 2 && two[0].Digest == five[0].Digest, "got %+v, want the newest two", two)
	none, _ := releases.Last(ctx, "no-such-environment", 5)
	Expect(t, len(none) == 0, "got %+v for another environment, want none", none)
}

// StatementLog proves an empty log holds none, records a statement, and refuses one whose sequence is not above the
// last with seams.ErrOld while keeping the last.
func StatementLog(t T, log seams.StatementLog, now time.Time) {
	t.Helper()
	ctx := context.Background()
	_, ok, err := log.Latest(ctx)
	Expect(t, !ok && err == nil, "got a statement in an empty log (%v)", err)
	first := seams.Statement{Sequence: 2, Digest: digestA, KeyID: "statement-key", IssuedAt: now, CompanyState: "active"}
	Expect(t, log.Record(ctx, first) == nil, "got the first statement refused")
	for _, sequence := range []int64{2, 1} {
		older := first
		older.Sequence, older.Digest = sequence, digestB
		err = log.Record(ctx, older)
		Expect(t, errors.Is(err, seams.ErrOld), "got %v for sequence %d, want seams.ErrOld", err, sequence)
	}
	got, ok, _ := log.Latest(ctx)
	Expect(t, ok && got.Digest == digestA, "got %+v, want the first statement kept", got)
}

// DiffSource proves the AI diff of an environment holds at most the lines asked for, says it was cut exactly when
// lines were left out, and counts every line. The source holds a diff of more than two lines for the environment.
func DiffSource(t T, source seams.DiffSource, environment string) {
	t.Helper()
	ctx := context.Background()
	whole, err := source.AIDiff(ctx, environment, 1<<20)
	Expect(t, err == nil && !whole.Cut && len(whole.Lines) == whole.TotalLines && whole.TotalLines >= 3,
		"got %+v, %v, want the whole diff of more than two lines", whole, err)
	cut, err := source.AIDiff(ctx, environment, 2)
	Expect(t, err == nil && cut.Cut && len(cut.Lines) == 2 && cut.TotalLines == whole.TotalLines,
		"got %+v, %v, want two lines of %d, cut", cut, err, whole.TotalLines)
	mark, err := source.Mark(ctx, environment)
	Expect(t, err == nil && mark.Environment == environment && mark.ReleasesByAI >= 0,
		"got %+v, %v, want the mark of %s", mark, err, environment)
}
