package apply

import (
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// liftable is a refusal its seam marks as one the next sync reply may lift, as the release gate marks a break glass
// hold or an approval statement not attached yet.
type liftable struct {
	error
}

func (liftable) Passing() bool {
	return true
}

func (l liftable) Unwrap() error {
	return l.error
}

// @obligation AC-31
// @obligation AC-72
// TestHoldAndMissingApprovalAreTriedAgain proves a refusal the release gate marks Passing, a break glass hold or an
// approval statement Egret has not attached yet, is counted once, never remembered as refused, tried again on every
// sync, and the same desired state applies once the gate admits it.
func TestHoldAndMissingApprovalAreTriedAgain(t *testing.T) {
	for _, code := range []string{"production-break-glass-hold", "approval-signer-outside"} {
		f, _, gate := chainFixture(t, nil, liftable{chain.Refuse(code)})
		reply := egret.Reply{Desired: f.desired(f.doc, 1, egret.ActionHealth)}
		f.steps([]step{{"the first sync", reply, code}, {"a later sync", reply, code}})
		if !slices.Equal(f.record.refusals, []string{"approval:" + code}) || len(f.exec.ran) != 0 {
			t.Fatalf("%s: got refusals %v and %d runs, want one count and no run", code, f.record.refusals,
				len(f.exec.ran))
		}
		gate.err = nil
		f.steps([]step{{"once the gate admits", reply, CodeApplied}})
	}
}

// TestEachRefusalIsCountedOnce proves a desired state tried on every sync is counted once per refusal code: a passing
// code once however many syncs it waits, and the lasting code it is finally refused with once more, so observed state
// shows that reason; the memory of waiting states then forgets it.
func TestEachRefusalIsCountedOnce(t *testing.T) {
	f, _, gate := chainFixture(t, nil, chain.Refuse(chain.CodeReleasePolicyUnknown))
	reply := egret.Reply{Desired: f.desired(f.doc, 1, egret.ActionHealth)}
	for range 3 {
		f.steps([]step{{"a policy not sent yet", reply, chain.CodeReleasePolicyUnknown}})
	}
	gate.err = chain.Refuse("release-outside-policy")
	f.steps([]step{{"a lasting refusal", reply, "release-outside-policy"}, {"the same again", reply, CodeSeen}})
	want := []string{"release:" + chain.CodeReleasePolicyUnknown, "release:release-outside-policy"}
	if !slices.Equal(f.record.refusals, want) || len(f.pipeline.waiting) != 0 {
		t.Fatalf("got refusals %v and %d waiting, want %v and none", f.record.refusals, len(f.pipeline.waiting), want)
	}
}
