package gate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/sources"
)

// @obligation AC-31
// TestLedgerSurvivesARestart proves the release chain head, the production train and the admitted releases are kept
// on the state volume, so after a restart a replayed approval statement is still refused, and the retention sweep
// reads every admitted release with its source and whether production approved it: the release production runs, on
// which the refused statement leaves an approval pending.
func TestLedgerSurvivesARestart(t *testing.T) {
	w := newWorld(t, Production, nil)
	payload := w.release(rel{})
	release := []string{digestOf(payload)}
	wantCode(t, "approved", w.promote(payload, statement{sequence: 3, releases: release}), admitted)
	reopened, err := OpenLedger(filepath.Dir(filepath.Dir(w.ledger.path)))
	if err != nil {
		t.Fatal(err)
	}
	w.gate.opts.Ledger = reopened
	wantCode(t, "replayed after a restart", w.promote(payload, statement{
		sequence: 3, issued: earlier,
		releases: release,
	}), CodeReplayed)
	got, err := reopened.Releases()
	if err != nil {
		t.Fatal(err)
	}
	want := sources.Release{
		Digest: digestOf(payload), SourceDigest: sourceA, Environment: Production, Sequence: 1, ProductionApproved: true,
		Serving: true, AwaitingApproval: true, PersonSigned: true,
	}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// TestLedgerKeepsTheNewestReleases proves the ledger keeps the newest 100 admitted releases and one entry per release.
func TestLedgerKeepsTheNewestReleases(t *testing.T) {
	rec := record{}
	for sequence := range int64(keepAdmitted + 5) {
		rec = rec.with(Admitted{Digest: chain.DigestOf([]byte{byte(sequence)}), Environment: staging, Sequence: sequence})
	}
	rec = rec.with(Admitted{Digest: chain.DigestOf([]byte{byte(keepAdmitted + 4)}), Environment: staging, Sequence: 7})
	last := rec.Releases[len(rec.Releases)-1]
	if len(rec.Releases) != keepAdmitted || last.Sequence != 7 {
		t.Fatalf("kept %d releases ending at %d, want %d ending at the release admitted again", len(rec.Releases),
			last.Sequence, keepAdmitted)
	}
}

// TestLedgerRefusesAStateFolderItCannotUse proves a state folder that cannot be made, a ledger that does not read
// and a ledger that cannot be written each refuse with state-not-writable and a sentence naming the fix.
func TestLedgerRefusesAStateFolderItCannotUse(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := OpenLedger(file)
	wantCode(t, "a file where the folder goes", err, chain.CodeStateNotWritable)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ledgerFolder), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ledgerFolder, ledgerFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = OpenLedger(dir)
	wantCode(t, "a ledger that does not read", err, chain.CodeStateNotWritable)
	w := newWorld(t, staging, nil)
	if err := os.Mkdir(w.ledger.path+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	wantCode(t, "a temporary file that cannot be written", w.admit(w.release(rel{}), imageA, nil, w.ring.a),
		chain.CodeStateNotWritable)
	if err := os.Remove(w.ledger.path + ".tmp"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(w.ledger.path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.ledger.path, "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	wantCode(t, "a ledger that cannot be renamed over", w.admit(w.release(rel{}), imageA, nil, w.ring.a),
		chain.CodeStateNotWritable)
}

// TestNewNeedsItsSeams proves the gate refuses to start without the application, environment, policy store, ledger
// or clock, with a sentence naming the wiring.
func TestNewNeedsItsSeams(t *testing.T) {
	if _, err := New(Options{Application: application}); err == nil || !strings.Contains(err.Error(), "wiring") {
		t.Fatalf("got %v, want the wiring sentence", err)
	}
}

// @obligation AC-31
// TestLatchedLedgerKeepsTheChainOn proves the ledger latches the chain on once this server held a policy, before any
// release ran, and that a ledger file lost after the latch refuses to open with state-not-writable rather than start
// the replay guards over.
func TestLatchedLedgerKeepsTheChainOn(t *testing.T) {
	dir := t.TempDir()
	ledger, err := OpenLedger(dir)
	if err != nil || ledger.Latched() {
		t.Fatalf("got %v latched %v, want a fresh ledger not latched", err, ledger.Latched())
	}
	if err := ledger.Latch(); err != nil || !ledger.Latched() {
		t.Fatalf("got %v latched %v, want latched", err, ledger.Latched())
	}
	if err := ledger.Latch(); err != nil {
		t.Fatalf("latching again: %v", err)
	}
	if err := os.Remove(ledger.path); err != nil {
		t.Fatal(err)
	}
	if !ledger.Latched() {
		t.Fatal("the held marker alone did not keep the chain on")
	}
	_, err = OpenLedger(dir)
	wantCode(t, "a ledger lost after the latch", err, chain.CodeStateNotWritable)
}

// TestLatchThatCannotWriteRefuses proves a latch whose ledger or held marker cannot be written refuses with
// state-not-writable.
func TestLatchThatCannotWriteRefuses(t *testing.T) {
	blocked, err := OpenLedger(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(blocked.path+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	wantCode(t, "a ledger that cannot be written", blocked.Latch(), chain.CodeStateNotWritable)
	if err := os.Remove(blocked.path + ".tmp"); err != nil {
		t.Fatal(err)
	}
	blocked.marker = filepath.Join(filepath.Dir(blocked.path), "missing", heldMarker)
	wantCode(t, "a marker that cannot be written", blocked.Latch(), chain.CodeStateNotWritable)
}

// @obligation AC-19
// TestServingReleaseIsKept proves the ledger tells retention which release each environment runs now: the one it
// admitted last.
func TestServingReleaseIsKept(t *testing.T) {
	staged := newWorld(t, staging, nil)
	one := staged.release(rel{sequence: 1})
	wantCode(t, "the first release", staged.admit(one, imageA, nil, staged.ring.a), admitted)
	wantCode(t, "the second release", staged.admit(staged.release(rel{sequence: 2, previous: digestOf(one)}), imageA,
		nil, staged.ring.a), admitted)
	got, _ := staged.ledger.Releases()
	if len(got) != 2 || got[0].Serving || !got[1].Serving {
		t.Fatalf("got %+v, want only the second release serving", got)
	}
}

// @obligation AC-19
// TestPendingApprovalIsKept proves the ledger tells retention which production release an approval is still pending
// on, with its source, until that release is admitted.
func TestPendingApprovalIsKept(t *testing.T) {
	w := newWorld(t, Production, nil)
	payload := w.release(rel{})
	wantCode(t, "no approval yet", w.admit(payload, imageA, nil, w.ring.test, w.ring.b), CodeSignerOutside)
	wantCode(t, "no approval again", w.admit(payload, imageA, nil, w.ring.test, w.ring.b), CodeSignerOutside)
	got, _ := w.ledger.Releases()
	if len(got) != 1 || !got[0].AwaitingApproval || got[0].SourceDigest != sourceA || got[0].Serving {
		t.Fatalf("got %+v, want the release an approval is pending on with its source", got)
	}
	wantCode(t, "approved", w.promote(payload, statement{sequence: 1, releases: []string{digestOf(payload)}}), admitted)
	got, _ = w.ledger.Releases()
	if len(got) != 1 || got[0].AwaitingApproval || !got[0].Serving {
		t.Fatalf("got %+v, want the approved release serving and nothing pending", got)
	}
}
