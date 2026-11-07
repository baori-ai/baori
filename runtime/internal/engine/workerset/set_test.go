package workerset_test

import (
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/workerset"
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
