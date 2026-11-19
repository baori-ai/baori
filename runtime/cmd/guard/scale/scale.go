// Package scale judges the runs of guard scale, the one-server half of baori test --scale (section 7, B17), as the
// acceptance tests of section 11.4, and warns of work it cannot slice.
package scale

import (
	"time"

	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The words of a scale check's status.
const (
	Pass    = "pass"
	Fail    = "fail"
	Skipped = "skipped"
)

// TimeLimit is how long acceptance 4 may take on one server under test-fast (NFR-4).
const TimeLimit = 300 * time.Second

// Check is one acceptance test of section 11.4 as the scale mode found it.
type Check struct {
	Acceptance string `json:"acceptance"`
	Status     string `json:"status"`
	Reason     string `json:"reason"`
}

// Report is what guard scale prints for one agent: each acceptance test it can run on one server, and warnings.
type Report struct {
	Agent    string   `json:"agent"`
	Checks   []Check  `json:"checks"`
	Warnings []string `json:"warnings"`
}

// Life is one run of the agent: its final record, the output of each of its loops, and every event it wrote.
type Life struct {
	Run     store.Run
	Loops   map[string]string
	Events  []store.Event
	Answers []TicketAnswer
	Took    time.Duration
	// Killed says the guard was killed mid-batch: a loop had kept a checkpoint with items still to go.
	Killed bool
	// SentBefore is how many outside actions the run had sent when the guard was killed.
	SentBefore int
}

// TicketAnswer is one early answer the scale mode gave a slow step's ticket, and whether the engine applied it.
type TicketAnswer struct {
	Path    string
	Applied bool
}

// Loop is a loop step of the plan, at its path, whether it is a reduce, and the step itself.
type Loop struct {
	Path   string
	Reduce bool
	Step   *plan.Step
}

// LoopsOf finds the loops of steps that run once per run: inside a loop, paths are per item, so they are not read.
func LoopsOf(steps []plan.Step, parent string) []Loop {
	var found []Loop
	for i := range steps {
		s := &steps[i]
		path := plan.Join(parent, s.ID)
		switch s.Kind {
		case plan.KindEach, plan.KindReduce:
			found = append(found, Loop{Path: path, Reduce: s.Kind == plan.KindReduce, Step: s})
		default:
			found = append(found, LoopsOf(s.Steps, path)...)
		}
	}
	return found
}

// SkippedAll is every acceptance test the scale mode judges, skipped for the reason given.
func SkippedAll(reason string) []Check {
	checks := []Check{}
	for _, n := range []string{"4", "5", "6", "7", "8", "16", "20"} {
		checks = append(checks, Check{Acceptance: n, Status: Skipped, Reason: reason})
	}
	return checks
}
