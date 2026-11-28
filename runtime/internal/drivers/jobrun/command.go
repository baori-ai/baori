package jobrun

import (
	"slices"
	"time"
)

// Bootstrap is the runtime image's entry. The image's own entrypoint is the Lambda base's script, which ignores
// arguments, so every job and service on Azure Container Apps and Google Cloud Run sets its container command to the
// bootstrap, which passes a job's guard arguments to the guard beside the worker.
const Bootstrap = "/var/task/bootstrap"

// The guard arguments a job's container carries after the bootstrap.
const (
	wakeArg     = "wake"
	wakeFlag    = "--wake"
	timeLeftArg = "--time-left"
)

// Command is the container command of a job or service on the agent image.
func Command() []string {
	return []string{Bootstrap}
}

// ArgsOf is the container arguments of a job: its guard command line, then its timeout as --time-left, so the guard
// wake in one execution knows its invocation end and split rule 3 hands a run over in time. One form serves both
// clouds.
func ArgsOf(job Job) []string {
	return timed(slices.Clone(job.Args), job.Timeout)
}

// InvokeArgs is the container arguments of one run job execution started for a wake: guard wake with the wake's JSON,
// then the run job's timeout as --time-left.
func InvokeArgs(payload []byte, timeout time.Duration) []string {
	return timed([]string{wakeArg, wakeFlag, string(payload)}, timeout)
}

func timed(args []string, timeout time.Duration) []string {
	if timeout <= 0 {
		return args
	}
	return append(args, timeLeftArg, timeout.String())
}
