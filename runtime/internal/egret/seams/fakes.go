package seams

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// challengeLife is how long a passkey challenge lives after it is issued.
const challengeLife = 2 * time.Minute

// maxApproved is the most releases ApprovedReleases.Last gives.
const maxApproved = 5

// FakePeopleStore is an in-memory PeopleStore.
type FakePeopleStore struct {
	mu   sync.Mutex
	docs map[string]PeopleDocument
}

// Put stores a document write-once by its digest: the same bytes again is nil, other bytes ErrExists.
func (f *FakePeopleStore) Put(_ context.Context, doc PeopleDocument) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if held, ok := f.docs[doc.Digest]; ok {
		if bytes.Equal(held.Payload, doc.Payload) && bytes.Equal(held.Bundle, doc.Bundle) {
			return nil
		}
		return ErrExists
	}
	if f.docs == nil {
		f.docs = map[string]PeopleDocument{}
	}
	f.docs[doc.Digest] = doc
	return nil
}

// Get gives the document stored under a digest, or ErrNotFound.
func (f *FakePeopleStore) Get(_ context.Context, digest string) (PeopleDocument, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	doc, ok := f.docs[digest]
	if !ok {
		return PeopleDocument{}, ErrNotFound
	}
	return doc, nil
}

// FakePasskeyVerifier is an in-memory PasskeyVerifier: a credential is registered to a person in Credentials, and an
// assertion verifies when its signature equals the challenge bytes. Each challenge verifies once and lives two minutes.
type FakePasskeyVerifier struct {
	Now         Now
	RPID        string
	Credentials map[string]string // hex credential id -> policy person id
	mu          sync.Mutex
	open        map[string]Challenge
	spent       map[string]bool
}

// Challenge makes a challenge of 32 random bytes for a purpose and a binding.
func (f *FakePasskeyVerifier) Challenge(_ context.Context, purpose Purpose, binding string) (Challenge, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return Challenge{}, fmt.Errorf("making a passkey challenge: %w", err)
	}
	c := Challenge{
		ID: hex.EncodeToString(raw[:16]), Bytes: raw, Purpose: purpose, Binding: binding, RPID: f.RPID,
		ExpiresAt: f.Now().Add(challengeLife),
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.open == nil {
		f.open, f.spent = map[string]Challenge{}, map[string]bool{}
	}
	f.open[c.ID] = c
	return c, nil
}

// Verify spends the challenge an assertion answers and gives the person its credential is registered to. A spent
// challenge is passkey-challenge-spent, an unknown credential passkey-not-registered, and any other mismatch, such as
// another purpose or binding, a late answer or a wrong signature, passkey-refused.
func (f *FakePasskeyVerifier) Verify(_ context.Context, purpose Purpose, binding string, a Assertion) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.spent[a.ChallengeID] {
		return "", chain.Refuse(chain.CodePasskeyChallengeSpent)
	}
	c, ok := f.open[a.ChallengeID]
	if !ok {
		return "", chain.Refuse(chain.CodePasskeyRefused)
	}
	delete(f.open, a.ChallengeID)
	f.spent[a.ChallengeID] = true
	person, registered := f.Credentials[hex.EncodeToString(a.CredentialID)]
	if !registered {
		return "", chain.Refuse(chain.CodePasskeyNotRegistered)
	}
	if c.Purpose != purpose || c.Binding != binding || f.Now().After(c.ExpiresAt) || !bytes.Equal(a.Signature, c.Bytes) {
		return "", chain.Refuse(chain.CodePasskeyRefused)
	}
	return person, nil
}

// FakeDiffSource is an in-memory DiffSource giving the marks and diffs it holds by environment.
type FakeDiffSource struct {
	Marks map[string]AIMark
	Diffs map[string]Diff
}

// Mark gives the AI mark of an environment; an environment with none has no AI release.
func (f *FakeDiffSource) Mark(_ context.Context, environment string) (AIMark, error) {
	mark, ok := f.Marks[environment]
	if !ok {
		return AIMark{Environment: environment}, nil
	}
	return mark, nil
}

// AIDiff gives the diff of an environment cut to maxLines, Cut when lines were left out.
func (f *FakeDiffSource) AIDiff(_ context.Context, environment string, maxLines int) (Diff, error) {
	diff, ok := f.Diffs[environment]
	if !ok {
		return Diff{}, ErrNotFound
	}
	diff.TotalLines = len(diff.Lines)
	if len(diff.Lines) > maxLines {
		diff.Lines, diff.Cut = slices.Clone(diff.Lines[:maxLines]), true
	}
	return diff, nil
}

// FakeTryCounter is an in-memory TryCounter.
type FakeTryCounter struct {
	mu     sync.Mutex
	counts map[string]int
}

// Failed counts one more failed try and gives the new count.
func (f *FakeTryCounter) Failed(_ context.Context, environment string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.counts == nil {
		f.counts = map[string]int{}
	}
	f.counts[environment]++
	return f.counts[environment], nil
}

// Live resets the count of an environment to 0.
func (f *FakeTryCounter) Live(_ context.Context, environment string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.counts, environment)
	return nil
}

// Count gives the count of an environment, 0 when it has none.
func (f *FakeTryCounter) Count(_ context.Context, environment string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counts[environment], nil
}

// FakeGoLiveConfirmations is an in-memory GoLiveConfirmations.
type FakeGoLiveConfirmations struct {
	mu        sync.Mutex
	waiting   map[string]string
	confirmed map[string]Confirmation
}

// Wait records a production release waiting to go live.
func (f *FakeGoLiveConfirmations) Wait(_ context.Context, environment, releaseDigest string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.waiting == nil {
		f.waiting, f.confirmed = map[string]string{}, map[string]Confirmation{}
	}
	f.waiting[releaseDigest] = environment
	return nil
}

// Waiting reports whether a release waits to go live and in which environment.
func (f *FakeGoLiveConfirmations) Waiting(_ context.Context, releaseDigest string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	environment, ok := f.waiting[releaseDigest]
	return environment, ok, nil
}

// Confirm confirms a waiting release; a second confirm of the same digest is nil and changes nothing, and a release
// that does not wait is ErrNotFound.
func (f *FakeGoLiveConfirmations) Confirm(_ context.Context, c Confirmation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, done := f.confirmed[c.ReleaseDigest]; done {
		return nil
	}
	if _, ok := f.waiting[c.ReleaseDigest]; !ok {
		return ErrNotFound
	}
	f.confirmed[c.ReleaseDigest] = c
	return nil
}

// Confirmed gives the confirmation of a release, false when it has none.
func (f *FakeGoLiveConfirmations) Confirmed(_ context.Context, releaseDigest string) (Confirmation, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.confirmed[releaseDigest]
	return c, ok, nil
}

// FakePendingWidenings is an in-memory PendingWidenings holding at most one widening.
type FakePendingWidenings struct {
	mu      sync.Mutex
	waiting *Widening
}

// Hold holds a widening, replacing any waiting one.
func (f *FakePendingWidenings) Hold(_ context.Context, w Widening) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.waiting = &w
	return nil
}

// Waiting gives the waiting widening, false when none waits.
func (f *FakePendingWidenings) Waiting(_ context.Context) (Widening, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.waiting == nil {
		return Widening{}, false, nil
	}
	return *f.waiting, true, nil
}

// Confirm takes the waiting widening when its digest is the one named, ErrNotFound otherwise.
func (f *FakePendingWidenings) Confirm(_ context.Context, digest, _ string) (chain.Signed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.waiting == nil || f.waiting.Digest != digest {
		return chain.Signed{}, ErrNotFound
	}
	signed := f.waiting.Signed
	f.waiting = nil
	return signed, nil
}

// FakeApprovedReleases is an in-memory ApprovedReleases over a list of releases in any order.
type FakeApprovedReleases struct {
	Releases []ApprovedRelease
}

// Last gives at most n (and at most 5) releases of the environment, newest sequence first.
func (f *FakeApprovedReleases) Last(_ context.Context, environment string, n int) ([]ApprovedRelease, error) {
	out := slices.DeleteFunc(slices.Clone(f.Releases), func(r ApprovedRelease) bool {
		return r.Environment != environment
	})
	slices.SortFunc(out, func(a, b ApprovedRelease) int { return int(b.Sequence - a.Sequence) })
	return out[:min(n, maxApproved, len(out))], nil
}

// FakeStatementLog is an in-memory StatementLog.
type FakeStatementLog struct {
	mu     sync.Mutex
	latest *Statement
}

// Record records a statement whose sequence is above the last, ErrOld otherwise.
func (f *FakeStatementLog) Record(_ context.Context, s Statement) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.latest != nil && s.Sequence <= f.latest.Sequence {
		return ErrOld
	}
	f.latest = &s
	return nil
}

// Latest gives the last recorded statement, false before the first.
func (f *FakeStatementLog) Latest(_ context.Context) (Statement, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.latest == nil {
		return Statement{}, false, nil
	}
	return *f.latest, true, nil
}

// FakePausedKeys is a PausedKeys over a fixed list.
type FakePausedKeys struct {
	Keys []PausedKey
}

// Paused gives the paused keys.
func (f *FakePausedKeys) Paused(_ context.Context) ([]PausedKey, error) {
	return slices.Clone(f.Keys), nil
}

// FakeObservedSources is an ObservedSources over fixed blocks.
type FakeObservedSources struct {
	Blocks egret.RoadBlocks
}

// Limits gives the plan limits block.
func (f *FakeObservedSources) Limits(context.Context) *egret.ObservedLimits { return f.Blocks.Limits }

// RemovalsPending gives the removals block.
func (f *FakeObservedSources) RemovalsPending(context.Context) *egret.ObservedRemovals {
	return f.Blocks.RemovalsPending
}

// FixIt gives the failed-try counts.
func (f *FakeObservedSources) FixIt(context.Context) []egret.ObservedFixIt { return f.Blocks.FixIt }

// AIMarks gives the AI marks.
func (f *FakeObservedSources) AIMarks(context.Context) []egret.ObservedAIMark { return f.Blocks.AIMark }

// TestEnvs gives the test environment counts.
func (f *FakeObservedSources) TestEnvs(context.Context) []egret.ObservedTestEnv {
	return f.Blocks.TestEnvs
}

// Progress gives the progress of each release.
func (f *FakeObservedSources) Progress(context.Context) []egret.ObservedProgress {
	return f.Blocks.Progress
}

// Statement gives the last statement block.
func (f *FakeObservedSources) Statement(context.Context) *egret.ObservedStatement {
	return f.Blocks.Statement
}

// C9Refused gives the C9 refusal counts.
func (f *FakeObservedSources) C9Refused(context.Context) *egret.ObservedC9Refused {
	return f.Blocks.C9Refused
}

// BlocksOf reads every block of an ObservedSources into the observed-state blocks.
func BlocksOf(ctx context.Context, sources ObservedSources) egret.RoadBlocks {
	return egret.RoadBlocks{
		Limits: sources.Limits(ctx), RemovalsPending: sources.RemovalsPending(ctx), FixIt: sources.FixIt(ctx),
		AIMark: sources.AIMarks(ctx), TestEnvs: sources.TestEnvs(ctx), Progress: sources.Progress(ctx),
		Statement: sources.Statement(ctx), C9Refused: sources.C9Refused(ctx),
	}
}

// FakeDesiredRunner is a DesiredRunner that records each upload and answers a fixed outcome.
type FakeDesiredRunner struct {
	Outcome Outcome
	mu      sync.Mutex
	runs    []DesiredUpload
}

// Run records the upload and answers the fixed outcome.
func (f *FakeDesiredRunner) Run(_ context.Context, up DesiredUpload) Outcome {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.runs = append(f.runs, up)
	return f.Outcome
}

// Runs gives every upload run so far, oldest first.
func (f *FakeDesiredRunner) Runs() []DesiredUpload {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.runs)
}

// FakePolicySigners is a PolicySigners that gives a fixed answer for every bundle.
func FakePolicySigners(signed SignedBy, err error) PolicySigners {
	return func(context.Context, []byte, dsse.PayloadType) (SignedBy, error) {
		return signed, err
	}
}
