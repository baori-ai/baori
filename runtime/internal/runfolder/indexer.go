package runfolder

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/runfolder/index"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Runs reads a run's record and its step results from the run database.
type Runs interface {
	LoadRun(runID string) (store.Run, []store.StepResult, error)
}

// Indexer writes a run's INDEX.md, and its step indexes, from the run database only, so the index never says more than
// the record does: a record that was erased gives an index with nothing of what was erased.
type Indexer struct {
	Folder Folder
	Runs   Runs
}

// Moved regenerates the indexes of the run after one of its steps ended or a loop wrote its checkpoint.
func (x Indexer) Moved(ctx context.Context, runID string) error {
	run, steps, err := x.Runs.LoadRun(runID)
	if err != nil {
		return fmt.Errorf("reading run %s for its index: %w", runID, err)
	}
	header, items := describe(run, steps)
	for name, data := range index.Build(header, items) {
		if err := x.Folder.Put(ctx, runID, name, data); err != nil {
			return err
		}
	}
	return nil
}

func describe(run store.Run, steps []store.StepResult) (index.Header, []index.Item) {
	header := index.Header{Goal: "Run " + run.ID + " of " + run.Agent}
	items := make([]index.Item, 0, len(steps))
	done := 0
	for _, step := range steps {
		output, _ := json.Marshal(step.Output)
		if step.Output == nil {
			output = nil
		}
		top, _, _ := strings.Cut(step.Path, ".")
		top, _, _ = strings.Cut(top, "/")
		items = append(items, index.Item{
			What: step.Path, Step: top, Status: step.Status, Size: int64(len(output)), Summary: step.Error,
		})
		switch step.Status {
		case "done":
			done++
		case "parked", "waiting":
			header.Open = append(header.Open, step.Path+" "+step.Status)
		}
	}
	header.Stands = fmt.Sprintf("%s, %d of %d steps recorded done", run.Status, done, len(steps))
	return header, items
}
