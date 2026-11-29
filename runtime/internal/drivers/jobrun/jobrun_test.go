package jobrun_test

import (
	"context"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

type recordedJobs struct {
	ensured []jobrun.Job
	invoked []wakes.Wake
}

func (r *recordedJobs) Ensure(_ context.Context, job jobrun.Job) error {
	r.ensured = append(r.ensured, job)
	return nil
}

func (r *recordedJobs) Invoke(_ context.Context, wake wakes.Wake) error {
	r.invoked = append(r.invoked, wake)
	return nil
}

func TestAnExecutionEndsAtItsStartPlusItsJobTimeout(t *testing.T) {
	started := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		timeout time.Duration
		want    time.Time
	}{
		{"a timed job", 30 * time.Minute, started.Add(30 * time.Minute)},
		{"no timeout", 0, time.Time{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (jobrun.Execution{Started: started, Timeout: tc.timeout}).End(); !got.Equal(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestADriverDescribesItsJobsAndStartsAWakeThroughTheSeam(t *testing.T) {
	recorded := &recordedJobs{}
	var jobs jobrun.Jobs = recorded
	due := jobrun.Job{Kind: jobrun.KindDue, Name: "baori-due", Args: []string{verbWake, "--due"}, Cadence: "* * * * *"}
	if err := jobs.Ensure(context.Background(), due); err != nil {
		t.Fatal(err)
	}
	wake := wakes.ForContinue("run_1", time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC))
	if err := jobs.Invoke(context.Background(), wake); err != nil {
		t.Fatal(err)
	}
	if len(recorded.ensured) != 1 || recorded.ensured[0].Kind != jobrun.KindDue || len(recorded.invoked) != 1 {
		t.Fatalf("got %+v", recorded)
	}
}

func TestAStopSignalIsInjectedThroughTheExecution(t *testing.T) {
	stop := make(chan os.Signal, 1)
	execution := jobrun.Execution{Stop: stop}
	stop <- syscall.SIGTERM
	var saved string
	var onStop jobrun.OnStop = func(_ context.Context, runID string) error {
		saved = runID
		return nil
	}
	got := <-execution.Stop
	if got != syscall.SIGTERM || onStop(context.Background(), "run_1") != nil || saved != "run_1" {
		t.Fatalf("got %v and saved %q", got, saved)
	}
	if jobrun.AnswerWithin != 25*time.Second {
		t.Fatalf("AnswerWithin is %v, want 25s", jobrun.AnswerWithin)
	}
}
