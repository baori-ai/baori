package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
)

// heldStep is an inner step result of a loop held for the loop's next checkpoint.
type heldStep struct {
	path string
	res  store.StepResult
}

// checkpointed wires a loop to the checkpoint book: it reads where a checkpoint left the loop, holds the done results
// of the loop's inner steps, and writes them with the bookmark in batches. With no book the loop runs as before, every
// inner result saved as it comes. The returned release writes whatever is still held once the loop has ended, and
// says whether the loop handed its run over to the next invocation at a checkpoint.
func (r *runner) checkpointed(ctx context.Context, a at, host *loop.Host) (release func() (handedOver bool)) {
	book := r.e.options.Checkpoints
	if book == nil {
		return func() bool { return false }
	}
	resume, count, err := r.resumeLoop(ctx, book, a.path)
	if err != nil {
		r.fail(err)
	}
	r.mu.Lock()
	if r.holds == nil {
		r.holds = map[string][]heldStep{}
	}
	r.holds[a.path] = []heldStep{}
	r.mu.Unlock()
	batches := (&loop.Batches{
		Every: r.slices().CheckpointEvery(), Cap: loop.BatchCap, Now: r.e.options.Clock.Now, Count: count,
		Write:    func(saved loop.Saved) error { return r.writeCheckpoint(ctx, a, book, saved) },
		HandOver: r.handsOverSince,
	}).Begin()
	handedOver := false
	host.Resume, host.Page = resume, batches.Page
	host.Ended = func(out loop.Outcome) {
		handedOver = out.HandedOver
		if err := batches.End(out); err != nil {
			r.fail(err)
		}
	}
	return func() bool {
		for _, held := range r.takeHeld(a.path, true) {
			r.saveNow(held.path, held.res)
		}
		return handedOver
	}
}

// handsOverSince asks the slice policy at a loop's page end, given how long ago its last checkpoint was written,
// whether this invocation hands the run over to the next.
func (r *runner) handsOverSince(sinceCheckpoint time.Duration) bool {
	return r.slices().ShouldHandOver(r.times(sinceCheckpoint))
}

// resumeLoop reads a loop's checkpoint back: nil and zero for a loop that has none.
func (r *runner) resumeLoop(ctx context.Context, book checkpoints.Book, path string) (*loop.Resume, int, error) {
	cp, ok, err := book.Checkpoint(ctx, r.run.ID, path)
	if err != nil || !ok {
		return nil, 0, err
	}
	items, err := book.Items(ctx, r.run.ID, path)
	if err != nil {
		return nil, 0, err
	}
	resume := &loop.Resume{Bookmark: cp.Bookmark, Results: make([]loop.Result, len(items))}
	if len(cp.Carried) > 0 {
		_ = json.Unmarshal(cp.Carried, &resume.Carried)
	}
	for i, item := range items {
		resume.Results[i].Key = item.Key
		_ = json.Unmarshal(item.Doc, &resume.Results[i].Value)
	}
	return resume, cp.Count, nil
}

// writeCheckpoint saves the inner results held so far, then the checkpoint with its batch of item results, so a
// checkpoint never points past a result that is not kept, and records loop.checkpoint with counts only.
func (r *runner) writeCheckpoint(ctx context.Context, a at, book checkpoints.Book, saved loop.Saved) error {
	for _, held := range r.takeHeld(a.path, false) {
		r.saveNow(held.path, held.res)
	}
	cp := checkpoints.Checkpoint{
		Run: r.run.ID, Loop: a.path, Bookmark: saved.Bookmark, Count: saved.Count,
		Status: checkpoints.Running,
	}
	if saved.Finished {
		cp.Status = checkpoints.Finished
	}
	if saved.Carried != nil {
		cp.Carried, _ = json.Marshal(saved.Carried)
	}
	items := make([]checkpoints.Item, len(saved.Results))
	for i, result := range saved.Results {
		items[i].Key = result.Key
		items[i].Doc, _ = json.Marshal(result.Value)
	}
	if err := book.Save(ctx, cp, items); err != nil {
		return fmt.Errorf("writing the checkpoint of loop %s: %w", a.path, err)
	}
	r.custom(a, events.NameLoopCheckpoint, map[string]any{
		"step": ref(a), "count": saved.Count, "items": len(saved.Results), "status": cp.Status,
	})
	r.indexMoved()
	return nil
}

// holding holds a done result of a loop's inner step for its checkpoint, by the innermost loop that holds; false when
// no loop holds the path, or the result is not done, so it is saved now. The caller holds r.mu.
func (r *runner) holding(path string, res store.StepResult) bool {
	if res.Status != events.StatusDone {
		return false
	}
	at := ""
	for loopPath := range r.holds {
		if strings.HasPrefix(path, loopPath+"/") && len(loopPath) > len(at) {
			at = loopPath
		}
	}
	if at == "" {
		return false
	}
	r.holds[at] = append(r.holds[at], heldStep{path: path, res: res})
	return true
}

// takeHeld gives the results a loop holds and empties its hold; ending also stops the loop holding.
func (r *runner) takeHeld(path string, ending bool) []heldStep {
	r.mu.Lock()
	defer r.mu.Unlock()
	held := r.holds[path]
	r.holds[path] = []heldStep{}
	if ending {
		delete(r.holds, path)
	}
	return held
}
