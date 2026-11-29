package jobrun_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/engine/split"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// stopSignals is how many stop signals a test sends before the drive reads one, as a cloud may send SIGTERM twice,
// so every send finds room and no sender is left blocked when the test ends.
const stopSignals = 2

func noon() time.Time { return time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC) }

type armed struct {
	once []wakes.Wake
	err  error
}

func (a *armed) Once(_ context.Context, wake wakes.Wake) error {
	a.once = append(a.once, wake)
	return a.err
}

func (a *armed) Repeat(context.Context, wakes.Wake, entries.Schedule) error { return nil }

func (a *armed) Cancel(context.Context, wakes.Wake) error { return nil }

func TestTheDueJobRunsGuardWakeDueEachMinute(t *testing.T) {
	job := jobrun.DueJob("baori-due", "registry.test/agent@sha256:fake", 5*time.Minute)
	if job.Kind != jobrun.KindDue || !slices.Equal(job.Args, []string{verbWake, "--due"}) || job.Cadence != "* * * * *" {
		t.Fatalf("the due job is %+v", job)
	}
}

func TestAnExecutionSplitsBeforeAStepOnlyWhenLessThanLowTimeIsLeft(t *testing.T) {
	execution := jobrun.Execution{Started: noon(), Timeout: 10 * time.Minute}
	if execution.Between(noon().Add(time.Minute)).Split {
		t.Fatal("an execution with nine minutes left split")
	}
	low := noon().Add(10*time.Minute - split.LowTime + time.Second)
	if got := execution.Between(low); got.Reason != split.ReasonTimeLow {
		t.Fatalf("an execution with under a minute left gave %+v", got)
	}
	if (jobrun.Execution{Started: noon()}).Between(noon().Add(time.Hour)).Split {
		t.Fatal("an execution with no timeout split")
	}
}

func TestAStopSignalSavesTheRunAndArmsExactlyOneContinueWake(t *testing.T) {
	stop := make(chan os.Signal, stopSignals)
	stop <- syscall.SIGTERM
	stop <- syscall.SIGTERM
	saved, armer := []string{}, &armed{}
	save := func(_ context.Context, runID string) error {
		saved = append(saved, runID)
		return nil
	}
	cancelled := false
	work := func(ctx context.Context) error {
		<-ctx.Done()
		cancelled = true
		return ctx.Err()
	}
	execution := jobrun.Execution{Started: noon(), Timeout: time.Hour, Stop: stop}
	onStop := jobrun.Continue(save, armer, noon)
	err := execution.Drive(context.Background(), "run1", work, onStop)
	if err != nil || !cancelled {
		t.Fatalf("the stop gave %v, work cancelled %v", err, cancelled)
	}
	if len(saved) != 1 || len(armer.once) != 1 || armer.once[0] != wakes.ForContinue("run1", noon()) {
		t.Fatalf("the stop saved %v and armed %+v, want one save and one continue wake", saved, armer.once)
	}
}

func TestWorkThatEndsBeforeAnyStopGivesItsOwnAnswer(t *testing.T) {
	ended := errors.New("the step failed")
	called := false
	onStop := func(context.Context, string) error {
		called = true
		return nil
	}
	err := jobrun.Execution{}.Drive(context.Background(), "run1", func(context.Context) error { return ended }, onStop)
	if !errors.Is(err, ended) || called {
		t.Fatalf("the work gave %v and the stop ran %v", err, called)
	}
}

func TestASaveThatFailsArmsNoContinueWake(t *testing.T) {
	armer := &armed{}
	save := func(context.Context, string) error { return errors.New("the store is down") }
	err := jobrun.Continue(save, armer, time.Now)(context.Background(), "run1")
	if err == nil || !strings.Contains(err.Error(), "saving the run run1") || len(armer.once) != 0 {
		t.Fatalf("a failed save gave %v and armed %d wakes", err, len(armer.once))
	}
}

func TestAContinueWakeThatIsNotArmedIsReported(t *testing.T) {
	armer := &armed{err: errors.New("refused")}
	save := func(context.Context, string) error { return nil }
	err := jobrun.Continue(save, armer, time.Now)(context.Background(), "run1")
	if err == nil || !strings.Contains(err.Error(), "arming the continue wake of the run run1") {
		t.Fatalf("a refused arm gave %v", err)
	}
}
