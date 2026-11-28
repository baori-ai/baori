package gate

import (
	"strconv"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/policy/planlimit"
)

// DefaultInFlight is how many runs one environment may have going at once when Walls sets none.
const DefaultInFlight = 4

// The codes the walls refuse a run with: the environment used its runs for the day, or has every slot busy.
const (
	CodeEnvironmentOverQuota = "environment-over-quota"
	CodeEnvironmentBusy      = "environment-busy"
)

// WallError is a run the walls refused, for one environment only. Its sentence names the environment and the fix.
type WallError struct {
	Code        string
	Environment string
	Max         int64
}

func (e WallError) Error() string { return e.Code + ": " + e.Sentence() }

// Sentence says what happened and the next step, with the environment's own number.
func (e WallError) Sentence() string {
	if e.Code == CodeEnvironmentBusy {
		return "The " + e.Environment + " environment already runs " + strconv.FormatInt(e.Max, 10) +
			" items at once. Wait for one to end, then try again; other environments are not held up."
	}
	return "The " + e.Environment + " environment used its " + strconv.FormatInt(e.Max, 10) + " runs for today. " +
		"Wait until tomorrow (UTC) or raise max_runs_per_day in the environments file; other environments keep running."
}

// Walls keep each environment's runs apart (I23 rule 4, FR-48): every environment has its own daily run quota, from
// the trust policy, and its own slots for runs in flight, so a test environment over its quota or busy with a
// runaway test is refused at once and never slows another environment, production included. Enter never waits.
// Production has no daily quota of its own here: only its own slots.
type Walls struct {
	Now func() time.Time
	// InFlight is how many runs one environment may have going at once; zero is DefaultInFlight.
	InFlight int

	mu   sync.Mutex
	runs map[string]dayRuns
	busy map[string]int
}

// dayRuns is how many runs an environment started on one UTC day.
type dayRuns struct {
	day  string
	runs int64
}

// Enter starts one run in an environment under the policy in force and gives the function that ends it, or a
// WallError for that environment alone.
func (w *Walls) Enter(policy contract.TrustPolicy, environment string) (func(), error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.runs == nil {
		w.runs, w.busy = map[string]dayRuns{}, map[string]int{}
	}
	slots := w.InFlight
	if slots <= 0 {
		slots = DefaultInFlight
	}
	if w.busy[environment] >= slots {
		return nil, WallError{Code: CodeEnvironmentBusy, Environment: environment, Max: int64(slots)}
	}
	day := w.Now().UTC().Format(time.DateOnly)
	count := w.runs[environment]
	if count.day != day {
		count = dayRuns{day: day}
	}
	if quota := quotaOf(policy, environment); quota > 0 && count.runs >= quota {
		return nil, WallError{Code: CodeEnvironmentOverQuota, Environment: environment, Max: quota}
	}
	count.runs++
	w.runs[environment] = count
	w.busy[environment]++
	var once sync.Once
	return func() {
		once.Do(func() {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.busy[environment]--
		})
	}, nil
}

// quotaOf is an environment's runs a day under the policy: its own max_runs_per_day, held under the plan's ceiling
// when the policy sets one. Production, outside the environments map, has none.
func quotaOf(policy contract.TrustPolicy, environment string) int64 {
	rules, named := policy.Environments[environment]
	if !named || environment == Production {
		return 0
	}
	quota := rules.MaxRunsPerDay
	if limits := policy.Limits; limits != nil && limits.MaxRunsPerDay != nil && *limits.MaxRunsPerDay < quota {
		quota = *limits.MaxRunsPerDay
	}
	return quota
}

// checkLimits is CheckLimits. A policy with no limits is unlimited. Otherwise the environments the policy names must
// not exceed limits.max_environments (exactly the maximum is accepted), and an environment the policy does not name
// yet counts as one more, so a desired state naming an environment beyond the limit is refused the same way. The
// refusal is planlimit.Error, whose sentence carries the number from the policy.
func checkLimits(current contract.TrustPolicy, environment string) error {
	if current.Limits == nil {
		return nil
	}
	named := planlimit.Environments(current)
	if _, ok := current.Environments[environment]; !ok {
		named++
	}
	if named > current.Limits.MaxEnvironments {
		return planlimit.Error{Max: current.Limits.MaxEnvironments}
	}
	return nil
}
