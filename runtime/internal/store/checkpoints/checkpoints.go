// Package checkpoints is the checkpoint seam of section 7, B14: where a long loop got to, kept apart from store.Store as
// the front desk is. A checkpoint holds the loop's bookmark, its carried value, how many items it has done and its
// status, and is written with a batch of item results in one transaction, never per item, so a run that stops on a
// crash goes on from the last checkpoint with its results so far. On one server the book is two tables of the same
// store (schema version 12); on --store memory it lives in this process.
package checkpoints

import (
	"context"
	"encoding/json"
	"errors"
)

// The statuses a checkpoint has.
const (
	// Running is a loop that has more items to go.
	Running = "running"
	// Finished is a loop that went through its whole list.
	Finished = "finished"
)

// ErrUnreachable marks a book that could not be read or written; nothing of the call is kept.
var ErrUnreachable = errors.New("the checkpoint book could not be reached")

// Checkpoint is where one loop of one run got to.
type Checkpoint struct {
	Run  string `json:"run"`
	Loop string `json:"loop"`
	// Bookmark is where reading the loop's source goes on from.
	Bookmark string `json:"bookmark,omitempty"`
	// Carried is a reduce's carried value after the last item done, as JSON; empty for a for each.
	Carried json.RawMessage `json:"carried,omitempty"`
	// Count is how many items the loop has done.
	Count  int    `json:"count"`
	Status string `json:"status"`
}

// Item is the result of one item of a loop under its key, as JSON.
type Item struct {
	Key string          `json:"key"`
	Doc json.RawMessage `json:"doc"`
}

// Book keeps the checkpoints of the loops of runs.
type Book interface {
	// Save writes the checkpoint and the batch of item results in one transaction: both or neither. A result under a
	// key the loop already holds replaces it in its place, so a batch that runs again after a crash leaves one result
	// per item.
	Save(ctx context.Context, cp Checkpoint, items []Item) error
	// Checkpoint reads a loop's last checkpoint; false when it has none.
	Checkpoint(ctx context.Context, run, loop string) (Checkpoint, bool, error)
	// Items reads a loop's item results in the order they were first saved.
	Items(ctx context.Context, run, loop string) ([]Item, error)
	// Forget removes every checkpoint and item result of a run.
	Forget(ctx context.Context, run string) error
}
