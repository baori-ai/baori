// Package admitted holds the checks a new run passes before it is recorded: the control in force, the plan, the input
// against its schema and the environment's own admit hooks. It moved out of the engine package to keep engine.go small;
// the order and every refusal are the same as before.
package admitted

import (
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Gate is the control in force as an admission asks it: refused at once before any check, then refused, queued or
// started after them.
type Gate interface {
	AtOnce() error
	Start() (bool, error)
}

// Admission is what a new run is checked against.
type Admission struct {
	Gate Gate
	// Check refuses a plan the guard cannot run.
	Check func(*plan.Plan) error
	// Input checks a value against a compiled schema.
	Input func(schema json.RawMessage, value any) error
	// Admit is the environment's own hook, such as a test environment's run ceiling; nil admits every run.
	Admit func() error
	// AdmitPlan is the environment's check that sees the plan, such as a licence check for store agents or a count
	// of the day's runs; nil admits every run. It is asked last, after Admit, the control's start and the plan's
	// encoding, so a run refused by any of them never spends a count AdmitPlan keeps.
	AdmitPlan func(*plan.Plan) error
}

// Run checks the controls, the plan and the input, and gives whether the run starts queued and its plan encoded.
// The control's start only reads the control in force, so asking it before AdmitPlan changes no outcome.
func (a Admission) Run(p *plan.Plan, input any) (bool, []byte, error) {
	if err := a.Gate.AtOnce(); err != nil {
		return false, nil, err
	}
	if err := a.Check(p); err != nil {
		return false, nil, err
	}
	if err := a.Input(p.Input, input); err != nil {
		return false, nil, err
	}
	if a.Admit != nil {
		if err := a.Admit(); err != nil {
			return false, nil, err
		}
	}
	queued, err := a.Gate.Start()
	if err != nil {
		return false, nil, err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return false, nil, fmt.Errorf("encoding the plan of %s: %w", p.Agent, err)
	}
	if a.AdmitPlan != nil {
		if err := a.AdmitPlan(p); err != nil {
			return false, nil, err
		}
	}
	return queued, data, nil
}
