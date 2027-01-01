package slice_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/slice"
)

func TestAC22TheDefaultGivesAForEachFourLanesNeverMoreThanTheItemsLeft(t *testing.T) {
	p := slice.Clamp(nil)
	each := slice.LoopRef{Path: "notify"}
	for left, want := range map[int]int{-1: 4, 10: 4, 4: 4, 2: 2, 1: 1, 0: 1} {
		if got := p.LanesAllowed(each, slice.LaneSignals{ItemsLeft: left}); got != want {
			t.Errorf("%d items left gave %d lanes, want %d", left, got, want)
		}
	}
	if got := (slice.Standard{Lanes: 8}).LanesAllowed(each, slice.LaneSignals{ItemsLeft: -1}); got != 8 {
		t.Errorf("a policy of 8 lanes gave %d", got)
	}
}

// greedy is a policy that asks for many lanes everywhere, as a cloud package might.
type greedy struct{ slice.Standard }

func (greedy) LanesAllowed(slice.LoopRef, slice.LaneSignals) int { return 64 }

func TestAC21AnInOrderLoopGetsOneLaneWhateverThePolicySays(t *testing.T) {
	p := slice.Clamp(greedy{})
	if got := p.LanesAllowed(slice.LoopRef{InOrder: true}, slice.LaneSignals{ItemsLeft: 100}); got != 1 {
		t.Errorf("an in-order loop got %d lanes", got)
	}
	if got := p.LanesAllowed(slice.LoopRef{}, slice.LaneSignals{ItemsLeft: 100}); got != 64 {
		t.Errorf("a for each loop got %d lanes, want the policy's 64", got)
	}
	if slice.Clamp(p) != p {
		t.Error("clamping twice wrapped twice")
	}
}

// none is a policy that gives no lanes at all.
type none struct{ slice.Standard }

func (none) LanesAllowed(slice.LoopRef, slice.LaneSignals) int { return 0 }

func TestAForEachNeverGetsFewerThanOneLane(t *testing.T) {
	if got := slice.Clamp(none{}).LanesAllowed(slice.LoopRef{}, slice.LaneSignals{ItemsLeft: 5}); got != 1 {
		t.Errorf("got %d lanes", got)
	}
}

func TestTheDefaultHandsOverOnlyWhenTheInvocationEndsAndTimeRunsLow(t *testing.T) {
	p := slice.Clamp(nil)
	cases := []struct {
		times slice.Times
		want  bool
	}{
		{slice.Times{Elapsed: 48 * time.Hour, SinceCheckpoint: time.Hour}, false},
		{slice.Times{Ends: true, TimeLeft: 59 * time.Second}, true},
		{slice.Times{Ends: true, TimeLeft: 60 * time.Second}, false},
		{slice.Times{Ends: true, TimeLeft: 10 * time.Minute, SinceCheckpoint: time.Hour}, false},
	}
	for _, c := range cases {
		if got := p.ShouldHandOver(c.times); got != c.want {
			t.Errorf("%+v gave %v", c.times, got)
		}
	}
}

func TestTheDefaultCheckpointsEverySixtySeconds(t *testing.T) {
	if got := slice.Clamp(nil).CheckpointEvery(); got != time.Minute {
		t.Errorf("default interval %s", got)
	}
	if got := (slice.Standard{Every: 5 * time.Second}).CheckpointEvery(); got != 5*time.Second {
		t.Errorf("profile interval %s", got)
	}
}

func TestAZeroStandardTakesTheDefaults(t *testing.T) {
	var zero slice.Standard
	lanes := zero.LanesAllowed(slice.LoopRef{}, slice.LaneSignals{ItemsLeft: -1})
	if zero.CheckpointEvery() != slice.DefaultCheckpointEvery || lanes != slice.DefaultLanes {
		t.Error("a zero policy did not take the defaults")
	}
}

func TestTheTestFastProfileHasTheValuesOfSection11(t *testing.T) {
	p, ok := slice.ProfileNamed(slice.ProfileTestFast)
	if !ok || p.Ceiling != time.Minute || p.Slice != 45*time.Second || p.CheckpointEvery != 5*time.Second ||
		p.ParkThreshold != 2*time.Second {
		t.Fatalf("test-fast is %+v", p)
	}
	policy := slice.Clamp(slice.Default().ForPlan(slice.ProfileTestFast))
	if policy.CheckpointEvery() != 5*time.Second {
		t.Errorf("interval %s", policy.CheckpointEvery())
	}
	if !policy.ShouldHandOver(slice.Times{Ends: true, TimeLeft: time.Hour, Elapsed: 45 * time.Second}) {
		t.Error("a 45 s slice did not hand over")
	}
	if policy.ShouldHandOver(slice.Times{Elapsed: time.Hour}) {
		t.Error("a server with no end handed over under test-fast")
	}
	if slice.Default().ForPlan("") != slice.Policy(slice.Default()) {
		t.Error("no profile is not the default")
	}
}
