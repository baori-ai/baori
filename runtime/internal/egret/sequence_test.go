package egret

import (
	"crypto"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// @obligation AC-47
// AC-47: accepted desired states up to sequence 7 from one signer survive a restart of the receiver: 7 and 6 are then
// refused with document-older, sequence 1 of another document type is accepted, and after re-enrolment the connector
// accepts sequence 1 again while the old enrolment's counters are gone.
func TestSequenceScopeAndReEnrolment(t *testing.T) {
	doc := newKey(t)
	pinned := pinnedOf(newKey(t), doc, kidEgret1)
	now := time.Unix(1_800_000_000, 0)
	store := NewFileStore(filepath.Join(t.TempDir(), "state.json"))
	state := State{Trust: Confirmed}.ReEnrolled("enrol-old")
	verify := func(pt dsse.PayloadType, seq int64) Verified {
		t.Helper()
		raw := signEnv(t, doc, kidEgret1, pt, docClaims{Freshness: freshAt(now, seq)})
		verified, err := VerifyDocument(pinned, pt, raw, now, nil)
		if err != nil {
			t.Fatalf("sequence %d did not verify: %v", seq, err)
		}
		return verified
	}
	restarted := acceptThenRestart(t, store, state, now, func(seq int64) Verified {
		return verify(dsse.PayloadTypeC9DesiredState, seq)
	})
	for _, seq := range []int64{7, 6} {
		err := restarted.Ledger.Admit(restarted.Enrolment, verify(dsse.PayloadTypeC9DesiredState, seq), now)
		if !errors.Is(err, ErrOlder) {
			t.Errorf("sequence %d after the restart: got %v, want document-older", seq, err)
		}
	}
	snapshot := verify(dsse.PayloadTypeC9PermissionSnapshot, 1)
	if err := restarted.Ledger.Admit(restarted.Enrolment, snapshot, now); err != nil {
		t.Errorf("sequence 1 of another document type: got %v, want accepted", err)
	}
	reEnrolled := restarted.ReEnrolled("enrol-new")
	if err := reEnrolled.Ledger.Admit(reEnrolled.Enrolment, verify(dsse.PayloadTypeC9DesiredState, 1), now); err != nil {
		t.Errorf("sequence 1 after re-enrolment: got %v, want accepted", err)
	}
	if got := reEnrolled.Ledger.Last("enrol-old", kidEgret1, dsse.PayloadTypeC9DesiredState); got != 0 ||
		len(reEnrolled.Ledger.Sequences) != 0 {
		t.Errorf("the old enrolment's counters stayed: %v", reEnrolled.Ledger.Sequences)
	}
	if restarted.Ledger.Last("enrol-old", kidEgret1, dsse.PayloadTypeC9DesiredState) != 7 {
		t.Error("re-enrolling changed the state it was copied from")
	}
}

// acceptThenRestart accepts sequences 1 to 7, saves the state and reads it back as a restarted receiver would.
func acceptThenRestart(t *testing.T, store Store, state State, now time.Time, verify func(int64) Verified) State {
	t.Helper()
	for seq := int64(1); seq <= 7; seq++ {
		verified := verify(seq)
		if err := state.Ledger.Admit(state.Enrolment, verified, now); err != nil {
			t.Fatalf("sequence %d was refused: %v", seq, err)
		}
		state.Ledger = state.Ledger.Record(state.Enrolment, verified, now)
	}
	if err := store.Save(state); err != nil {
		t.Fatal(err)
	}
	restarted, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return restarted
}

// @obligation AC-47
// AC-47: the sequence is kept per signer key id: a second pinned key starts its own counter.
func TestSequenceIsPerSigner(t *testing.T) {
	first, second := newKey(t), newKey(t)
	pinned := NewPinned(newKey(t).Public(), map[string]crypto.PublicKey{
		kidEgret1: first.Public(), kidEgret2: second.Public(),
	})
	now := time.Unix(1_800_000_000, 0)
	one, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, signDoc(t, first, kidEgret1, now, 5), now, nil)
	if err != nil {
		t.Fatal(err)
	}
	ledger := Ledger{}.Record("e", one, now)
	two, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, signDoc(t, second, kidEgret2, now, 1), now, nil)
	if err != nil || two.KeyID != kidEgret2 {
		t.Fatalf("got %+v, %v, want the document verified under egret-2", two, err)
	}
	if err := ledger.Admit("e", two, now); err != nil {
		t.Fatalf("sequence 1 from another signer: got %v, want accepted", err)
	}
}

func TestOutboundSequenceRises(t *testing.T) {
	ledger, first := Ledger{}.Next("e", "k", dsse.PayloadTypeC9SyncCall)
	ledger, second := ledger.Next("e", "k", dsse.PayloadTypeC9SyncCall)
	_, other := ledger.Next("e", "k", dsse.PayloadTypeC9ObservedState)
	if first != 1 || second != 2 || other != 1 {
		t.Fatalf("got %d, %d, %d, want 1, 2 and 1 for another type", first, second, other)
	}
	if ledger.ReEnrolled("f").Sequences["out\n"+counterKey("e", "k", dsse.PayloadTypeC9SyncCall)] != 0 {
		t.Fatal("re-enrolment kept the old outbound counter")
	}
}
