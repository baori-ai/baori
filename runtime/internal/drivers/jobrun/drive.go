package jobrun

import (
	"context"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/split"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/held"
)

// DueCadence is the due job's cadence: each minute, in UTC.
const DueCadence = "* * * * *"

// DueJob describes the repeating due job of a deployment: guard wake --due each minute on the agent image, so the
// held wakes are fired about a minute after they are due.
func DueJob(name, image string, timeout time.Duration) Job {
	return Job{
		Kind: KindDue, Name: name, Image: image, Args: held.DueArgs(),
		Timeout: timeout, Cadence: DueCadence,
	}
}

// Between is split rule 3 for this execution: the run splits before a step when less than split.LowTime is left
// before the job's timeout, and never in an execution with no timeout.
func (e Execution) Between(now time.Time) split.Verdict {
	return split.Between(e.End(), now)
}

// Continue is the OnStop of a run: it saves the run, then arms one continue wake at now, so the next execution
// resumes the run from its record.
func Continue(save func(ctx context.Context, runID string) error, armer wakes.Scheduler, now func() time.Time) OnStop {
	return func(ctx context.Context, runID string) error {
		if err := save(ctx, runID); err != nil {
			return fmt.Errorf("saving the run %s at the stop signal: %w", runID, err)
		}
		if err := armer.Once(ctx, wakes.ForContinue(runID, now())); err != nil {
			return fmt.Errorf("arming the continue wake of the run %s at the stop signal: %w", runID, err)
		}
		return nil
	}
}

// Drive runs one run's work in this execution. When the stop signal comes first, the work's context is cancelled,
// Drive waits for the work to return so nothing writes beside the save, and then runs onStop once; a second signal
// changes nothing. With no stop signal Drive gives the work's own answer.
func (e Execution) Drive(ctx context.Context, runID string, work func(ctx context.Context) error, onStop OnStop) error {
	inner, cancel := context.WithCancel(ctx)
	defer cancel()
	done, finished := make(chan error, 1), make(chan struct{})
	go func() {
		done <- work(inner)
		close(finished)
	}()
	select {
	case err := <-done:
		return err
	case <-e.Stop:
		cancel()
		<-finished
		return onStop(ctx, runID)
	}
}
