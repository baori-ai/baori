package slice

import (
	"testing"
	"time"
)

func startOf() time.Time { return time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC) }

func TestAC13UnderTestFastTheCeilingIsSixtySecondsAfterTheStretchAndNearAtFortyEight(t *testing.T) {
	start := startOf()
	w, ok := CeilingOf(start, time.Time{}, start.Add(time.Minute), ProfileTestFast)
	if !ok || !w.Until.Equal(start.Add(2*time.Minute)) || !w.Near().Equal(start.Add(time.Minute+48*time.Second)) {
		t.Errorf("the window is %+v near %v", w, w.Near())
	}
}

func TestAC13TheEarlierOfTheInvocationEndAndTheProfileCeilingWins(t *testing.T) {
	start := startOf()
	w, _ := CeilingOf(start, start.Add(30*time.Second), start, ProfileTestFast)
	if !w.Until.Equal(start.Add(30*time.Second)) || !w.Near().Equal(start.Add(24*time.Second)) {
		t.Errorf("the invocation end did not win: %+v", w)
	}
	w, _ = CeilingOf(start, start.Add(15*time.Minute), start, ProfileTestFast)
	if !w.Until.Equal(start.Add(time.Minute)) {
		t.Errorf("the profile ceiling did not win: %+v", w)
	}
	w, ok := CeilingOf(start, start.Add(15*time.Minute), start, "")
	if !ok || !w.Near().Equal(start.Add(12*time.Minute)) {
		t.Errorf("an invocation with an end and no profile gave %+v", w)
	}
}

func TestAC15AServerWithNoProfileHasNoCeiling(t *testing.T) {
	start := startOf()
	if w, ok := CeilingOf(start, time.Time{}, start, ""); ok {
		t.Errorf("a server has the ceiling %+v", w)
	}
}
