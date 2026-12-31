package capacity_test

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/controls/capacity"
)

// The calls that fail in more than one test.
const (
	failLoad = "load"
	failSet  = "set"
)

var errDown = errors.New("down")

// held is one note and one cap in memory; each named call can fail, and a call can do something first.
type held struct {
	// hang is how many of the next changes of the cap AWS never answers.
	hang  int
	note  capacity.Note
	found bool
	lanes []int
	fails map[string]bool
	// failed is what a call that fails gives, errDown when it is not set.
	failed  error
	onSet   func()
	running int
}

func (h *held) err(call string) error {
	if h.fails[call] {
		return cmp.Or(h.failed, errDown)
	}
	return nil
}

func (h *held) Load(ctx context.Context) (capacity.Note, bool, error) {
	return h.note, h.found, errors.Join(ctx.Err(), h.err(failLoad))
}

func (h *held) Keep(ctx context.Context, note capacity.Note) error {
	if err := errors.Join(ctx.Err(), h.err("keep")); err != nil {
		return err
	}
	h.note, h.found = note, true
	return nil
}

func (h *held) Mark(ctx context.Context, state string, count int) error {
	if err := errors.Join(ctx.Err(), h.err("mark")); err != nil {
		return err
	}
	h.note.State, h.note.Lanes = state, count
	return nil
}

func (h *held) Clear(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	h.note, h.found = capacity.Note{}, false
	return nil
}

type lanes struct{ *held }

func (l lanes) Set(ctx context.Context, count int) error {
	if l.hang > 0 {
		l.hang--
		<-ctx.Done()
	}
	if err := errors.Join(ctx.Err(), l.err(failSet)); err != nil {
		return err
	}
	l.lanes = append(l.lanes, count)
	if l.onSet != nil {
		l.onSet()
	}
	return nil
}

func (l lanes) Clear(ctx context.Context) error { return l.Set(ctx, capacity.Uncapped) }

func over(h *held) *capacity.Stop {
	return &capacity.Stop{Notes: h, Lanes: lanes{h}, Running: func() (int, error) { return h.running, h.err("count") }}
}

func cap40() *int {
	earlier := 40
	return &earlier
}

func TestTheTargetServesTheConsoleAndTheRunsAndIsNeverAboveTheCapBefore(t *testing.T) {
	for _, c := range [][3]int{{40, 3, 34}, {40, 0, 10}, {40, 9, 40}, {4, 2, 4}, {capacity.Uncapped, 2, 26}} {
		if got := capacity.Target(c[0], c[1]); got != c[2] {
			t.Errorf("from %d with %d runs the cap is %d, want %d", c[0], c[1], got, c[2])
		}
	}
}

//nolint:gocyclo // one scenario, read top to bottom
func TestARepeatedStopKeepsTheCapNotedFirstAndLearnsOneNobodyKnew(t *testing.T) {
	h := &held{}
	s := over(h)
	if err := s.Lower(nil, true, false); !errors.Is(err, capacity.ErrUnknown) || s.State() != capacity.NotLowered ||
		s.Earlier() != nil || len(h.lanes) != 0 {
		t.Fatalf("an unknown cap was lowered: %v %v", err, h.lanes)
	}
	if err := s.Lower(cap40(), false, false); err != nil || *s.Earlier() != 40 {
		t.Fatalf("a cap learned later was not noted: %v", err)
	}
	lowered := 10
	if err := s.Lower(&lowered, false, false); err != nil || *s.Earlier() != 40 {
		t.Fatalf("a repeated stop noted the lowered cap: %v", err)
	}
	if err := errors.Join(s.Restore(nil), s.Forget()); err != nil || !slices.Equal(h.lanes, []int{10, 10, 40}) {
		t.Fatalf("the caps set were %v: %v", h.lanes, err)
	}
	if s.State() != capacity.NotLowered || s.Restore(nil) != nil || s.Settle() != nil || len(h.lanes) != 3 {
		t.Fatalf("with no note the cap moved: %v", h.lanes)
	}
}

func TestAReleaseThatComesWhileTheCapSettlesWins(t *testing.T) {
	h := &held{note: capacity.Note{Earlier: 40, Known: true, State: capacity.Lowered}, found: true}
	h.onSet = func() { h.found, h.onSet = false, nil }
	if err := over(h).Settle(); err != nil || !slices.Equal(h.lanes, []int{10, 40}) {
		t.Fatalf("the caps set were %v: %v", h.lanes, err)
	}
}

func TestACapSettledOnceIsNotSetAgain(t *testing.T) {
	h := &held{note: capacity.Note{Earlier: 40, Known: true, State: capacity.Lowered, Lanes: 34}, found: true}
	s := over(h)
	if err := errors.Join(s.Settle(), s.Settle()); err != nil || !slices.Equal(h.lanes, []int{10}) {
		t.Fatalf("the caps set were %v: %v", h.lanes, err)
	}
}

func TestEachStepThatFailsIsSaidAndACapNeverLoweredDoesNotHoldTheStop(t *testing.T) {
	again := func(s *capacity.Stop) error { return s.Lower(nil, false, false) }
	settle := func(s *capacity.Stop) error { return s.Settle() }
	restore := func(s *capacity.Stop) error { return s.Restore(nil) }
	given := func(s *capacity.Stop) error { return s.Restore(cap40()) }
	for _, c := range []struct {
		fails, state string
		run          func(*capacity.Stop) error
		want         error
		after        string
	}{
		{failLoad, capacity.Lowered, again, errDown, capacity.Lowered},
		{"keep", "", func(s *capacity.Stop) error { return s.Lower(cap40(), true, false) }, errDown, ""},
		{"count", capacity.NotLowered, again, errDown, capacity.NotLowered},
		{"mark", capacity.NotLowered, again, errDown, capacity.NotLowered},
		{failSet, capacity.NotLowered, again, errDown, capacity.NotLowered},
		{failSet, capacity.Lowered, settle, errDown, capacity.Lowered},
		{"count", capacity.Lowered, settle, errDown, capacity.Lowered},
		{failLoad, capacity.Lowered, restore, errDown, capacity.Lowered},
		{failSet, capacity.Lowered, restore, errDown, capacity.RestoreFailed},
		{failSet, capacity.RestoreFailed, restore, errDown, capacity.RestoreFailed},
		{failSet, capacity.NotLowered, restore, nil, capacity.NotLowered},
		{failSet, capacity.NotLowered, given, errDown, capacity.RestoreFailed},
		{"", capacity.NotLowered, func(s *capacity.Stop) error { return s.Lower(nil, false, true) }, nil, capacity.Lowered},
	} {
		h := &held{
			note: capacity.Note{Earlier: 40, Known: true, State: c.state}, found: true, fails: map[string]bool{c.fails: true},
		}
		if err := c.run(over(h)); !errors.Is(err, c.want) || h.note.State != c.after {
			t.Errorf("a failed %q from %q gave %v and left %q, want %v and %q", c.fails, c.state, err, h.note.State,
				c.want, c.after)
		}
	}
	h := &held{fails: map[string]bool{failLoad: true}}
	if s := over(h); s.State() != capacity.NotLowered || s.Earlier() != nil {
		t.Error("a note that cannot be read says the capacity is lowered")
	}
}

// A change of the cap that AWS never answers uses up the time of the whole step. What became of the cap is noted all
// the same, so the next undo that fails is said and the stop stays, and the cap before it is never forgotten.
//
// @obligation AC-89
func TestAC89ACapAWSNeverAnsweredForIsNotCalledRestoredByTheNextUndo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &held{}
		s := over(h)
		if err := s.Lower(cap40(), true, false); err != nil {
			t.Fatal(err)
		}
		h.hang = 1
		if err := s.Restore(nil); !errors.Is(err, context.DeadlineExceeded) || s.State() != capacity.RestoreFailed {
			t.Fatalf("AC-89 an undo AWS never answered gave %v and left the state %s", err, s.State())
		}
		h.fails = map[string]bool{failSet: true}
		if err := s.Restore(nil); !errors.Is(err, errDown) || *s.Earlier() != 40 {
			t.Fatalf("AC-89 the next undo said %v while the cap is still %v", err, h.lanes)
		}
		h.fails = nil
		if err := s.Restore(nil); err != nil || !slices.Equal(h.lanes, []int{10, 40}) {
			t.Fatalf("AC-89 the caps set were %v: %v", h.lanes, err)
		}
	})
}

// @obligation AC-89
func TestAC89ALoweringAWSNeverAnsweredIsNotCalledLoweredAndIsPutBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &held{hang: 1}
		s := over(h)
		if err := s.Lower(cap40(), true, false); err == nil || s.State() != capacity.NotLowered {
			t.Fatalf("AC-89 a lowering AWS never answered gave %v and the state %s", err, s.State())
		}
		h.fails = map[string]bool{failSet: true}
		if err := s.Restore(nil); !errors.Is(err, errDown) {
			t.Fatalf("AC-89 AWS may have taken the lowering, and an undo that failed said %v", err)
		}
	})
}

// A connection that breaks while the cap goes down leaves time over and says nothing of what AWS did, so an undo that
// fails keeps the stop. Only AWS answering that it changed nothing lets one go.
//
// @obligation AC-89
func TestAC89ALoweringThatBrokeOffMayHaveBeenTakenAndARefusedOneWasNot(t *testing.T) {
	for _, c := range []struct{ broke, want error }{{errDown, errDown}, {capacity.ErrRefused, nil}} {
		h := &held{failed: c.broke, fails: map[string]bool{failSet: true}}
		s := over(h)
		if err := s.Lower(cap40(), true, false); !errors.Is(err, c.broke) || s.State() != capacity.NotLowered {
			t.Fatalf("AC-89 the lowering gave %v and the state %s", err, s.State())
		}
		if err := s.Restore(nil); !errors.Is(err, c.want) {
			t.Errorf("AC-89 after a lowering that ended with %v an undo that failed said %v", c.broke, err)
		}
	}
}

// A gate that ends between the note and the change of the cap leaves a note that says the cap is not back.
//
// @obligation AC-89
func TestAC89AnUndoCutShortBeforeAWSAnsweredLeavesTheCapNotedAsNotBack(t *testing.T) {
	h := &held{note: capacity.Note{Earlier: 40, Known: true, State: capacity.Lowered, Lanes: 10}, found: true}
	var during string
	h.onSet = func() { during = h.note.State }
	if err := over(h).Restore(nil); err != nil || during != capacity.RestoreFailed || h.note.State != capacity.NotLowered {
		t.Fatalf("AC-89 the state was %q while the cap moved and %q after it: %v", during, h.note.State, err)
	}
}
