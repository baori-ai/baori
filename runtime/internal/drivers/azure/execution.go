package azure

import (
	"context"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
)

// Stopper runs one step of a run inside a job execution and answers the stop signal Azure sends before it ends the
// execution. Production wires Execution.Stop to SIGTERM; a test injects its own channel.
type Stopper struct {
	Execution jobrun.Execution
	OnStop    jobrun.OnStop
	Run       string
}

// Step runs the step. When the stop signal arrives mid-step the step's context is cancelled, the step is given time to
// return and save its result, and OnStop then arms exactly one continue wake, however many signals follow, since the
// signal is read once. A step that ends first never arms a wake, and a cancelled parent context arms none either.
func (s Stopper) Step(ctx context.Context, step func(ctx context.Context) error) error {
	stepCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- step(stepCtx) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return <-done
	case <-s.Execution.Stop:
	}
	cancel()
	err := <-done
	if errors.Is(err, context.Canceled) {
		err = nil
	}
	return errors.Join(err, s.OnStop(ctx, s.Run))
}
