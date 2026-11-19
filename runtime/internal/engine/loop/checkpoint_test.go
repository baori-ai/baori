package loop_test

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
)

// written runs a for each of n items, each taking step on a fake clock, and gives the count of every checkpoint.
func written(t *testing.T, n int, step time.Duration) []loop.Saved {
	t.Helper()
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	var saved []loop.Saved
	b := &loop.Batches{
		Every: time.Minute, Cap: loop.BatchCap, Now: func() time.Time { return now },
		Write: func(s loop.Saved) error { saved = append(saved, s); return nil },
	}
	b.Begin()
	values := make([]any, n)
	for i := range values {
		values[i] = float64(i)
	}
	items, err := loop.NewList(values, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	out := loop.Run(context.Background(), loop.Loop{
		Items: items, Lanes: 1, Page: b.Page,
		Body: func(_ context.Context, item loop.Item, _ any) (any, bool) {
			now = now.Add(step)
			return item.Value, true
		},
	})
	if err := b.End(out); err != nil {
		t.Fatal(err)
	}
	return saved
}

func counts(saved []loop.Saved) []int {
	found := make([]int, len(saved))
	for i, s := range saved {
		found[i] = s.Count
	}
	return found
}

func TestAC32AC2ChecksAreWrittenPerBatchOfFiveHundredAndAtTheEnd(t *testing.T) {
	for n, want := range map[int]string{
		0: "[0]", 500: "[500 500]", 501: "[500 501]", 1200: "[500 1000 1200]",
	} {
		saved := written(t, n, time.Millisecond)
		if got := strconvInts(counts(saved)); got != want {
			t.Errorf("%d items wrote checkpoints at %s, want %s", n, got, want)
		}
		if last := saved[len(saved)-1]; !last.Finished || last.Bookmark != strconv.Itoa(n) {
			t.Errorf("%d items ended with %+v", n, last)
		}
		if n > 0 && len(saved) >= n {
			t.Errorf("%d items wrote %d checkpoints", n, len(saved))
		}
	}
}

func TestAC32SlowItemsWriteACheckpointAfterSixtySecondsBeforeFiveHundred(t *testing.T) {
	saved := written(t, 450, time.Second)
	if got := strconvInts(counts(saved)); got != "[100 200 300 400 450]" {
		t.Errorf("slow items wrote checkpoints at %s", got)
	}
}

func TestAFailedWriteKeepsTheBatchForTheNext(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	fails := true
	var saved []loop.Saved
	b := &loop.Batches{
		Every: time.Minute, Cap: 2, Now: func() time.Time { return now }, Count: 10,
		Write: func(s loop.Saved) error {
			if fails {
				return errors.New("down")
			}
			saved = append(saved, s)
			return nil
		},
	}
	b.Page("2", []loop.Result{{Key: "a"}, {Key: "b"}}, nil)
	fails = false
	if err := b.End(loop.Outcome{}); err != nil || len(saved) != 1 || saved[0].Count != 12 || saved[0].Finished {
		t.Errorf("the held batch was written as %+v (%v)", saved, err)
	}
	if err := b.End(loop.Outcome{}); err != nil || len(saved) != 1 {
		t.Errorf("a stopped loop with nothing held wrote again: %+v", saved)
	}
}

func strconvInts(values []int) string {
	text := "["
	for i, v := range values {
		if i > 0 {
			text += " "
		}
		text += strconv.Itoa(v)
	}
	return text + "]"
}
