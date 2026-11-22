// Package signals is Momo's first half, in code and with no model: it reads the runs of one agent that finished since
// its last scan, one page of 100 at a time through learning.RunSource and nothing else, turns what surprised into
// signals grouped under named issues, and keeps one weekly row of numbers per agent: how many runs, how many ended
// well, what they cost, how many passed their checks and the signals by kind. A scan stops between pages when its
// budget share is spent and keeps the cursor, so the next scan resumes there and never rereads a run; the partial row
// says so. The anomaly rule reads only the agent's last weekly rows. A run still running when a scan passes is read by
// no scan, because a scan reads from the time the last scan began.
package signals

import (
	"context"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// OutOfScopeCode is the code a run or step carries when the agent was asked something outside what it does.
const OutOfScopeCode = "out_of_scope"

// FirstScanDays is how far back the very first scan of an agent reads.
const FirstScanDays = 7

// EvidenceRuns is the most run ids one issue keeps; its count is whole.
const EvidenceRuns = 25

// MinStableRuns is how many well-ended runs an AI step must have had, all with one output, to be offered as a rule.
const MinStableRuns = 20

// Keeper keeps the runs that ended well as cases to replay later.
type Keeper interface {
	Keep(ctx context.Context, tenant, agent string, run store.Run, steps []store.StepResult) error
}

// Scanner runs the weekly scan of one agent at a time.
type Scanner struct {
	Runs   learning.RunSource
	Store  learning.LessonStore
	Keeper Keeper
	Clock  func() time.Time
}

// Options is one scan: whose runs, the share of the budget it may use, the anomaly factor and the signal kinds Momo
// is tuned to; none tuned means all.
type Options struct {
	Tenant        string
	Agent         string
	Budget        Budget
	AnomalyFactor float64
	Weeks         int
	Only          []learning.SignalKind
}

// Stable is an AI step whose output never changed across the runs that ended well, which a rule could replace.
type Stable struct {
	Step string
	Runs int
}

// Result is what one scan found: the week's row, the issues, the AI steps a rule could replace, how many people took
// part by role, where it stopped and whether it stopped short.
type Result struct {
	Numbers learning.Numbers
	Issues  []learning.Issue
	Stable  []Stable
	Roles   []learning.RoleCount
	Cursor  string
	Pages   int
	Partial bool
}

func (o Options) factor() float64 {
	if o.AnomalyFactor <= 0 {
		return learning.DefaultAnomalyFactor
	}
	return o.AnomalyFactor
}

func (o Options) weeks() int {
	if o.Weeks <= 0 {
		return learning.DefaultWeeks
	}
	return o.Weeks
}

func (o Options) wants(kind learning.SignalKind) bool {
	if len(o.Only) == 0 {
		return true
	}
	for _, only := range o.Only {
		if only == kind {
			return true
		}
	}
	return false
}
