package main

import (
	"cmp"
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// outcomeContinued is the outcome of a wake whose job execution got the stop signal: the run is left for the next
// execution, which one continue wake starts.
const outcomeContinued = "continued"

// dueRun is the name the continue wake of a guard wake --due is armed after, as a due tick is of no one run.
const dueRun = "due"

// jobStop is the stop signal of a guard wake in a job execution on Azure Container Apps or Google Cloud Run, where
// the cloud sends SIGTERM before it ends the execution; nil anywhere else, where no execution is ended under a run.
func jobStop(env func(string) string) (<-chan os.Signal, func()) {
	if !heldTarget(env) {
		return nil, func() {}
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM)
	return stop, func() { signal.Stop(stop) }
}

// inExecution handles one wake inside a job execution (chief ruling OQ-O (c)). The execution's end is its job's
// timeout, given as --time-left, and the stop signal ends the work: the wake's run is saved with this process's lease
// let go, and exactly one continue wake is armed for when any lease this process renewed has lapsed, so the next
// execution resumes the run from its record. It says whether the stop signal came; with no stop signal wired, or no
// scheduler to arm a wake into, it runs the work as guard wake always did.
func inExecution(
	ctx context.Context, s serving, wake wakes.Wake, work func(ctx context.Context) (string, error),
) (string, bool, error) {
	if s.stop == nil || s.wakes == nil {
		outcome, err := work(ctx)
		return outcome, false, err
	}
	execution := jobrun.Execution{Started: nowOf(s)(), Timeout: s.options.timeLeft, Stop: s.stop}
	var outcome string
	stopped := false
	continued := jobrun.Continue(freeLease(s), s.wakes, func() time.Time { return nowOf(s)().Add(runlock.Term) })
	err := execution.Drive(ctx, runOfWake(wake), func(ctx context.Context) error {
		var err error
		outcome, err = work(ctx)
		return err
	}, func(ctx context.Context, runID string) error {
		stopped = true
		s.logger.Warn("the stop signal came, so the run is left for the next execution", slog.String("runId", runID),
			slog.String("wake", wake.Name), slog.String("outcome", outcomeContinued))
		return continued(ctx, runID)
	})
	if stopped {
		return outcomeContinued, true, err
	}
	return outcome, false, err
}

// freeLease saves the runs this execution drives for the next one: every running run's lease this process holds is
// let go, the wake's own run first, so the next execution need not wait for them to lapse. A lease another process
// holds is never freed, as only its holder may free it.
func freeLease(s serving) func(ctx context.Context, runID string) error {
	return func(_ context.Context, runID string) error {
		if s.kept == nil || s.holder == "" {
			return nil
		}
		runs, err := s.kept.Runs("")
		if err != nil {
			return err
		}
		ids := []string{runID}
		for _, run := range runs {
			if run.Status == store.RunRunning {
				ids = append(ids, run.ID)
			}
		}
		for _, id := range ids {
			if _, err := s.kept.FreeLease(store.LeaseRun, id, s.holder); err != nil {
				return err
			}
		}
		return nil
	}
}

// runOfWake is the run a wake is of, read from its name or its step; a wake of no one run gives its own name, and a
// due tick the due name, which the continue wake is armed after.
func runOfWake(wake wakes.Wake) string {
	if keyed, ok := wakes.BranchOf(wake.Name); ok {
		return keyed.Run
	}
	if keyed, ok := wakes.WaitDeadlineOf(wake.Name); ok {
		return keyed.Run
	}
	if run, _, ok := wakes.DeliveryOf(wake.Name); ok {
		return run
	}
	if wake.Step != nil {
		return wake.Step.Run
	}
	return cmp.Or(wake.Name, dueRun)
}

// waitOrStop waits until no run is being driven, or the work's context ends at the stop signal, when the drives are
// left to the next execution.
func waitOrStop(ctx context.Context, e *engine.Engine) {
	idle := make(chan struct{})
	go func() {
		e.Wait()
		close(idle)
	}()
	select {
	case <-idle:
	case <-ctx.Done():
	}
}

// holderOf names this process's run leases: the one serving names, else a fresh one.
func holderOf(s serving) string {
	if s.holder != "" {
		return s.holder
	}
	return "guard_" + freshSecret()[:16]
}
