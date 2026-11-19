package runfolder

import (
	"context"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/runfolder/index"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
)

// Runs reads a run's record and its step results from the run database.
type Runs interface {
	LoadRun(runID string) (store.Run, []store.StepResult, error)
}

// Indexer keeps a run's folder from the run database only: its working files and its INDEX.md, with its step indexes,
// so the folder never says more than the record does. A record that was erased gives a folder with nothing of what
// was erased: a working file the record no longer gives is removed.
type Indexer struct {
	Folder Folder
	Runs   Runs
	// Sealer seals the working files as run inputs are sealed; nil writes them in clear, as a store with no key does.
	Sealer Sealer
	// Secrets gives every value the secrets reader read; each is withheld from every file written. Nil withholds none.
	Secrets func() []string
	// EraseRun erases a run's record, for an erasure that waited for the run to end (Pending). Nil finishes none.
	EraseRun func(runID string) error
	// Loops is the checkpoint book an erasure that waited forgets the run's loop checkpoints in. Nil keeps none.
	Loops checkpoints.Book
}

func (x Indexer) folder() Folder {
	return Withholding{Folder: x.Folder, Secrets: x.Secrets}
}

// Moved rewrites the run's working files and regenerates its indexes after one of its steps ended, a loop wrote its
// checkpoint or the run's status changed, then removes every file the record no longer gives, NOTES.md kept. A
// folder the retention sweep emptied (Swept) gets its indexes only, never its working files again.
func (x Indexer) Moved(ctx context.Context, runID string) error {
	run, steps, err := x.Runs.LoadRun(runID)
	if err != nil {
		return fmt.Errorf("reading run %s for its index: %w", runID, err)
	}
	if finished, err := x.finishPending(ctx, run); finished || err != nil {
		return err
	}
	files, at, err := x.keptFiles(ctx, runID, steps)
	if err != nil {
		return err
	}
	folder := x.folder()
	_, err = folder.Get(ctx, runID, Notes)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	header, items := describe(run, steps, at)
	header.Notes = err == nil
	for name, data := range index.Build(header, items) {
		files[name] = data
	}
	for name, data := range files {
		if err := folder.Put(ctx, runID, name, data); err != nil {
			return err
		}
	}
	return prune(ctx, folder, runID, files)
}

// keptFiles gives the working files Moved writes: the record's, or none once the retention sweep removed them.
func (x Indexer) keptFiles(
	ctx context.Context, runID string, steps []store.StepResult,
) (map[string][]byte, map[string]string, error) {
	_, err := x.Folder.Get(ctx, runID, Swept)
	switch {
	case err == nil:
		return map[string][]byte{}, map[string]string{}, nil
	case !errors.Is(err, ErrNotFound):
		return nil, nil, err
	}
	return x.working(runID, steps)
}

// prune removes every file of the run's folder that is not among files, except the files the guard never writes over
// from the record: NOTES.md, the pending erasure and the sweep's mark.
func prune(ctx context.Context, folder Folder, runID string, files map[string][]byte) error {
	held, err := folder.List(ctx, runID)
	if err != nil {
		return err
	}
	for _, name := range held {
		if _, kept := files[name]; !kept && name != Notes && name != Pending && name != Swept {
			if err := folder.Remove(ctx, runID, name); err != nil {
				return err
			}
		}
	}
	return nil
}

// KeepNotes writes the agent's own NOTES.md in its run's folder, every secret withheld, and links it from the index.
func (x Indexer) KeepNotes(ctx context.Context, runID, text string) error {
	if err := x.folder().Put(ctx, runID, Notes, []byte(text)); err != nil {
		return err
	}
	return x.Moved(ctx, runID)
}

func describe(run store.Run, steps []store.StepResult, at map[string]string) (index.Header, []index.Item) {
	header := index.Header{Goal: "Run " + run.ID + " of " + run.Agent}
	items := make([]index.Item, 0, len(steps))
	done := 0
	for _, step := range steps {
		items = append(items, index.Item{
			What: step.Path, Step: topOf(step.Path), Status: step.Status, Size: outputSize(step), Summary: step.Error,
			Path: at[step.Path],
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
