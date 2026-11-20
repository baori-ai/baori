package egret

import "testing"

// @obligation AC-7
// AC-7: a restored Egret that reports a document the connector has no record of issuing opens a case; the connector
// supplies the signed documents it holds; a removal re-applies by itself; a widening waits; nothing wider is applied
// while the case is open (EC-3).
func TestAc7ReconcileSuppliesHeldAndHoldsWidenings(t *testing.T) {
	held := Held{
		DesiredToken: "desired-token", DesiredSeq: 5, DesiredHash: "dh",
		SnapshotToken: "snapshot-token", SnapshotSeq: 9, SnapshotHash: "sh",
	}
	report := held.Report()
	if report.DesiredSeq != 5 || report.SnapshotHash != "sh" {
		t.Fatalf("the sync report did not carry the held numbers and hashes: %+v", report)
	}
	desired, snapshot := held.Supply()
	if desired != "desired-token" || snapshot != "snapshot-token" {
		t.Fatalf("the connector did not supply the documents it holds")
	}
	var reconcile Case
	reconcile.Open()
	if !reconcile.IsOpen() {
		t.Fatalf("the case did not open")
	}
	if !reconcile.Admits(Removal) {
		t.Fatalf("a removal did not re-apply while the case was open")
	}
	if reconcile.Admits(Widening) {
		t.Fatalf("a widening was applied while the case was open")
	}
	reconcile.Close()
	if !reconcile.Admits(Widening) {
		t.Fatalf("a widening was still held after the case closed")
	}
}

// @obligation AC-7
// AC-7: a new snapshot that only removes grants is a removal; one that adds a grant is a widening.
func TestAc7ClassifiesRemovalAndWidening(t *testing.T) {
	before := PermissionSnapshot{Grants: []string{"a", "b"}}
	removal := PermissionSnapshot{Grants: []string{"a"}}
	widening := PermissionSnapshot{Grants: []string{"a", "b", "c"}}
	if Classify(before, removal) != Removal {
		t.Fatalf("a narrowing was not a removal")
	}
	if Classify(before, widening) != Widening {
		t.Fatalf("an addition was not a widening")
	}
	if Classify(before, before) != NoChange {
		t.Fatalf("an unchanged snapshot was a change")
	}
	mixed := PermissionSnapshot{Grants: []string{"a", "c"}}
	if Classify(before, mixed) != Widening {
		t.Fatalf("a snapshot that adds a grant was not a widening")
	}
}
