package server

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// Controls applies Pause, Stop and Emergency stop as the B7 table says: *controls.Service is the one the guard uses.
type Controls interface {
	Apply(req controls.Request) (store.ControlState, error)
}

// Schedule arms a wake through the in-process scheduler, wakes.Inside unless another is given, and records it.
func (d *Driver) Schedule(ctx context.Context, environment drivers.EnvironmentRef, wake drivers.Wake) error {
	return d.changeEnvironment(environment, func(_ *Snapshot, held *EnvironmentRecord) error {
		armed := wakes.Wake{Kind: wakes.KindRoute, Name: wake.ID, At: wake.At}
		var err error
		switch wake.Kind {
		case drivers.WakeOnce:
			err = d.cfg.Scheduler.Once(ctx, armed)
		case drivers.WakeEvery:
			cadence := entries.Schedule{Cadence: "everyMinutes", Every: int(wake.Every.Minutes()), Zone: "UTC"}
			err = d.cfg.Scheduler.Repeat(ctx, armed, cadence)
		default:
			return ErrWakeKind
		}
		if err != nil {
			return fmt.Errorf("server driver: the wake %s was not armed: %w", wake.ID, err)
		}
		held.Wakes[wake.ID] = WakeRecord{ID: wake.ID, Kind: wake.Kind, Target: wake.Target, At: wake.At, Every: wake.Every}
		return nil
	})
}

// Unschedule cancels a recorded wake.
func (d *Driver) Unschedule(ctx context.Context, environment drivers.EnvironmentRef, wakeID string) error {
	return d.changeEnvironment(environment, func(_ *Snapshot, held *EnvironmentRecord) error {
		recorded, found := held.Wakes[wakeID]
		if !found {
			return ErrUnknownWake
		}
		if err := d.cfg.Scheduler.Cancel(ctx, wakes.Wake{Kind: wakes.KindRoute, Name: wakeID, At: recorded.At}); err != nil {
			return fmt.Errorf("server driver: the wake %s was not cancelled: %w", wakeID, err)
		}
		delete(held.Wakes, wakeID)
		return nil
	})
}

// Pause applies Pause from the B7 table.
func (d *Driver) Pause(_ context.Context, environment drivers.EnvironmentRef, target drivers.Target) error {
	return d.control(environment, store.ControlPause, target)
}

// Stop applies Stop from the B7 table.
func (d *Driver) Stop(_ context.Context, environment drivers.EnvironmentRef, target drivers.Target) error {
	return d.control(environment, store.ControlStop, target)
}

// EmergencyStop applies Emergency stop from the B7 table.
func (d *Driver) EmergencyStop(_ context.Context, environment drivers.EnvironmentRef) error {
	return d.control(environment, store.ControlEmergencyStop, drivers.Target{})
}

func reason(target drivers.Target) string {
	parts := []string{"asked through the server driver"}
	if target.Agent != "" {
		parts = append(parts, "for the agent "+target.Agent)
	}
	if target.Run != "" {
		parts = append(parts, "for the run "+target.Run)
	}
	return strings.Join(parts, ", ")
}

func (d *Driver) control(environment drivers.EnvironmentRef, action string, target drivers.Target) error {
	if _, err := d.environment(environment); err != nil {
		return err
	}
	if d.cfg.Controls == nil {
		return drivers.ErrNotSupported
	}
	_, err := d.cfg.Controls.Apply(controls.Request{Action: action, Who: d.cfg.Who, Reason: reason(target), Revision: -1})
	if err == nil || errors.Is(err, controls.ErrUnsettled) {
		return nil
	}
	return fmt.Errorf("server driver: %w", err)
}
