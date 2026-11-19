// Package modelmode is the waiting-mode switch of an AI step: one pure function that picks live, callback or batch
// from the step's override, whether the step is a live conversation, and whether its model's driver has a background
// mode. It never picks batch, which the build refuses until batch jobs are built.
package modelmode

import "sync"

// The modes an AI step can wait in.
const (
	Live     = "live"
	Callback = "callback"
	Batch    = "batch"
)

// The reasons a step that could have parked runs live, as the run records them.
const (
	ReasonPublic = "its answer streams live to a person reading as it comes"
	ReasonCaller = "a caller waits for the run's answer"
	ReasonDriver = "its model's driver has no callback mode"
	ReasonBatch  = "batch jobs are not built, so it runs live"
)

// Ask is what the switch reads about one step: the mode it asks for, empty for none; whether its output is public
// and so streamed live; whether a caller waits for the run; and whether its model's driver has a background mode.
type Ask struct {
	Override   string
	Public     bool
	Waiting    bool
	Background bool
}

// Choice is the mode picked and, when the step runs live though it asked for or could have taken callback, why.
type Choice struct {
	Mode   string
	Reason string
}

// Pick chooses the mode of one step. A live override, a public step, a waiting caller or a driver with no background
// mode runs live; otherwise the step parks on a callback.
func Pick(ask Ask) Choice {
	switch {
	case ask.Override == Live:
		return Choice{Mode: Live}
	case ask.Override == Batch:
		return Choice{Mode: Live, Reason: ReasonBatch}
	case ask.Public:
		return Choice{Mode: Live, Reason: ReasonPublic}
	case !ask.Background:
		return Choice{Mode: Live, Reason: ReasonDriver}
	case ask.Waiting:
		return Choice{Mode: Live, Reason: ReasonCaller}
	}
	return Choice{Mode: Callback}
}

// Callers holds the runs a caller waits for in their first drive, whose AI steps run live (ReasonCaller).
type Callers struct{ waiting sync.Map }

// Hold notes whether a caller waits for a run.
func (c *Callers) Hold(runID string, waiting bool) {
	if waiting {
		c.waiting.Store(runID, true)
	}
}

// Waits tells whether a caller waits for the run in its first drive.
func (c *Callers) Waits(runID string) bool {
	_, waiting := c.waiting.Load(runID)
	return waiting
}

// Drop forgets the run once its first drive ends.
func (c *Callers) Drop(runID string) { c.waiting.Delete(runID) }
