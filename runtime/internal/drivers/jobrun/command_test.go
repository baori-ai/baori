package jobrun_test

import (
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/wakes/held"
)

// verbWake is the guard command every job runs.
const verbWake = "wake"

// @obligation AC-44
// @obligation AC-49
func TestAC44EveryJobRunsTheBootstrapWithTheGuardArgumentsAndItsTimeoutAsTimeLeft(t *testing.T) {
	due := jobrun.DueJob("baori-due", "image@sha256:0", 5*time.Minute)
	if got := jobrun.ArgsOf(due); !slices.Equal(got, append(held.DueArgs(), "--time-left", "5m0s")) {
		t.Errorf("the due job runs %v", got)
	}
	if !slices.Equal(due.Args, held.DueArgs()) || !slices.Equal(jobrun.Command(), []string{"/var/task/bootstrap"}) {
		t.Errorf("the due job's own command line changed to %v, or the command is %v", due.Args, jobrun.Command())
	}
	got := jobrun.InvokeArgs([]byte(`{"kind":"sweep"}`), time.Hour)
	if !slices.Equal(got, []string{verbWake, "--wake", `{"kind":"sweep"}`, "--time-left", "1h0m0s"}) {
		t.Errorf("a run job execution runs %v", got)
	}
}

func TestAJobWithNoTimeoutCarriesNoTimeLeft(t *testing.T) {
	if got := jobrun.ArgsOf(jobrun.Job{Args: []string{verbWake}}); !slices.Equal(got, []string{verbWake}) {
		t.Errorf("a job with no timeout runs %v", got)
	}
}
