package listening_test

import (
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
