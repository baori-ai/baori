package approval_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/approval"
)

// AC-8: a control that ends a run closes its pending approval whatever its deadline, and leaves an answered one.
func TestAC8AControlClosesOnlyAPendingApproval(t *testing.T) {
	pending := store.Approval{Status: store.ApprovalPending}
	if !approval.Close(&pending) || pending.Status != store.ApprovalExpired {
		t.Errorf("a pending approval was not closed: %+v", pending)
	}
	answered := store.Approval{Status: store.ApprovalApproved}
	if approval.Close(&answered) || answered.Status != store.ApprovalApproved {
		t.Errorf("an answered approval was closed: %+v", answered)
	}
}

// AC-30: a released run's pending approval moves its set times on by the time held; an unset or answered one stays.
func TestAC30AReleasedApprovalMovesOnlyItsSetTimes(t *testing.T) {
	held := store.Approval{Status: store.ApprovalPending, ExpiresAt: created(), EscalateAt: created().Add(time.Hour)}
	approval.Shift(&held, time.Hour)
	if !held.ExpiresAt.Equal(created().Add(time.Hour)) || !held.EscalateAt.Equal(created().Add(2*time.Hour)) ||
		!held.RemindAt.IsZero() {
		t.Errorf("the shifted approval is %+v", held)
	}
	answered := store.Approval{Status: store.ApprovalDeclined, ExpiresAt: created()}
	approval.Shift(&answered, time.Hour)
	if !answered.ExpiresAt.Equal(created()) {
		t.Errorf("an answered approval moved to %v", answered.ExpiresAt)
	}
}
