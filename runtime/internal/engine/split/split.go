// Package split is the one place that says whether a run goes on in this invocation or splits into the next. It
// answers continue or split with one of three reasons, and nothing else asks: no step, flow file or developer option
// can request a split. Rule 1: a wait outside longer than the park threshold parks. Rule 2: parallel branches stay in
// one process on a server; their own invocations are recorded debt for the Lambda driver
// (TD-01M7RJKX75YT0FHAH0CJG0KV90). Rule 3: a run whose invocation has less than LowTime left saves and continues in
// the next.
package split

import "time"

// DefaultThreshold is the park threshold when the plan carries none (baori.park_threshold_seconds).
const DefaultThreshold = 30 * time.Second

// LowTime is how much time left in an invocation is too little to start a step in.
const LowTime = 60 * time.Second

// The three reasons a run splits.
const (
	ReasonWait     = "a wait outside longer than the park threshold"
	ReasonBranches = "parallel branches"
	ReasonTimeLow  = "time left in the invocation running low"
)

// Verdict is continue, or split with its reason.
type Verdict struct {
	Split  bool
	Reason string
}

// Threshold gives the park threshold of a plan's parkThreshold seconds, the default for none.
func Threshold(seconds int) time.Duration {
	if seconds <= 0 {
		return DefaultThreshold
	}
	return time.Duration(seconds) * time.Second
}

// Wait says whether a wait of the given length parks: only one longer than the threshold does.
func Wait(threshold, length time.Duration) Verdict {
	if length > threshold {
		return Verdict{Split: true, Reason: ReasonWait}
	}
	return Verdict{}
}

// Between says, between two steps, whether the run splits because its invocation runs low: only when the invocation
// has an end and less than LowTime is left. With no end, as on a server, it never does.
func Between(end, now time.Time) Verdict {
	if !end.IsZero() && end.Sub(now) < LowTime {
		return Verdict{Split: true, Reason: ReasonTimeLow}
	}
	return Verdict{}
}

// Branches says whether parallel branches split into their own invocations. On a server they stay in one process,
// and each branch in its own invocation is debt for the Lambda driver, so it always says continue.
func Branches(int) Verdict {
	return Verdict{}
}
