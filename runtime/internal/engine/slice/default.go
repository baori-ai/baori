package slice

import (
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/split"
)

// DefaultCheckpointEvery is how often a loop writes its checkpoint with no profile (ruling Q-B15-a): up to a minute of
// items runs again after a crash.
const DefaultCheckpointEvery = 60 * time.Second

// DefaultLanes is how many items of a for each loop run at once on one server (ruling Q-B15-b). There is no developer
// lane count.
const DefaultLanes = 4

// Standard is Baori's default policy: one process, run to the end. It hands over only when the invocation has an end
// and split.Between says time runs low, checkpoints every Every, and gives a for each loop Lanes lanes, never more
// than the items left.
type Standard struct {
	Every time.Duration
	Lanes int
}

// Default is the standard policy with the default interval and lanes.
func Default() Standard {
	return Standard{Every: DefaultCheckpointEvery, Lanes: DefaultLanes}
}

// ShouldHandOver is split rule 3: only an invocation with an end and less than split.LowTime left hands over.
func (s Standard) ShouldHandOver(t Times) bool {
	if !t.Ends {
		return false
	}
	var now time.Time
	return split.Between(now.Add(t.TimeLeft), now).Split
}

// CheckpointEvery is the policy's interval, or the default when it has none.
func (s Standard) CheckpointEvery() time.Duration {
	if s.Every <= 0 {
		return DefaultCheckpointEvery
	}
	return s.Every
}

// LanesAllowed is the policy's lanes, or the default, never more than the items left when the source says.
func (s Standard) LanesAllowed(_ LoopRef, signals LaneSignals) int {
	lanes := s.Lanes
	if lanes <= 0 {
		lanes = DefaultLanes
	}
	if signals.ItemsLeft >= 0 && signals.ItemsLeft < lanes {
		return signals.ItemsLeft
	}
	return lanes
}
