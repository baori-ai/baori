package slice

import (
	"context"
	"slices"
	"testing"
	"time"
)

// stepClock is a clock whose time moves by each sleep, or that never wakes when asleep is set.
type stepClock struct {
	now    time.Time
	asleep bool
}

func (c *stepClock) Now() time.Time { return c.now }

func (c *stepClock) Sleep(ctx context.Context, d time.Duration) error {
	if c.asleep {
		<-ctx.Done()
		return ctx.Err()
	}
	c.now = c.now.Add(d)
	return nil
}

func TestAC13AWatchTellsTheTimeLeftOnceNearTheCeilingAndNothingWhenEndedFirst(t *testing.T) {
	start := startOf()
	w := Window{From: start, Until: start.Add(100 * time.Second)}
	told := []time.Duration{}
	stop := w.Watch(&stepClock{now: start}, func(left time.Duration) { told = append(told, left) })
	stop()
	if len(told) != 1 || told[0] != 20*time.Second {
		t.Fatalf("told %v, want 20s once", told)
	}
	quiet := w.Watch(&stepClock{now: start, asleep: true}, func(left time.Duration) { told = append(told, left) })
	quiet()
	if len(told) != 1 {
		t.Fatalf("a watch ended before the near point told %v", told)
	}
}

// pagesOf asks a watch for the lanes of one page after another.
func pagesOf(w *LaneWatch, signals ...LaneSignals) []int {
	given := make([]int, len(signals))
	for i, s := range signals {
		s.ItemsLeft = -1
		given[i] = w.Next(s)
	}
	return given
}

// @obligation AC-59
func TestAC59A429HalvesTheLanesOfTheNextPageAndEachCleanPageAddsOneBackUpToTheDial(t *testing.T) {
	limited, clean := LaneSignals{RateLimited: true}, LaneSignals{}
	w := &LaneWatch{Policy: Clamp(Default())}
	if got := pagesOf(w, clean, limited, clean, clean, clean); !slices.Equal(got, []int{4, 2, 3, 4, 4}) {
		t.Errorf("one 429 on page 1 gave the lanes %v", got)
	}
	w = &LaneWatch{Policy: Clamp(Standard{Lanes: 8})}
	if got := pagesOf(w, clean, limited, limited, limited, limited); !slices.Equal(got, []int{8, 4, 2, 1, 1}) {
		t.Errorf("a 429 on every page gave the lanes %v", got)
	}
	w = &LaneWatch{Policy: Clamp(Default()), Loop: LoopRef{InOrder: true}}
	if got := pagesOf(w, clean, limited, clean); !slices.Equal(got, []int{1, 1, 1}) {
		t.Errorf("an in-order loop got the lanes %v", got)
	}
}

// @obligation AC-60
func TestAC60AStorePoolWithFewerFreeConnectionsThanLanesLowersThemAndAStoreWithNoPoolChangesNothing(t *testing.T) {
	free := func(n int) LaneSignals { return LaneSignals{Store: Room{Pooled: true, Free: n}} }
	w := &LaneWatch{Policy: Clamp(Default())}
	if got := pagesOf(w, free(3), free(0), free(0), free(9), free(2)); !slices.Equal(got, []int{2, 1, 1, 2, 2}) {
		t.Errorf("a short pool gave the lanes %v", got)
	}
	w = &LaneWatch{Policy: Clamp(Default())}
	if got := pagesOf(w, LaneSignals{}, LaneSignals{}, LaneSignals{}); !slices.Equal(got, []int{4, 4, 4}) {
		t.Errorf("a store with no pool gave the lanes %v", got)
	}
	w = &LaneWatch{Policy: Clamp(Default())}
	nine, two := w.Next(LaneSignals{ItemsLeft: 9}), w.Next(LaneSignals{ItemsLeft: 2})
	if nine != 4 || two != 2 {
		t.Errorf("nine then two items left gave the lanes %d and %d", nine, two)
	}
}
