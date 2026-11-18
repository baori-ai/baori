package controls_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/controls"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// AC-27: the controls conformance suite runs on one store handle.
func TestAC27ControlsConformanceRunsOnOneHandle(t *testing.T) {
	controls.Run(t, controls.Harness{
		Fresh:    func(*testing.T) store.Store { return memory.New() },
		Second:   func(_ *testing.T, s store.Store) store.Store { return s },
		StepDown: func(context.Context, store.Store) error { return errBroken },
	})
}

// AC-43: the controls suite fails a store whose step down is not refused.
func TestAC43TheControlsSuiteFailsAStepDownThatIsNotRefused(t *testing.T) {
	found := suite.Record(t, func(r suite.T) {
		controls.On(r, controls.Harness{
			Fresh:    func(*testing.T) store.Store { return memory.New() },
			StepDown: func(context.Context, store.Store) error { return nil },
		})
	})
	if len(found) != 1 {
		t.Errorf("the suite found %v, want the one step down", found)
	}
}

type careless struct{ *memory.Store }

func (careless) SetControl(next store.ControlState, _ store.ControlRecord) (store.ControlState, error) {
	return next, nil
}

func (careless) ControlRecords(int) ([]store.ControlRecord, error) { return nil, nil }

type broken struct{ *memory.Store }

var errBroken = errors.New("broken")

func (broken) Control() (store.ControlState, error) { return store.ControlState{}, errBroken }

func (broken) SetControl(store.ControlState, store.ControlRecord) (store.ControlState, error) {
	return store.ControlState{}, errBroken
}

func (broken) RecordControl(store.ControlRecord) error { return errBroken }

// AC-27: the controls suite fails a store that breaks its rules.
func TestAC27TheControlsSuiteFailsAStoreThatBreaksItsRules(t *testing.T) {
	for _, c := range []struct {
		name string
		made store.Store
	}{
		{"a store that writes from a stale revision and keeps no record", careless{memory.New()}},
		{"a store whose every control call fails", broken{memory.New()}},
	} {
		t.Run(c.name, func(t *testing.T) {
			found := suite.Record(t, func(r suite.T) {
				controls.On(r, controls.Harness{
					Fresh:    func(*testing.T) store.Store { return c.made },
					StepDown: func(context.Context, store.Store) error { return errBroken },
				})
			})
			if len(found) < 3 {
				t.Errorf("the suite found too few broken rules: %v", found)
			}
		})
	}
}
