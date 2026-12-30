// Package finishing is a person's answer to a run parked at its budget that lets the parked step finish and then ends
// the run (ruling Q08). It says which steps of such a run may still run and how the run ends once they have: only the
// parked step runs, nothing else starts, and the run stops, or completes when nothing was left to start.
package finishing

import (
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Word is what a finishing run says to a step about to run.
type Word int

const (
	// Goes lets the step run, or be read back from its saved result.
	Goes Word = iota
	// Waits holds a step back while the parked step has not ended, so nothing it stands beside is cut off.
	Waits
	// Stops ends the run at a step that would start after the parked step ended.
	Stops
)

// Seen is a step as the run's record holds it.
type Seen struct {
	Path   string
	Result store.StepResult
	Known  bool
}

// Say tells a step of a finishing run whether it runs. A step that ended is read back, and the parked step and the
// groups around it go on; every other step is held back, then stopped.
func Say(finish *store.Finish, parked store.StepResult, step Seen) Word {
	switch {
	case finish == nil || Around(finish, step.Path) || step.Known && ended(step.Result):
		return Goes
	case ended(parked):
		return Stops
	}
	return Waits
}

// Around tells whether a path is the parked step, or a group or a loop's item that holds it.
func Around(finish *store.Finish, path string) bool {
	rest, inside := strings.CutPrefix(finish.Step, path)
	return inside && (rest == "" || rest[0] == '.' || rest[0] == '/')
}

// Pending says that the parked step of a finishing run has not ended, so a loop around it drives that step's item
// alone and writes no checkpoint.
func Pending(finish *store.Finish, parked store.StepResult, loop string) bool {
	return finish != nil && Around(finish, loop) && !ended(parked)
}

func ended(res store.StepResult) bool {
	switch res.Status {
	case "", store.StepRunning, events.StatusWaiting:
		return false
	}
	return true
}

// Held says that a pause of a finishing run is not its own: the parked step ended, or cannot be reached, and nothing
// but the steps held back still waits. A parked step that waits for its model's callback keeps the run waiting.
func Held(finish *store.Finish, parked store.StepResult) bool {
	return finish != nil && parked.Status != events.StatusWaiting
}

// Sentence is why a finishing run stopped: who let the step finish, and how the step ended when it did not finish.
func Sentence(finish *store.Finish, parked store.StepResult) string {
	if parked.Status == events.StatusDone || parked.Status == events.StatusSkipped {
		return fmt.Sprintf("%s let step %s finish at the budget, so the run stopped after it", finish.By, finish.Step)
	}
	return fmt.Sprintf("%s let step %s finish at the budget, and it did not finish, so the run stopped: %s", finish.By,
		finish.Step, parked.Error)
}
