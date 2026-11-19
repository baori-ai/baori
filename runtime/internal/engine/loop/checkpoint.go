package loop

import "time"

// BatchCap is the most item results one checkpoint holds (ruling Q-B14-a): a checkpoint is written once a page ends
// with this many held, or the policy's interval passed, whichever comes first.
const BatchCap = 500

// Saved is one checkpoint: the bookmark after the last page whose results it holds, those results, the carried value
// after them, how many items the loop has done in all, and whether the loop went through its whole list.
type Saved struct {
	Bookmark string
	Results  []Result
	Carried  any
	Count    int
	Finished bool
}

// Batches writes a loop's checkpoints in small batches, never per item: at the end of a page once Cap results are
// held or Every has passed since the last write, and once more at the loop's end. A crash loses at most the batch
// held, which runs again; an outside action in it is kept once by its action id.
type Batches struct {
	Every time.Duration
	Cap   int
	Now   func() time.Time
	// Write keeps one checkpoint; an error stops nothing, and the batch is held for the next write.
	Write func(Saved) error
	// Count is how many items the loop had done before this drive, as its checkpoint said.
	Count int
	// HandOver says, at the end of a page, given how long ago the last checkpoint was written, whether the run goes on
	// in the next invocation: the batch is written at once and the loop stops there. Nil never hands over.
	HandOver func(sinceCheckpoint time.Duration) bool

	last     time.Time
	held     []Result
	bookmark string
	carried  any
}

// Begin starts the interval at the loop's start.
func (b *Batches) Begin() *Batches {
	b.last = b.Now()
	return b
}

// Page is the loop's Page callback: it holds the page's results and writes them when the batch is due. When the run
// hands over it writes them at once and gives false, so the loop stops at this bookmark; a write that fails there
// keeps the loop going, as handing over with nothing kept would run the batch again.
func (b *Batches) Page(bookmark string, results []Result, carried any) bool {
	b.held = append(b.held, results...)
	b.bookmark, b.carried = bookmark, carried
	since := b.Now().Sub(b.last)
	if b.HandOver != nil && b.HandOver(since) {
		return b.write(false) != nil
	}
	if len(b.held) >= max(b.Cap, 1) || since >= b.Every {
		_ = b.write(false)
	}
	return true
}

// End writes what the loop still holds, with its status: finished only when the loop went through its whole list.
// A loop that finished writes even with nothing held, so its checkpoint says so.
func (b *Batches) End(out Outcome) error {
	if len(b.held) == 0 && !out.Finished {
		return nil
	}
	if out.Finished {
		b.bookmark, b.carried = out.Bookmark, out.Carried
	}
	return b.write(out.Finished)
}

func (b *Batches) write(finished bool) error {
	saved := Saved{
		Bookmark: b.bookmark, Results: b.held, Carried: b.carried, Count: b.Count + len(b.held), Finished: finished,
	}
	if err := b.Write(saved); err != nil {
		return err
	}
	b.Count, b.held, b.last = saved.Count, nil, b.Now()
	return nil
}
