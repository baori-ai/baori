// Package slice is the slice policy of section 7, B15: when a long loop hands its run over to the next invocation, how
// often it writes a checkpoint, and how many items of a loop run at once. Baori's default runs in one process to the
// end; a cloud package (Egret's serverless package is one, and is not part of Baori) plugs in its own policy through
// the same interface. Whatever a policy says, an in-order loop runs one item at a time.
package slice

import "time"

// Times is where an invocation stands when a policy is asked whether to hand over.
type Times struct {
	// Elapsed is how long this invocation has run.
	Elapsed time.Duration
	// TimeLeft is how long the invocation has left; it means nothing when Ends is false.
	TimeLeft time.Duration
	// Ends is false on a server, where an invocation has no end.
	Ends bool
	// SinceCheckpoint is how long ago the loop last wrote a checkpoint.
	SinceCheckpoint time.Duration
}

// LoopRef names the loop a policy is asked about.
type LoopRef struct {
	// Path is the loop step's path in the run.
	Path string
	// InOrder is true for a reduce and for any list walk that is not a for each.
	InOrder bool
}

// LaneSignals are what the guard knows when it gives a loop its lanes.
type LaneSignals struct {
	// ItemsLeft is how many items the loop still has, or below zero when the source does not say.
	ItemsLeft int
	// RateLimited is true when a call the loop made for its last page was answered 429.
	RateLimited bool
	// Store is what the store's connection pool has left; the zero value says nothing.
	Store Room
}

// Policy is the slice policy interface.
type Policy interface {
	// ShouldHandOver says whether the run writes its checkpoint and goes on in the next invocation.
	ShouldHandOver(t Times) bool
	// CheckpointEvery is the longest a loop runs between two checkpoints.
	CheckpointEvery() time.Duration
	// LanesAllowed is how many items of the loop may run at once.
	LanesAllowed(loop LoopRef, signals LaneSignals) int
}

// Clamp wraps a policy so that an in-order loop always gets one lane, and no loop gets fewer than one, whatever the
// policy says. The engine only ever asks a policy through Clamp. A nil policy is Default.
func Clamp(p Policy) Policy {
	if p == nil {
		p = Default()
	}
	if c, ok := p.(clamped); ok {
		return c
	}
	return clamped{Policy: p}
}

type clamped struct{ Policy }

func (c clamped) LanesAllowed(loop LoopRef, signals LaneSignals) int {
	if loop.InOrder {
		return 1
	}
	return max(1, c.Policy.LanesAllowed(loop, signals))
}
