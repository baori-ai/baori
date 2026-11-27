package egret

import "testing"

// @obligation AC-7
// AC-7: a restored Egret that reports a document the connector has no record of issuing opens a case; the connector
// supplies the signed documents it holds (EC-3).
func TestAc7ReconcileSuppliesHeld(t *testing.T) {
	held := Held{
		DesiredToken: heldDesired, DesiredSeq: 5, DesiredHash: "dh",
		SnapshotToken: heldSnapshot, SnapshotSeq: 9, SnapshotHash: "sh",
	}
	report := held.Report()
	if report.DesiredSeq != 5 || report.SnapshotHash != "sh" {
		t.Fatalf("the sync report did not carry the held numbers and hashes: %+v", report)
	}
	desired, snapshot := held.Supply()
	if desired != heldDesired || snapshot != heldSnapshot {
		t.Fatalf("the connector did not supply the documents it holds")
	}
}
