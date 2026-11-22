package signals

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// defaultTenant is the tenant a run made before runs carried one belongs to.
const defaultTenant = "default"

// scan is the state of one scan while it reads.
type scan struct {
	s         *Scanner
	o         Options
	numbers   learning.Numbers
	issues    *grouping
	people    map[string]map[string]bool
	outputs   map[string]*outputs
	durations []float64
	slow      []learning.Signal
}

type outputs struct {
	runs     int
	distinct map[string]bool
}

func tenantOf(run store.Run) string {
	if run.Tenant == "" {
		return defaultTenant
	}
	return run.Tenant
}

func (c *scan) count(kind learning.SignalKind, by int) {
	if c.numbers.Signals == nil {
		c.numbers.Signals = map[learning.SignalKind]int{}
	}
	c.numbers.Signals[kind] += by
}

func (c *scan) note(s learning.Signal) {
	if c.o.wants(s.Kind) {
		c.issues.add(s)
		c.count(s.Kind, 1)
	}
}

func (c *scan) absorb(ctx context.Context, row store.RunRow, run store.Run, steps []store.StepResult) error {
	read := Detect(row, run, steps)
	c.numbers.Runs++
	c.numbers.CostMicros += read.CostMicros
	if read.ChecksOK {
		c.numbers.GuardPassed++
	}
	if read.EndedWell {
		c.numbers.Succeeded++
		if err := c.keep(ctx, run, steps); err != nil {
			return err
		}
		for path, digest := range read.AIOutputs {
			c.output(path, digest)
		}
	}
	for _, s := range read.Signals {
		c.note(s)
	}
	for role, who := range read.People {
		if c.people[role] == nil {
			c.people[role] = map[string]bool{}
		}
		for _, person := range who {
			c.people[role][person] = true
		}
	}
	if read.Seconds > 0 {
		c.durations = append(c.durations, read.Seconds)
		c.slow = append(c.slow, learning.Signal{
			Agent: row.Agent, Kind: learning.SignalSpeedAnomaly, Run: row.ID,
			At: row.Finished, Value: read.Seconds,
		})
	}
	return nil
}

func (c *scan) keep(ctx context.Context, run store.Run, steps []store.StepResult) error {
	if c.s.Keeper == nil {
		return nil
	}
	if err := c.s.Keeper.Keep(ctx, c.o.Tenant, c.o.Agent, run, steps); err != nil {
		return fmt.Errorf("keeping the good run %s: %w", run.ID, err)
	}
	return nil
}

func (c *scan) output(path, digest string) {
	held := c.outputs[path]
	if held == nil {
		held = &outputs{distinct: map[string]bool{}}
		c.outputs[path] = held
	}
	held.runs++
	if len(held.distinct) < 2 {
		held.distinct[digest] = true
	}
}

func (c *scan) page(ctx context.Context, since time.Time, cursor string) (string, error) {
	page, err := c.s.Runs.Finished(ctx, c.o.Agent, since, cursor)
	if err != nil {
		return "", fmt.Errorf("reading a page of runs of %s: %w", c.o.Agent, err)
	}
	for _, row := range page.Runs {
		if !Finished(row.Status) {
			continue
		}
		run, steps, err := c.s.Runs.Load(ctx, row.ID)
		if err != nil {
			return "", fmt.Errorf("reading run %s: %w", row.ID, err)
		}
		if tenantOf(run) != c.o.Tenant {
			continue
		}
		if err := c.absorb(ctx, row, run, steps); err != nil {
			return "", err
		}
	}
	return page.Next, nil
}

func (c *scan) slowRuns(factor float64) {
	if len(c.durations) < 3 {
		return
	}
	median := Median(c.durations)
	for _, s := range c.slow {
		if median > 0 && s.Value > factor*median {
			c.note(s)
		}
	}
}

func (c *scan) result(partial bool, cursor string, pages int) Result {
	roles := make([]learning.RoleCount, 0, len(c.people))
	for role, who := range c.people {
		roles = append(roles, learning.RoleCount{Role: role, People: len(who)})
	}
	slices.SortFunc(roles, func(a, b learning.RoleCount) int { return strings.Compare(a.Role, b.Role) })
	stable := []Stable{}
	for path, held := range c.outputs {
		if held.runs >= MinStableRuns && len(held.distinct) == 1 {
			stable = append(stable, Stable{Step: path, Runs: held.runs})
		}
	}
	slices.SortFunc(stable, func(a, b Stable) int { return strings.Compare(a.Step, b.Step) })
	c.numbers.Partial = partial
	return Result{
		Numbers: c.numbers, Issues: c.issues.list(), Stable: stable, Roles: roles, Cursor: cursor,
		Pages: pages, Partial: partial,
	}
}

// Judge reads the last weekly rows of an agent, and no run, and says which measures of the week are anomalous.
func (s *Scanner) Judge(ctx context.Context, o Options, week learning.Numbers) ([]learning.SignalKind, error) {
	rows, err := s.Store.Numbers(ctx, o.Tenant, o.Agent, o.weeks()+1)
	if err != nil {
		return nil, fmt.Errorf("reading the weekly rows of %s: %w", o.Agent, err)
	}
	history := make([]learning.Numbers, 0, o.weeks())
	for _, row := range rows {
		if row.Week != week.Week && len(history) < o.weeks() {
			history = append(history, row)
		}
	}
	return Judge(history, week, o.factor()), nil
}
