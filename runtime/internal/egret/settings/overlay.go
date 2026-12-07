package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ErrPaused refuses a new run of an agent whose applied config version switches pause on.
var ErrPaused = errors.New("this agent is paused by its config version in this environment, so no new run starts; " +
	"send a config version with pause off to start runs again")

// minorPerMajor is how many minor units one plan money unit holds, as the release projection writes amount_minor.
const minorPerMajor = 100

// Overlay lays the config version applied for an agent in this environment over the plan of each new run: the
// engine's Settle hook (engine.Options.Settle). Each call reads the applied version whole from the store, so a run
// starting while a version applies takes either the whole old or the whole new settings, and a run already going
// keeps the plan it started with. It returns a copy and never changes the plan it is given.
type Overlay struct {
	// Environment is the environment this guard serves; versions of other environments never reach its runs.
	Environment string
	// Store is the applied versions, shared with the config road (or the same folder, read from another process).
	Store *Store
}

// NewOverlay is the overlay of an environment over a store of applied versions.
func NewOverlay(environment string, store *Store) *Overlay {
	return &Overlay{Environment: environment, Store: store}
}

// Settle gives the plan a new run takes: a copy with the applied values laid over it, or (nil, nil) when nothing is
// applied for the agent, which keeps the plan. A value the version leaves out keeps the code's starting value, as the
// plan holds it, since every version is laid over the code's plan and never over the version before. A version with
// pause on refuses the run with ErrPaused. Budgets in another currency than the plan's are left as the code set them.
// Most runs per day is not a plan field, so it is not laid over here.
func (o *Overlay) Settle(p *plan.Plan) (*plan.Plan, error) {
	if o == nil || o.Store == nil || p == nil {
		return nil, nil
	}
	applied, found, err := o.Store.Get(p.Agent, o.Environment)
	if err != nil {
		return nil, fmt.Errorf("the applied config version cannot be read: %w", err)
	}
	if !found {
		return nil, nil
	}
	version, err := applied.Version()
	if err != nil {
		return nil, fmt.Errorf("the applied config version does not read: %w", err)
	}
	settled, err := copyOf(p)
	if err != nil {
		return nil, err
	}
	for _, value := range version.Values {
		if err := lay(settled, value); err != nil {
			return nil, err
		}
	}
	return settled, nil
}

// copyOf is a deep copy of a plan, through its JSON form, so nothing of the copy is shared with the plan.
func copyOf(p *plan.Plan) (*plan.Plan, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	var settled plan.Plan
	if err := json.Unmarshal(raw, &settled); err != nil {
		return nil, err
	}
	return &settled, nil
}

// switchedOn reads a switch value; a value that does not read is off.
func switchedOn(raw json.RawMessage) bool {
	var on bool
	return json.Unmarshal(raw, &on) == nil && on
}

// lay lays one value over a plan copy.
func lay(p *plan.Plan, value contract.SettingValue) error {
	target := targetName(value.Target)
	switch string(value.Key) {
	case KeyPause:
		if switchedOn(value.Value) {
			return ErrPaused
		}
	case KeyBudgetRun:
		p.Budget = budgetOf(p.Budget)
		p.Budget.Run = withMoney(p.Budget.Run, value.Value)
	case KeyBudgetMonth:
		p.Budget = budgetOf(p.Budget)
		p.Budget.Month = withMoney(p.Budget.Month, value.Value)
	case KeyHostOn:
		if !switchedOn(value.Value) {
			walk(p.Steps, func(step *plan.Step) {
				step.Hosts = slices.DeleteFunc(step.Hosts, func(host string) bool { return host == target })
			})
		}
	case KeyApprovalCount, KeyApprovalRoles, KeyApprovalChan:
		walk(p.Steps, func(step *plan.Step) {
			if step.Kind == plan.KindApproval && step.Approval == target {
				approval(step, string(value.Key), value.Value)
			}
		})
	}
	return nil
}

// approval lays an approval value over one approval step.
func approval(step *plan.Step, key string, raw json.RawMessage) {
	switch key {
	case KeyApprovalCount:
		var count int
		if json.Unmarshal(raw, &count) == nil {
			step.Count = count
		}
	case KeyApprovalRoles:
		var roles []string
		if json.Unmarshal(raw, &roles) == nil {
			step.Approvers = roles
		}
	case KeyApprovalChan:
		var channel string
		if json.Unmarshal(raw, &channel) != nil {
			return
		}
		via := map[string]any{channel: true}
		if held, ok := step.Via[channel]; ok && held != false {
			via[channel] = held
		}
		step.Via = via
	}
}

func budgetOf(budget *plan.Budget) *plan.Budget {
	if budget == nil {
		return &plan.Budget{}
	}
	return budget
}

// withMoney sets the money of an envelope, unless the plan states it in another currency.
func withMoney(envelope *plan.Envelope, raw json.RawMessage) *plan.Envelope {
	var money contract.Money
	if json.Unmarshal(raw, &money) != nil {
		return envelope
	}
	if envelope == nil {
		envelope = &plan.Envelope{}
	}
	if envelope.Money != nil && envelope.Money.Currency != "" && envelope.Money.Currency != money.Currency {
		return envelope
	}
	envelope.Money = &plan.Money{Amount: float64(money.AmountMinor) / minorPerMajor, Currency: money.Currency}
	return envelope
}

// walk calls visit on every step, nested ones included, but not on the plan of another agent a step calls.
func walk(steps []plan.Step, visit func(*plan.Step)) {
	for i := range steps {
		visit(&steps[i])
		walk(steps[i].Steps, visit)
		if steps[i].OrUse != nil {
			visit(steps[i].OrUse)
		}
	}
}
