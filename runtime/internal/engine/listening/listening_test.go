package listening_test

import (
	"context"
	"runtime"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestAHandOffReachesOnlyAListenerOfTheRunAtOrUnderItsPathUntilItIsFull(t *testing.T) {
	var board listening.Board
	other := listening.Handed{Approval: store.Approval{RunID: "run_b", Path: "g.ask"}}
	if board.HandOff(other) {
		t.Fatal("a board with no listener took a hand-off")
	}
	l := board.Listen("run_a", "g")
	board.Listen("run_a", "h")
	if board.HandOff(other) {
		t.Fatal("a listener of another run took the hand-off")
	}
	under := listening.Handed{Approval: store.Approval{RunID: "run_a", Path: "g.ask"}, Nudge: store.NudgeEscalate}
	for range 3 {
		if !board.HandOff(under) {
			t.Fatal("the listener under the path refused the hand-off")
		}
	}
	if board.HandOff(under) {
		t.Fatal("a full listener took a fourth hand-off")
	}
	if got := <-l.Handed; got.Nudge != store.NudgeEscalate {
		t.Fatalf("the listener was handed %+v", got)
	}
	board.Unlisten(l)
	if board.HandOff(listening.Handed{Approval: store.Approval{RunID: "run_a", Path: "g"}}) {
		t.Fatal("a removed listener took a hand-off")
	}
}

func TestSiblingsEndWhenTheLastChildIsDone(t *testing.T) {
	work := listening.NewSiblings(2)
	work.Done()
	select {
	case <-work.Ended:
		t.Fatal("the siblings ended with one child at work")
	default:
	}
	work.Done()
	<-work.Ended
}

func TestWaitingForNamesTheSlotsThatHaveNotAnswered(t *testing.T) {
	approval := store.Approval{Approvers: []string{"lead", "finance"}, Answers: []store.Answer{{Slot: "lead"}}}
	if got := listening.WaitingFor(approval); !slices.Equal(got, []any{"finance"}) {
		t.Fatalf("waiting for %v", got)
	}
}

const (
	runR   = "r"
	pathA  = "a"
	paused = "paused"
	gone   = "expired"
	remind = "remind"
)

func expiredOf(listening.Handed) string { return gone }

func handOff(b *listening.Board, h listening.Handed) {
	for !b.HandOff(h) {
		runtime.Gosched()
	}
}

func TestAC44APausedChildNotesNudgesAndStopsOnAnExpiryWhileItsSiblingsWork(t *testing.T) {
	var b listening.Board
	noted := 0
	go func() {
		handOff(&b, listening.Handed{Approval: store.Approval{RunID: runR, Path: pathA}, Nudge: remind})
		handOff(&b, listening.Handed{Approval: store.Approval{RunID: runR, Path: pathA}})
	}()
	note := func(listening.Handed) { noted++ }
	got := listening.Await(t.Context(), &b, runR, pathA, listening.NewSiblings(2), note, expiredOf, paused)
	if got != gone || noted != 1 {
		t.Fatalf("got %q noted %d", got, noted)
	}
}

func TestAC44OnceItsSiblingsEndAChildDrainsWhatWasHandedAndStaysPausedOrStops(t *testing.T) {
	for range 50 {
		for want, nudge := range map[string]string{paused: remind, gone: ""} {
			var b listening.Board
			work := listening.NewSiblings(2)
			first := true
			note := func(listening.Handed) {
				if first {
					first = false
					handOff(&b, listening.Handed{Approval: store.Approval{RunID: runR, Path: pathA}, Nudge: nudge})
					work.Done()
				}
			}
			go handOff(&b, listening.Handed{Approval: store.Approval{RunID: runR, Path: pathA}, Nudge: remind})
			if got := listening.Await(t.Context(), &b, runR, pathA, work, note, expiredOf, paused); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		}
	}
}

func TestAC44AChildWhoseDriveEndsStopsListeningAndStaysPaused(t *testing.T) {
	var b listening.Board
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got := listening.Await(ctx, &b, runR, pathA, listening.NewSiblings(2), func(listening.Handed) {}, expiredOf, paused)
	if got != paused || b.HandOff(listening.Handed{Approval: store.Approval{RunID: runR, Path: pathA}}) {
		t.Fatalf("got %q, or the child still listens", got)
	}
}
