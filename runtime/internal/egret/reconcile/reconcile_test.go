package reconcile

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// @obligation AC-7
// AC-7: while a reconcile case is open a removal re-applies by itself, a widening waits and nothing wider is applied
// (EC-3); once it closes a widening applies.
func TestAc7ReconcileHoldsWidenings(t *testing.T) {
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
	before := egret.PermissionSnapshot{Grants: []string{"a", "b"}}
	removal := egret.PermissionSnapshot{Grants: []string{"a"}}
	widening := egret.PermissionSnapshot{Grants: []string{"a", "b", "c"}}
	if Classify(before, removal) != Removal {
		t.Fatalf("a narrowing was not a removal")
	}
	if Classify(before, widening) != Widening {
		t.Fatalf("an addition was not a widening")
	}
	if Classify(before, before) != NoChange {
		t.Fatalf("an unchanged snapshot was a change")
	}
	mixed := egret.PermissionSnapshot{Grants: []string{"a", "c"}}
	if Classify(before, mixed) != Widening {
		t.Fatalf("a snapshot that adds a grant was not a widening")
	}
}
