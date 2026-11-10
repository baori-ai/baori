package store_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Proves AC-10.
func TestAC10TheMonthOfASpendIsItsUTCCalendarMonth(t *testing.T) {
	late := time.Date(2026, 11, 30, 23, 30, 0, 0, time.FixedZone("west", -2*60*60))
	if got := store.MonthOf(late); got != "2026-12" {
		t.Fatalf("the month is %s, want the UTC month 2026-12", got)
	}
}

func TestALateAnswerSaysWhenTheTimeRanOutAndMatchesTheExpiredError(t *testing.T) {
	late := &store.LateAnswer{ID: "ap_1", ExpiresAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}
	if late.Error() != "approval ap_1: the time to answer ran out at 2026-11-01T00:00:00Z, and the run stopped" ||
		!late.Is(store.ErrApprovalExpired) || late.Is(store.ErrNotFound) {
		t.Fatalf("the late answer reads %q", late.Error())
	}
}
