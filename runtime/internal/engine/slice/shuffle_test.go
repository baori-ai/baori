package slice

import (
	"slices"
	"testing"
)

func TestAC26LanesNamedReadsPolicyInOrderAndShuffledAndRefusesAnythingElse(t *testing.T) {
	for name, want := range map[string]Lanes{
		"": {}, LanesPolicy: {}, LanesInOrder: {InOrder: true}, LanesShuffled: {Shuffled: true, Seed: 7},
	} {
		got, err := LanesNamed(name, 7)
		if err != nil || got != want {
			t.Errorf("--lanes %q gave %+v (%v), want %+v", name, got, err, want)
		}
	}
	if _, err := LanesNamed("sideways", 1); err == nil {
		t.Error("--lanes sideways was not refused")
	}
}

func TestAC26InOrderLanesRunOneItemAtATimeAndOthersKeepThePolicysLanes(t *testing.T) {
	if got := (Lanes{InOrder: true}).Cap(4); got != 1 {
		t.Errorf("in-order lanes gave %d", got)
	}
	if got := (Lanes{Shuffled: true}).Cap(4); got != 4 {
		t.Errorf("shuffled lanes gave %d", got)
	}
}

func TestAC26ShuffledLanesStartEveryItemOnceInAnOrderTheSeedRepeats(t *testing.T) {
	if (Lanes{}).Order() != nil {
		t.Error("lanes in item order gave an order")
	}
	first, again := (Lanes{Shuffled: true, Seed: 3}).Order()(50), (Lanes{Shuffled: true, Seed: 3}).Order()(50)
	if !slices.Equal(first, again) {
		t.Error("the same seed gave two orders")
	}
	sorted := slices.Clone(first)
	slices.Sort(sorted)
	for i, n := range sorted {
		if n != i {
			t.Fatalf("the order %v does not start every item once", first)
		}
	}
	if slices.IsSorted(first) {
		t.Error("a shuffled order of 50 items came out in item order")
	}
}
