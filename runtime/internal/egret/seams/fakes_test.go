package seams_test

import (
	"context"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/seams/seamstest"
)

// The environment and the file the fakes hold.
const (
	staging = "staging"
	fileA   = "a.ts"
)

// epoch is the fixed time every fake clock starts at.
var epoch = time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // a fixed test clock

const digest = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"

// @obligation UE-07
// TestUE07EveryFakePassesItsSeamContract runs the shared contract test of each seam over its in-memory fake.
func TestUE07EveryFakePassesItsSeamContract(t *testing.T) {
	t.Run("people store", func(t *testing.T) { seamstest.PeopleStore(t, &seams.FakePeopleStore{}) })
	t.Run("try counter", func(t *testing.T) { seamstest.TryCounter(t, &seams.FakeTryCounter{}) })
	t.Run("go live", func(t *testing.T) { seamstest.GoLiveConfirmations(t, &seams.FakeGoLiveConfirmations{}, epoch) })
	t.Run("widenings", func(t *testing.T) { seamstest.PendingWidenings(t, &seams.FakePendingWidenings{}, epoch) })
	t.Run("statements", func(t *testing.T) { seamstest.StatementLog(t, &seams.FakeStatementLog{}, epoch) })
	t.Run("approved releases", func(t *testing.T) {
		releases := &seams.FakeApprovedReleases{Releases: []seams.ApprovedRelease{{Environment: "qa", Sequence: 9}}}
		for sequence := int64(1); sequence <= 6; sequence++ {
			releases.Releases = append(releases.Releases, seams.ApprovedRelease{
				Digest: hex.EncodeToString([]byte{byte(sequence)}), Environment: staging, Sequence: sequence,
			})
		}
		seamstest.ApprovedReleases(t, releases, staging)
	})
	t.Run("diff source", func(t *testing.T) {
		lines := []seams.DiffLine{{Op: '+', File: fileA, Text: "x"}, {Op: '-', File: fileA}, {Op: ' ', File: fileA}}
		source := &seams.FakeDiffSource{
			Marks: map[string]seams.AIMark{staging: {Environment: staging, ReleasesByAI: 2}},
			Diffs: map[string]seams.Diff{staging: {Lines: lines}},
		}
		seamstest.DiffSource(t, source, staging)
	})
	t.Run("passkey", func(t *testing.T) {
		now := epoch
		verifier := &seams.FakePasskeyVerifier{
			Now: func() time.Time { return now }, RPID: "server.example.test",
			Credentials: map[string]string{hex.EncodeToString([]byte("cred-a")): "person-a"},
		}
		seamstest.PasskeyVerifier(t, verifier, seamstest.Passkey{
			Answer: func(c seams.Challenge) seams.Assertion {
				return seams.Assertion{ChallengeID: c.ID, CredentialID: []byte("cred-a"), Signature: c.Bytes}
			},
			Unregistered: func(c seams.Challenge) seams.Assertion {
				return seams.Assertion{ChallengeID: c.ID, CredentialID: []byte("cred-z"), Signature: c.Bytes}
			},
			Advance: func(d time.Duration) { now = now.Add(d) },
		})
	})
}

// @obligation UE-07
// TestUE07FakeEdges proves the fakes' edges the contract tests leave: an unknown challenge is refused, a mark of an
// environment with none is empty, a missing diff is seams.ErrNotFound, and a challenge expires two minutes after it
// is issued.
func TestUE07FakeEdges(t *testing.T) {
	ctx := context.Background()
	verifier := &seams.FakePasskeyVerifier{Now: func() time.Time { return epoch }}
	if _,
		err := verifier.Verify(ctx, seams.PurposeView, "n",
		seams.Assertion{ChallengeID: "none"}); !seamstest.IsCode(err,
		chain.CodePasskeyRefused) {
		t.Fatalf("got %v for an unknown challenge, want passkey-refused", err)
	}
	c, err := verifier.Challenge(ctx, seams.PurposeView, "n")
	failIf(t, err != nil || !c.ExpiresAt.Equal(epoch.Add(2*time.Minute)),
		"got %+v, %v, want it to expire two minutes after now", c, err)
	source := &seams.FakeDiffSource{}
	if mark, err := source.Mark(ctx, "qa"); err != nil || mark.Environment != "qa" || mark.ReleasesByAI != 0 {
		t.Fatalf("got %+v, %v, want an empty mark", mark, err)
	}
	if _, err := source.AIDiff(ctx, "qa", 5); !errors.Is(err, seams.ErrNotFound) {
		t.Fatalf("got %v, want seams.ErrNotFound", err)
	}
	paused := &seams.FakePausedKeys{Keys: []seams.PausedKey{{KeyID: digest, FinalAt: epoch.Add(72 * time.Hour)}}}
	if keys, err := paused.Paused(ctx); err != nil || len(keys) != 1 || keys[0].KeyID != digest {
		t.Fatalf("got %+v, %v, want the paused key", keys, err)
	}
}

// @obligation UE-07
// TestUE07ObservedSourcesFillEveryBlock proves BlocksOf reads every block of an ObservedSources into a valid observed
// state.
func TestUE07ObservedSourcesFillEveryBlock(t *testing.T) {
	blocks := egret.RoadBlocks{
		Limits:          &egret.ObservedLimits{MaxEnvironments: 3, Environments: 2},
		RemovalsPending: &egret.ObservedRemovals{Count: 1, EarliestFinalAt: 10},
		FixIt:           []egret.ObservedFixIt{{Environment: staging, FailedTries: 2}},
		AIMark:          []egret.ObservedAIMark{{Environment: staging, ReleasesByAI: 1}},
		TestEnvs:        []egret.ObservedTestEnv{{Environment: staging, Ceiling: 100, State: egret.TestEnvOK}},
		Progress:        []egret.ObservedProgress{{Environment: staging, ReleaseDigest: digest, Stage: "live"}},
		Statement:       &egret.ObservedStatement{Sequence: 1, Digest: digest, AppliedAt: 5},
		C9Refused:       &egret.ObservedC9Refused{Fields: 1},
	}
	got := seams.BlocksOf(context.Background(), &seams.FakeObservedSources{Blocks: blocks})
	state := egret.ObservedState{Environment: staging, Health: egret.HealthOK, RoadBlocks: got}
	if err := state.Valid(); err != nil || got.Limits.MaxEnvironments != 3 || got.Statement.Sequence != 1 ||
		len(got.FixIt) != 1 || len(got.AIMark) != 1 || len(got.TestEnvs) != 1 || len(got.Progress) != 1 ||
		got.RemovalsPending.Count != 1 || got.C9Refused.Fields != 1 {
		t.Fatalf("got %+v, %v, want every block read and valid", got, err)
	}
}

// @obligation UE-07
// TestUE07RunnerAndSignerFakes proves the desired runner fake records each upload and answers its outcome, and the
// policy signers fake answers its fixed signer.
func TestUE07RunnerAndSignerFakes(t *testing.T) {
	ctx := context.Background()
	runner := &seams.FakeDesiredRunner{Outcome: seams.Outcome{Stage: seams.StageReceived, Pending: true}}
	up := seams.DesiredUpload{Environment: "production", ReceivedAt: epoch}
	if got := runner.Run(ctx, up); got.Stage != seams.StageReceived || !got.Pending {
		t.Fatalf("got %+v, want the fixed outcome", got)
	}
	if runs := runner.Runs(); len(runs) != 1 || runs[0].Environment != "production" {
		t.Fatalf("got %+v, want the upload recorded", runs)
	}
	refused := errors.New("refused")
	signers := seams.FakePolicySigners(seams.SignedBy{Kind: seams.SignerPerson}, refused)
	if signed, err := signers(ctx, nil, dsse.PayloadTypeC9DesiredState); signed.Kind != seams.SignerPerson ||
		!errors.Is(err, refused) {
		t.Fatalf("got %+v, %v, want the fixed answer", signed, err)
	}
	stages := []seams.Stage{
		seams.StageReceived, seams.StageBuilding, seams.StageInstalling, seams.StageStarting, seams.StageTesting,
		seams.StageLive, seams.StageFailed,
	}
	for _, stage := range stages {
		state := egret.ObservedState{RoadBlocks: egret.RoadBlocks{Progress: []egret.ObservedProgress{
			{Environment: "qa", ReleaseDigest: digest, Stage: string(stage)},
		}}}
		if err := state.Valid(); err != nil {
			t.Fatalf("got stage %s refused by observed state, want the two lists equal", stage)
		}
	}
}

// failIf fails the test with the message when bad is true.
func failIf(t *testing.T, bad bool, format string, args ...any) {
	t.Helper()
	if bad {
		t.Fatalf(format, args...)
	}
}
