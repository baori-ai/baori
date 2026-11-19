package syncs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
)

// applyRun applies a planned sync as its run's documents loop, one item per document, and writes the loop's
// checkpoints in batches to the book under the run, never per document, so a guard that dies part way goes on from the
// last one when it starts again. With no book or no run it keeps none.
func (s *Service) applyRun(
	ctx context.Context, run store.Run, planned knowledge.Planned, embed knowledge.Embedder, from *loop.Resume, count int,
) (knowledge.Applied, error) {
	if s.Book == nil || run.ID == "" {
		return planned.ApplyFrom(ctx, embed, knowledge.Progress{Resume: from})
	}
	batches := (&loop.Batches{
		Every: slice.DefaultCheckpointEvery, Cap: loop.BatchCap, Now: s.now, Count: count,
		Write: func(saved loop.Saved) error { return s.checkpoint(ctx, run.ID, saved) },
	}).Begin()
	var ended error
	applied, err := planned.ApplyFrom(ctx, embed, knowledge.Progress{
		Resume: from, Page: batches.Page, Ended: func(out loop.Outcome) { ended = batches.End(out) },
	})
	return applied, errors.Join(err, ended)
}

// checkpoint keeps where the documents loop got to and the batch of item results, counts and names only, in one write.
func (s *Service) checkpoint(ctx context.Context, runID string, saved loop.Saved) error {
	cp := checkpoints.Checkpoint{
		Run: runID, Loop: DocumentsStep, Bookmark: saved.Bookmark, Count: saved.Count, Status: checkpoints.Running,
	}
	if saved.Finished {
		cp.Status = checkpoints.Finished
	}
	items := make([]checkpoints.Item, len(saved.Results))
	for i, result := range saved.Results {
		items[i].Key = result.Key
		items[i].Doc, _ = json.Marshal(result.Value)
	}
	if err := s.Book.Save(ctx, cp, items); err != nil {
		return fmt.Errorf("writing the checkpoint of sync run %s: %w", runID, err)
	}
	return nil
}

// resumeFrom reads a sync run's checkpoint back: nil and zero for a run that kept none.
func (s *Service) resumeFrom(ctx context.Context, runID string) (*loop.Resume, int, error) {
	if s.Book == nil {
		return nil, 0, nil
	}
	cp, ok, err := s.Book.Checkpoint(ctx, runID, DocumentsStep)
	if err != nil || !ok {
		return nil, 0, err
	}
	items, err := s.Book.Items(ctx, runID, DocumentsStep)
	if err != nil {
		return nil, 0, err
	}
	from := &loop.Resume{Bookmark: cp.Bookmark, Results: make([]loop.Result, len(items))}
	for i, item := range items {
		from.Results[i] = loop.Result{Key: item.Key, Value: knowledge.DoneOf(item.Doc)}
	}
	return from, cp.Count, nil
}

// Owns resumes a sync run a guard process left running and says whether the run was one; the engine leaves a sync run
// to it. It is the engine's hand-off for runs of agent knowledge:<set>.
func (s *Service) Owns(ctx context.Context, run store.Run) bool {
	if s.Runs == nil || !strings.HasPrefix(run.Agent, AgentPrefix) || run.Mode != modeSync {
		return false
	}
	_, _ = s.Resume(ctx, run)
	return true
}

// Resume goes on with a sync run a guard process left running, from its last checkpoint: the pages after its bookmark
// are read again, and a document written after that checkpoint is found unchanged, so none is written twice. A resumed
// sync embeds nothing, as the yes before money is spent was given to the process that died: its documents are kept
// for search by words and wait for the next sync, as a declined go-ahead leaves them. A sync it cannot resume ends its
// run failed with the sentence.
func (s *Service) Resume(ctx context.Context, run store.Run) (Applied, error) {
	name := nameOf(run.Agent)
	set, err := s.lock(name)
	if err != nil {
		s.end(run, knowledge.Applied{}, err)
		return Applied{Run: run.ID}, err
	}
	defer s.unlock(name)
	s.track(name, run.ID)
	planned := knowledge.Resumed(s.Driver, set, s.sourcesOf(set), s.pricingOf(set))
	var applied knowledge.Applied
	from, count, err := s.resumeFrom(ctx, run.ID)
	if err == nil {
		applied, err = s.applyRun(ctx, run, planned, nil, from, count)
	}
	event := planned.Event(applied)
	event["trigger"] = "resume"
	s.audit(ctx, event)
	s.end(run, applied, err)
	return Applied{Run: run.ID, Report: planned.Report, Applied: applied}, err
}
