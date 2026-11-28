// Package jobrun is the seam of a job-driven run, chief ruling OQ-O (c), on a cloud whose HTTP requests have a
// ceiling and whose instances are throttled outside a request: Azure Container Apps and Google Cloud Run. A request
// answers within AnswerWithin, and the run goes on in job executions: a repeating due job runs guard wake --due on its
// cadence for the held wakes, and a run job starts one execution for one wake at once. An execution's invocation end
// comes from its job's timeout, so split rule 3 hands the run over in time; a stop signal mid-step saves the run and
// arms exactly one continue wake. The cloud drivers describe and start the jobs; the held-wakes work drives the
// behaviour behind this seam.
package jobrun

import (
	"context"
	"os"
	"time"

	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// AnswerWithin is the longest a request holds a run before it answers and leaves the run to a job execution.
const AnswerWithin = 25 * time.Second

// The two kinds of job a driver keeps for a job-driven run.
const (
	// KindDue is the repeating job that fires the held wakes that are due, once per cadence.
	KindDue = "due"
	// KindRun is the job started once per wake, at once, to drive one run past the request ceiling.
	KindRun = "run"
)

// Job describes one cloud job a driver creates or updates: its kind, its name in the cloud, the agent image by
// digest, the guard command line it runs, the timeout of one execution, and, for the due job, its cron cadence in
// UTC. A run job has no cadence.
type Job struct {
	Kind    string
	Name    string
	Image   string
	Args    []string
	Timeout time.Duration
	Cadence string
}

// Jobs is the driver seam of a job-driven run. Ensure creates or updates a job as described, keyed by its name, so
// a second deploy changes it in place. Invoke, from wakes.Invoker, starts one execution of the run job carrying the
// wake, as the continue wake of a request that reached AnswerWithin, or a branch wake.
type Jobs interface {
	Ensure(ctx context.Context, job Job) error
	wakes.Invoker
}

// Execution is what one job execution knows of itself: when it started, its job's timeout, and the stop signal the
// cloud sends before it ends the execution. Production wires Stop to SIGTERM with signal.Notify; a test injects its
// own channel.
type Execution struct {
	Started time.Time
	Timeout time.Duration
	Stop    <-chan os.Signal
}

// End is the execution's invocation end, the engine's options.InvocationEnd: its start plus its job's timeout. A
// zero timeout gives no end, as on a server.
func (e Execution) End() time.Time {
	if e.Timeout <= 0 {
		return time.Time{}
	}
	return e.Started.Add(e.Timeout)
}

// OnStop is what an execution does when Stop fires mid-step: it saves the run with its lease free and arms exactly
// one continue wake, so no step result is lost and the next execution resumes the run.
type OnStop func(ctx context.Context, runID string) error
