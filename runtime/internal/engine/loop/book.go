package loop

import (
	"context"
	"encoding/json"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
)

// ResumeFrom reads a loop's checkpoint back, with how many items it counts: nil and zero for a loop that has none.
func ResumeFrom(ctx context.Context, book checkpoints.Book, run, path string) (*Resume, int, error) {
	cp, ok, err := book.Checkpoint(ctx, run, path)
	if err != nil || !ok {
		return nil, 0, err
	}
	items, err := book.Items(ctx, run, path)
	if err != nil {
		return nil, 0, err
	}
	resume := &Resume{Bookmark: cp.Bookmark, Results: make([]Result, len(items))}
	if len(cp.Carried) > 0 {
		_ = json.Unmarshal(cp.Carried, &resume.Carried)
	}
	for i, item := range items {
		resume.Results[i].Key = item.Key
		_ = json.Unmarshal(item.Doc, &resume.Results[i].Value)
	}
	return resume, cp.Count, nil
}

// Entry is a checkpoint and its batch of item results as the book keeps them.
func (s Saved) Entry(run, path string) (checkpoints.Checkpoint, []checkpoints.Item) {
	cp := checkpoints.Checkpoint{
		Run: run, Loop: path, Bookmark: s.Bookmark, Count: s.Count, Status: checkpoints.Running,
	}
	if s.Finished {
		cp.Status = checkpoints.Finished
	}
	if s.Carried != nil {
		cp.Carried, _ = json.Marshal(s.Carried)
	}
	items := make([]checkpoints.Item, len(s.Results))
	for i, result := range s.Results {
		items[i].Key = result.Key
		items[i].Doc, _ = json.Marshal(result.Value)
	}
	return cp, items
}

// Counted tells of the items a checkpoint kept, and then of each item that finished.
func (h *Host) Counted(started func(finished int), finished func()) {
	kept := 0
	if h.Resume != nil {
		kept = len(h.Resume.Results)
	}
	started(kept)
	run := h.RunItem
	h.RunItem = func(ctx context.Context, prefix string, item *scope.Scope) bool {
		done := run(ctx, prefix, item)
		if done {
			finished()
		}
		return done
	}
}
