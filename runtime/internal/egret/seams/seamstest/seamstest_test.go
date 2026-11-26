package seamstest_test

import (
	"encoding/hex"
	"testing"
	"time"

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

// @obligation UE-07
// TestUE07ContractTestsPassOverTheFakes runs every shared contract test over the in-memory fake of its seam, from the
// contract tests' own package.
func TestUE07ContractTestsPassOverTheFakes(t *testing.T) {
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

type recorder struct{ failed string }

func (r *recorder) Helper() {}

func (r *recorder) Fatalf(format string, _ ...any) { r.failed = format }

// @obligation UE-07
// TestUE07ExpectFailsTheTest proves a contract test's check fails the test with its message and passes silently.
func TestUE07ExpectFailsTheTest(t *testing.T) {
	r := &recorder{}
	seamstest.Expect(r, true, "kept")
	seamstest.Expect(r, false, "broken")
	if r.failed != "broken" {
		t.Fatalf("got %q, want the failed check's message", r.failed)
	}
}
