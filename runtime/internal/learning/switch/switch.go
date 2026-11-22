// Package momoswitch is the Momo switch: whether Momo may run here and is switched on, shown on the console with a
// plain reason when it is disabled, the setup of switch on, confirm what it found and done, and the plan for the week
// that decides which agents Momo reviews. With no licence grant or a stale snapshot the plan is empty, so nothing is
// scheduled and no budget is spent. It lives in the folder learning/switch; switch is a Go keyword.
package momoswitch

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Found is an agent the setup found and the roles that approve its lessons, never a person.
type Found struct {
	Agent     string   `json:"agent"`
	Approvers []string `json:"approvers"`
	On        bool     `json:"on"`
}

// Roster lists the agents of a tenant with the roles that approve each one's lessons.
type Roster interface {
	Agents(ctx context.Context, tenant string) ([]Found, error)
}

// ConsentLine is the one sentence the switch shows about consent: it is the business's.
const ConsentLine = "Whoever switches Momo on is responsible for any consent their own organisation needs."

// ConsoleTickets is where tickets go when no ticket connection is set.
const ConsoleTickets = "the console"

// Deps is what the switch stands on.
type Deps struct {
	Entitlement learning.Entitlement
	Switches    learning.Switches
	Roster      Roster
	Settings    learning.Settings
	Now         func() time.Time
}

// State is what the console draws: whether the switch is usable, why not in plain words, whether Momo is on, and what
// setup found.
type State struct {
	Disabled bool     `json:"disabled"`
	Reason   string   `json:"reason"`
	Why      string   `json:"why"`
	On       bool     `json:"on"`
	Agents   []Found  `json:"agents"`
	Tickets  string   `json:"tickets"`
	Steps    []string `json:"steps"`
	Consent  string   `json:"consent"`
	Done     bool     `json:"done"`
}

// Plan is the week's decision: whether Momo runs, which agents it reviews and the budget share it may spend.
type Plan struct {
	Run    bool     `json:"run"`
	Reason string   `json:"reason"`
	Why    string   `json:"why"`
	Agents []string `json:"agents"`
	Share  float64  `json:"share"`
}

// Why is the plain sentence for a grant reason, empty when granted.
func Why(reason string) string {
	switch reason {
	case learning.GrantGranted:
		return ""
	case learning.GrantDev:
		return "Momo is on for development only; a deployed guard needs its licence."
	case learning.GrantSnapshotUnsigned:
		return "The permission snapshot could not be verified, so Momo stays off until Egret sends a signed one."
	case learning.GrantSnapshotExpired:
		return "The permission snapshot is out of date, so Momo stays off until this guard reaches Egret again."
	}
	return "Momo is not licensed for this guard, so it stays off and nothing is scheduled or spent."
}

// CapShare is the budget share Momo may spend: the one asked, never more than the maximum, the default when none.
func CapShare(asked float64) float64 {
	if asked <= 0 {
		return learning.DefaultBudgetShare
	}
	return min(asked, learning.MaxBudgetShare)
}

func (d Deps) now() time.Time {
	if d.Now == nil {
		return time.Now().UTC()
	}
	return d.Now()
}

// Status is the state of the switch for a tenant, the every-agent switch being the one the setup flips.
func (d Deps) Status(ctx context.Context, tenant string) (State, error) {
	grant := d.Entitlement.Momo(ctx, d.now())
	every, err := d.Switches.Get(ctx, tenant, learning.EveryAgent)
	if err != nil {
		return State{}, fmt.Errorf("reading the Momo switch: %w", err)
	}
	agents, err := d.Roster.Agents(ctx, tenant)
	if err != nil {
		return State{}, fmt.Errorf("listing the agents Momo found: %w", err)
	}
	found := make([]Found, 0, len(agents))
	for _, agent := range agents {
		own, err := d.Switches.Get(ctx, tenant, agent.Agent)
		if err != nil {
			return State{}, fmt.Errorf("reading the Momo switch of %s: %w", agent.Agent, err)
		}
		agent.On = own.On
		found = append(found, agent)
	}
	return State{
		Disabled: !grant.Allowed, Reason: grant.Reason, Why: Why(grant.Reason), On: every.On && grant.Allowed,
		Agents: found, Tickets: d.tickets(), Steps: []string{"switch", "confirm", "done"}, Consent: ConsentLine,
		Done: every.On && grant.Allowed,
	}, nil
}

func (d Deps) tickets() string {
	if d.Settings.Tickets == nil || *d.Settings.Tickets == "" {
		return ConsoleTickets
	}
	return *d.Settings.Tickets
}

// Plan decides the week: with no grant, a stale snapshot or no agent switched on, nothing runs, no agent is listed and
// no budget share is given.
func (d Deps) Plan(ctx context.Context, tenant string) (Plan, error) {
	grant := d.Entitlement.Momo(ctx, d.now())
	if !grant.Allowed {
		return Plan{Reason: grant.Reason, Why: Why(grant.Reason), Agents: []string{}}, nil
	}
	state, err := d.Status(ctx, tenant)
	if err != nil {
		return Plan{}, err
	}
	agents := []string{}
	for _, agent := range state.Agents {
		if agent.On && (d.Settings.Agents.All || slices.Contains(d.Settings.Agents.Names, agent.Agent)) {
			agents = append(agents, agent.Agent)
		}
	}
	if len(agents) == 0 {
		return Plan{Reason: "switched-off", Why: "Momo is not switched on for any agent.", Agents: agents}, nil
	}
	return Plan{Run: true, Reason: grant.Reason, Agents: agents, Share: CapShare(d.Settings.BudgetShare)}, nil
}

// Due says whether the schedule's day and hour have come at now in the business zone.
func Due(s learning.Schedule, now time.Time) (bool, error) {
	zone, err := time.LoadLocation(s.Zone)
	if err != nil {
		return false, fmt.Errorf("the schedule zone %q is not known: %w", s.Zone, err)
	}
	local := now.In(zone)
	return strings.EqualFold(local.Weekday().String(), s.Day) && local.Hour() == s.Hour, nil
}

// Scheduled is the plan for a scheduled moment: the plan, but nothing when the schedule is not due at now.
func (d Deps) Scheduled(ctx context.Context, tenant string) (Plan, error) {
	due, err := Due(d.Settings.Schedule, d.now())
	if err != nil {
		return Plan{}, err
	}
	if !due {
		return Plan{Reason: "not-due", Why: "It is not yet time for the weekly run.", Agents: []string{}}, nil
	}
	return d.Plan(ctx, tenant)
}
