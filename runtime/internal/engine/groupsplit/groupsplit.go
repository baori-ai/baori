// Package groupsplit splits a group (parallel, forEach, reduce or sub-agent) for time at its own child step
// boundaries, exactly as split rule 3 splits between top-level steps (OQ10 of change 01M8H38H04P9R43F3F1S7BHCNW,
// narrowing decisions:2019 for groups). A child boundary asks split.Between before it starts a child: the group's first
// child in an invocation always starts, so every invocation moves the run on, and a later child starts only with
// split.LowTime or more left. A child that does not start gives the group's split outcome. The group lets every child
// in flight end and save, and only the outermost group, once no child is in flight anywhere below it, arms the continue
// wake: the run stays running and its lease is freed as the drive ends, so every saved child is durable first. The
// next invocation resumes the run from its record, where every finished child is settled from its saved result and
// never runs again. A boundary also stops a child of a branch whose sibling, in its own invocation, ended the group:
// the child does not start and the boundary gives the stop outcome (ruling OQ-D of change 01M8HT3D7RWRDKE506V8H6E9JV).
package groupsplit

import (
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/engine/split"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Marker is the message a group's split outcome carries, so the outermost group tells it from every other pause.
const Marker = "a group split for time: " + split.ReasonTimeLow

// Options is what one group's boundaries need: the invocation end and clock, the split outcome a child that does not
// start gives, how the continue wake is armed, and the plan and path of the group. Stopped, when set, says before each
// child whether a sibling branch ended the group, and a child it stops gives Stop. When it cannot say, the child does
// not start and gives Split, so the next invocation asks again.
type Options[F comparable] struct {
	End     time.Time
	Now     func() time.Time
	Split   F
	Arm     func() F
	Top     *plan.Plan
	Path    string
	Stopped func() (bool, error)
	Stop    F
}

// Boundary is one group's child boundaries in one invocation.
type Boundary[F comparable] struct {
	options Options[F]
	started atomic.Int64
}

// New gives the boundaries of one group entered in this invocation.
func New[F comparable](options Options[F]) *Boundary[F] {
	return &Boundary[F]{options: options}
}

// Due says, before a child starts, whether it does not start because the invocation runs low. The first child of the
// group in this invocation always starts.
func (b *Boundary[F]) Due() bool {
	if b.started.Add(1) == 1 {
		return false
	}
	return split.Between(b.options.End, b.options.Now()).Split
}

// Run starts one child through child, or gives the stop outcome when a sibling branch ended the group, or the split
// outcome when the child is due not to start or the end of a sibling cannot be read.
func Run[F comparable](b *Boundary[F], child func() F) F {
	var ended bool
	var unread error
	if b.options.Stopped != nil {
		ended, unread = b.options.Stopped()
	}
	if ended {
		return b.options.Stop
	}
	if unread != nil || b.Due() {
		return b.options.Split
	}
	return child()
}

// Steps runs a group's child steps one after another, each alone through run, which gives the zero outcome to go on.
// Before each child it asks Due, and a child due not to start ends the steps with the split outcome.
func Steps[S any, F comparable](b *Boundary[F], steps []S, run func(one []S) F) F {
	var next F
	for i := range steps {
		if outcome := Run(b, func() F { return run(steps[i : i+1]) }); outcome != next {
			return outcome
		}
	}
	return next
}

// Ended is the outcome a group gives once all its children have ended and saved: a split outcome at the outermost
// group arms the continue wake and gives what arming gives; every other outcome, and a split below the outermost
// group, goes up unchanged.
func (b *Boundary[F]) Ended(outcome F) F {
	if outcome != b.options.Split || !Outermost(b.options.Top, b.options.Path) {
		return outcome
	}
	return b.options.Arm()
}

// Outermost says whether no group that splits for time holds the step at path: no parallel, forEach, reduce or
// sub-agent step above it. A sequence or research step passes a split up unchanged, as the top-level steps do.
func Outermost(top *plan.Plan, path string) bool {
	for at := planpath.Parent(plan.StepPathOf(path)); at != ""; at = planpath.Parent(at) {
		if s := planpath.StepAt(top, at); s != nil && splits(s.Kind) {
			return false
		}
	}
	return true
}

func splits(kind string) bool {
	return kind == plan.KindParallel || kind == plan.KindEach || kind == plan.KindReduce || kind == plan.KindAgent
}
