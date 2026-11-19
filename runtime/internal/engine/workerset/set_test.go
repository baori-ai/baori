package workerset_test

import (
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/workerset"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestANewWorkerBecomesCurrentAndTheOldOneStaysListed(t *testing.T) {
	set := workerset.New("old", 1)
	if set.Current() != 0 {
		t.Fatalf("got %d, want generation zero", set.Current())
	}
	if got := set.Add("new", 2); got != 1 {
		t.Errorf("got %d, want generation one", got)
	}
	if set.Current() != 1 || set.At(0) != 1 || set.At(1) != 2 {
		t.Errorf("got current %d, %d and %d", set.Current(), set.At(0), set.At(1))
	}
	want := []workerset.Status{{Address: "old", LiveRuns: 3}, {Generation: 1, Address: "new", Current: true}}
	if got := set.Statuses(map[int]int{0: 3}); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestOnlyRunsThatAreNotFinalHoldTheirWorker(t *testing.T) {
	set := workerset.New("old", 1)
	set.Add("new", 2)
	runs := []store.Run{{Worker: 0, Status: "running"}, {Worker: 0, Status: "completed"}, {Worker: 1, Status: "parked"}}
	got := set.StatusesOf(runs, func(status string) bool { return status == "completed" })
	if got[0].LiveRuns != 1 || got[1].LiveRuns != 1 {
		t.Fatalf("got %+v", got)
	}
}
