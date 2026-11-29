package split_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/split"
)

func TestAC64OnlyAWaitOverTheThresholdOrTimeLeftUnderSixtySecondsSplits(t *testing.T) {
	threshold := split.Threshold(30)
	waits := map[time.Duration]bool{29 * time.Second: false, 30 * time.Second: false, 31 * time.Second: true}
	for length, want := range waits {
		if got := split.Wait(threshold, length); got.Split != want || (want && got.Reason != split.ReasonWait) {
			t.Errorf("a wait of %s gave %+v", length, got)
		}
	}
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	for left, want := range map[time.Duration]bool{59 * time.Second: true, 60 * time.Second: false, time.Hour: false} {
		if got := split.Between(now.Add(left), now); got.Split != want || (want && got.Reason != split.ReasonTimeLow) {
			t.Errorf("%s left gave %+v", left, got)
		}
	}
	if got := split.Between(time.Time{}, now); got.Split {
		t.Errorf("a server with no invocation end split: %+v", got)
	}
}

func TestAC66TheThresholdIsTheConfiguredSecondsOrThirty(t *testing.T) {
	if split.Threshold(0) != 30*time.Second || split.Threshold(45) != 45*time.Second {
		t.Errorf("thresholds %s %s", split.Threshold(0), split.Threshold(45))
	}
}

// AC-10 (SV-20): a server has no invocation seam, so parallel branches stay in one process whatever their number.
func TestAC65ParallelBranchesStayInOneProcessOnAServer(t *testing.T) {
	for _, branches := range []int{0, 1, 2, 16, 17} {
		group := split.Group{Branches: branches}
		if got := split.Branches(group); got.Split || split.Own(group) != 0 || split.ReasonBranches == "" {
			t.Errorf("%d branches on a server split: %+v", branches, got)
		}
	}
}

// AC-12 (SV-21): with the invocation seam, 0 and 1 branches keep today's path, 16 all get their own invocation, and of
// 17 the first 16 do and the 17th runs in the group's own invocation.
func TestAC12WithTheSeamZeroAndOneStayAndAtMostSixteenBranchesGetTheirOwnInvocation(t *testing.T) {
	rows := map[int]int{0: 0, 1: 0, 2: 2, 16: 16, 17: 16}
	for branches, own := range rows {
		group := split.Group{Branches: branches, Invocations: true}
		verdict := split.Branches(group)
		if got := split.Own(group); got != own || verdict.Split != (own > 0) {
			t.Errorf("%d branches gave %d own invocations and %+v, want %d", branches, got, verdict, own)
		}
		if verdict.Split && verdict.Reason != split.ReasonBranches {
			t.Errorf("%d branches split for %q", branches, verdict.Reason)
		}
	}
	if split.BranchCap != 16 || split.BranchRetries != 2 {
		t.Errorf("the cap is %d and the retries %d, want 16 and 2", split.BranchCap, split.BranchRetries)
	}
}
