package egret

import (
	"testing"
	"time"
)

// @obligation AC-4
// AC-4: given the last applied sequence number, an older, an equal and a reordered document are refused and a newer one
// applies, for the desired state and the permission snapshot independently.
func TestAc4NeverOlderPerStream(t *testing.T) {
	base := time.Unix(1000, 0)
	last := SeqAt(base)
	older := SeqAt(base.Add(-time.Second))
	equal := SeqAt(base)
	newer := SeqAt(base.Add(time.Second))
	if older.Newer(last) || equal.Newer(last) {
		t.Fatalf("an older or equal number counted as newer")
	}
	if !newer.Newer(last) {
		t.Fatalf("a newer number did not count as newer")
	}
	state := State{Trust: Confirmed}.Applied(DesiredStream, last, "d")
	if state.Accepts(DesiredStream, older) || state.Accepts(DesiredStream, equal) {
		t.Fatalf("desired stream accepted a not-newer document")
	}
	if !state.Accepts(DesiredStream, newer) {
		t.Fatalf("desired stream refused a newer document")
	}
	if !state.Accepts(SnapshotStream, older) {
		t.Fatalf("the snapshot stream was not independent of the desired stream")
	}
}

func TestSeqRoundTripsTime(t *testing.T) {
	at := time.Unix(0, 1234567890).UTC()
	if !SeqAt(at).Time().Equal(at) {
		t.Fatalf("sequence number did not round-trip its issue time")
	}
}

// @obligation AC-94
func TestCallsStreamKeepsItsOwnMark(t *testing.T) {
	base := time.Unix(2000, 0)
	state := State{Trust: Confirmed}.Applied(CallsStream, SeqAt(base), "calls-hash")
	if state.Calls.Hash != "calls-hash" || state.Desired.Seq != 0 || state.Snapshot.Seq != 0 {
		t.Fatalf("the calls mark leaked into another stream: %+v", state)
	}
	if state.Accepts(CallsStream, SeqAt(base)) || !state.Accepts(CallsStream, SeqAt(base.Add(time.Second))) {
		t.Fatal("the calls stream is not never-older on its own mark")
	}
	if !state.Accepts(DesiredStream, SeqAt(base)) {
		t.Fatal("the calls mark held back the desired state")
	}
}
