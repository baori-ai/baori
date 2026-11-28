// Package split is the one place that says whether a run goes on in this invocation or splits into the next. It
// answers continue or split with one of three reasons, and nothing else asks: no step, flow file or developer option
// can request a split. Rule 1: a wait outside longer than the park threshold parks. Rule 2: parallel branches stay in
// one process on a server; where the invocation seam is present, as on Lambda, a group of two or more branches gives
// each of its first BranchCap branches its own invocation and runs the rest in this one (the 2026-11-28 ruling OQ-A
// of change 01M8HT3D7RWRDKE506V8H6E9JV). Rule 3: a run whose invocation has less than LowTime left saves and
// continues in the next.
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

// BranchCap is the most branches of one group that get their own invocation; the rest run in the group's own
// invocation, so one group never fans out past it (ruling OQ-D).
const BranchCap = 16

// BranchRetries is how many times Lambda retries a branch's async invocation that failed (MaximumRetryAttempts).
const BranchRetries = 2

// Group is one parallel group as rule 2 reads it: how many branches it has, and whether the invocation seam that starts
// a branch in its own invocation is present. A server has no seam.
type Group struct {
	Branches    int
	Invocations bool
}

// Branches says whether a group's branches split into their own invocations: only with the invocation seam and two or
// more branches. On a server they stay in one process, and a group of none or one keeps today's path.
func Branches(group Group) Verdict {
	if !group.Invocations || group.Branches < 2 {
		return Verdict{}
	}
	return Verdict{Split: true, Reason: ReasonBranches}
}

// Own says how many of a group's branches, its first in plan order, get their own invocation: none where the group
// does not split, else at most BranchCap.
func Own(group Group) int {
	if !Branches(group).Split {
		return 0
	}
	return min(group.Branches, BranchCap)
}
