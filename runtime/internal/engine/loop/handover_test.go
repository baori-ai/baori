package loop_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
)

// handing runs a loop of n items whose batches hand over once asked to, and gives the outcome and what was written.
func handing(t *testing.T, n int, after int, fails bool) (loop.Outcome, []loop.Saved) {
	t.Helper()
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	var saved []loop.Saved
	pages := 0
	b := (&loop.Batches{
		Every: time.Hour, Cap: loop.BatchCap, Now: func() time.Time { return now },
		Write: func(s loop.Saved) error {
			if fails {
				return errors.New("down")
			}
			saved = append(saved, s)
			return nil
		},
		HandOver: func(time.Duration) bool { pages++; return pages > after },
	}).Begin()
	values := make([]any, n)
	for i := range values {
		values[i] = float64(i)
	}
	items, err := loop.NewList(values, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	out := loop.Run(context.Background(), loop.Loop{
		Items: items, InOrder: true, Page: b.Page,
		Body: func(_ context.Context, item loop.Item, _ any) (any, bool) { return item.Value, true },
	})
	return out, saved
}

func TestAC7AHandOverWritesTheBatchAndStopsTheLoopAtItsBookmark(t *testing.T) {
	out, saved := handing(t, 350, 1, false)
	if !out.HandedOver || out.Finished || out.Bookmark != "200" || len(out.Results) != 200 {
		t.Fatalf("the loop ended as handed over %v, finished %v, at %s with %d results",
			out.HandedOver, out.Finished, out.Bookmark, len(out.Results))
	}
	if len(saved) != 1 || saved[0].Count != 200 || saved[0].Bookmark != "200" || saved[0].Finished {
		t.Errorf("the hand-over wrote %+v", saved)
	}
}

func TestAC7ALastPageNeverHandsOverAndAFailedWriteKeepsGoing(t *testing.T) {
	if out, _ := handing(t, 100, 0, false); out.HandedOver || !out.Finished {
		t.Errorf("a loop asked to hand over on its last page ended as %+v", out)
	}
	if out, saved := handing(t, 250, 0, true); out.HandedOver || !out.Finished || len(saved) != 0 {
		t.Errorf("a hand-over whose write failed ended as %+v", out)
	}
}
