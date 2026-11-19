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

// TD-01M7RJKX75YT0FHAH0CJG0KV90: parallel branches stay in one process; each branch in its own invocation lands
// with the Lambda driver. This pin fails the day branches start to split, so the debt is closed on purpose.
func TestAC65ParallelBranchesStayInOneProcessOnAServer(t *testing.T) {
	for _, branches := range []int{1, 2, 16} {
		if got := split.Branches(branches); got.Split || split.ReasonBranches == "" {
			t.Errorf("%d branches split: %+v", branches, got)
		}
	}
}
