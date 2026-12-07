package road

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
)

// configRoadOn is a config road whose applied store lives in dir and whose sequences are the ones given.
func configRoadOn(t *testing.T, dir string, sequences *Sequences) *configRoad {
	t.Helper()
	r := &configRoad{applied: &settings.Store{Dir: dir}}
	r.handler = NewConfigHandler(ConfigOptions{
		Policies: policies{digest: policyDigest}, Signers: configSigners, Code: refundCode(t), Owners: owners(t),
		Sequences: sequences, Applied: r.applied, Now: clockNow, Limiter: roomy(),
		OnApply: func(settings.Applied) { r.count.Add(1) },
	})
	return r
}

// @obligation AC-10
// TestAC10ASequenceTheConfigStreamAlreadyTookPutsTheVersionBeforeBack proves the two files never disagree: when the
// config stream already took a higher sequence, the version just stored is taken back out (none applied before) or
// the version before is put back (one applied), the answer is config-sequence-stale and nothing reaches new runs.
func TestAC10ASequenceTheConfigStreamAlreadyTookPutsTheVersionBeforeBack(t *testing.T) {
	dir := t.TempDir()
	sequences := &Sequences{Dir: dir}
	r := configRoadOn(t, dir, sequences)
	if taken, err := sequences.Take(streamConfig+agentRefund, staging, 5); err != nil || !taken {
		t.Fatalf("got %v %v, want sequence 5 taken on staging", taken, err)
	}
	r.send(t, staging, keyOwner, configDoc(t, staging, 1, "", runBudget(500))).
		is(t, http.StatusConflict, chain.CodeConfigSequenceStale)
	if _, found, err := r.applied.Get(agentRefund, staging); err != nil || found {
		t.Fatalf("got found %v %v, want nothing applied on staging", found, err)
	}
	v1 := configDoc(t, prod, 1, "", runBudget(500))
	r.send(t, prod, keyOwner, v1).appliedOK(t, "applied", 1, v1.digest())
	if taken, err := sequences.Take(streamConfig+agentRefund, prod, 9); err != nil || !taken {
		t.Fatalf("got %v %v, want sequence 9 taken on production", taken, err)
	}
	r.send(t, prod, keyOwner, configDoc(t, prod, 2, v1.digest(), runBudget(400))).
		is(t, http.StatusConflict, chain.CodeConfigSequenceStale)
	if head := r.head(t, prod); head.Digest != v1.digest() || r.count.Load() != 1 {
		t.Fatalf("got head %d and %d applies, want version 1 put back", head.Sequence, r.count.Load())
	}
}

// @obligation AC-19
// TestAC19ASequenceFileThatDoesNotReadPutsTheVersionBeforeBack proves a config stream that cannot be read answers
// state-not-writable and leaves the applied version as it was.
func TestAC19ASequenceFileThatDoesNotReadPutsTheVersionBeforeBack(t *testing.T) {
	dir := t.TempDir()
	r := configRoadOn(t, dir, &Sequences{Dir: dir})
	v1 := configDoc(t, prod, 1, "", runBudget(500))
	r.send(t, prod, keyOwner, v1).appliedOK(t, "applied", 1, v1.digest())
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, sequencesFile), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	again := configRoadOn(t, dir, &Sequences{Dir: broken})
	again.send(t, prod, keyOwner, configDoc(t, prod, 2, v1.digest(), runBudget(400))).
		is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
	if head := again.head(t, prod); head.Digest != v1.digest() || again.count.Load() != 0 {
		t.Fatalf("got head %d and %d applies, want version 1 kept", head.Sequence, again.count.Load())
	}
}

// @obligation AC-25
// TestAC25APulledMarkIsFinal proves a second pull of a release keeps its first mark and says it pulled nothing new.
func TestAC25APulledMarkIsFinal(t *testing.T) {
	memory := &Pulled{}
	first := PulledMark{PulledAt: now, RequestDigest: release(1)}
	if _, fresh, err := memory.Mark(staging, releaseDigest, first); err != nil || !fresh {
		t.Fatalf("got %v %v, want the first pull to mark", fresh, err)
	}
	held, fresh, err := memory.Mark(staging, releaseDigest, PulledMark{PulledAt: now, RequestDigest: release(2)})
	if err != nil || fresh || held.RequestDigest != release(1) {
		t.Fatalf("got %+v %v %v, want the first mark kept", held, fresh, err)
	}
}

// @obligation AC-25
// TestAC25APulledStoreThatCannotBeReadOrWrittenKeepsNoMark proves a pulled file that does not read fails both reading
// and marking, and a mark the folder cannot hold is not kept in memory either.
func TestAC25APulledStoreThatCannotBeReadOrWrittenKeepsNoMark(t *testing.T) {
	first := PulledMark{PulledAt: now, RequestDigest: release(1)}
	bad := t.TempDir()
	if err := os.WriteFile(filepath.Join(bad, pulledFile), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := (&Pulled{Dir: bad}).Of(staging, releaseDigest); err == nil {
		t.Fatal("got no error, want a pulled file that does not read to fail")
	}
	if _, _, err := (&Pulled{Dir: bad}).Mark(staging, releaseDigest, first); err == nil {
		t.Fatal("got no error, want a pulled file that does not read to fail a mark")
	}
	locked := t.TempDir()
	if err := os.Chmod(locked, 0o500); err != nil { //nolint:gosec // a read-only test folder
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) }) //nolint:gosec // give the folder back for cleanup
	pulled := &Pulled{Dir: locked}
	if _, _, err := pulled.Mark(staging, releaseDigest, first); err == nil {
		t.Fatal("got no error, want a folder that cannot be written to fail the mark")
	}
	if _, was, err := pulled.Of(staging, releaseDigest); err != nil || was {
		t.Fatalf("got %v %v, want no mark kept after the failed write", was, err)
	}
}

// @obligation AC-19
// TestAC19AnEnvironmentNameThatIsNotOneAndAnAppliedVersionThatDoesNotReadAreRefused proves a path environment that is
// not an environment name answers config-unknown-environment, and an applied version that no longer reads answers
// state-not-writable rather than guessing the change, and applies nothing.
func TestAC19AnEnvironmentNameThatIsNotOneAndAnAppliedVersionThatDoesNotReadAreRefused(t *testing.T) {
	dir := t.TempDir()
	r := configRoadOn(t, dir, &Sequences{Dir: dir})
	r.send(t, "Not_An_Environment", keyOwner, configDoc(t, prod, 1, "", runBudget(500))).
		is(t, http.StatusConflict, chain.CodeConfigUnknownEnvironment)
	head := "sha256:" + strings.Repeat("ab", 32)
	if err := r.applied.Put(settings.Applied{
		Agent: agentRefund, Environment: prod, Sequence: 1, Digest: head, Payload: []byte("not json"),
	}); err != nil {
		t.Fatal(err)
	}
	r.send(t, prod, keyOwner, configDoc(t, prod, 2, head, runBudget(400))).
		is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
	if got := r.head(t, prod); got.Digest != head || r.count.Load() != 0 {
		t.Fatalf("got head %s and %d applies, want the applied version left alone", got.Digest, r.count.Load())
	}
}
