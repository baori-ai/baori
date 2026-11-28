package digitalocean

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// ErrWake refuses a wake the driver cannot arm.
var ErrWake = fmt.Errorf("%w: the wake is refused", drivers.ErrNotSupported)

// ErrAlwaysOn says Sleep and Wake have nothing to do: App Platform keeps one instance running.
var ErrAlwaysOn = fmt.Errorf("%w: one App Platform instance always runs and the database never sleeps",
	drivers.ErrNotSupported)

// Wake is not supported: the app is always running, and no call can start an App Platform job on demand.
func (d *Driver) Wake(context.Context, drivers.EnvironmentRef) error { return ErrAlwaysOn }

// Sleep is not supported: App Platform has no scale to zero on this plan, and a Managed PostgreSQL cluster cannot be
// paused.
func (d *Driver) Sleep(context.Context, drivers.EnvironmentRef) error { return ErrAlwaysOn }

// Pause of one agent or run is a B7 control the runtime console applies in the run database, so the driver has no
// cloud lever for it.
func (d *Driver) Pause(context.Context, drivers.EnvironmentRef, drivers.Target) error {
	return drivers.ErrNotSupported
}

// Stop of one agent or run is a B7 control the runtime console applies in the run database, as Pause is.
func (d *Driver) Stop(context.Context, drivers.EnvironmentRef, drivers.Target) error {
	return drivers.ErrNotSupported
}

// Schedule arms the wake through the scheduler the driver was given, wakes.Inside unless another is set: the app's one
// instance always runs, so the guard's own loop fires due wakes, and no App Platform job or cloud schedule is made.
func (d *Driver) Schedule(ctx context.Context, environment drivers.EnvironmentRef, wake drivers.Wake) error {
	if _, err := namesOf(environment); err != nil {
		return err
	}
	armed := wakes.Wake{Kind: wakes.KindSweep, Name: wake.ID, At: wake.At}
	if strings.HasPrefix(wake.ID, wakes.RoutePrefix) {
		armed.Kind = wakes.KindRoute
	}
	switch wake.Kind {
	case drivers.WakeOnce:
		return d.cfg.Scheduler.Once(ctx, armed)
	case drivers.WakeEvery:
		if wake.Every < time.Minute || wake.Every%time.Minute != 0 {
			return fmt.Errorf("%w: a repeating wake repeats every whole number of minutes", ErrWake)
		}
		cadence := entries.Schedule{Cadence: "everyMinutes", Every: int(wake.Every / time.Minute), Zone: "UTC"}
		return d.cfg.Scheduler.Repeat(ctx, armed, cadence)
	}
	return fmt.Errorf("%w: its kind is once or every, found %q", ErrWake, wake.Kind)
}

// Unschedule cancels the wake; one already gone counts as cancelled.
func (d *Driver) Unschedule(ctx context.Context, environment drivers.EnvironmentRef, wakeID string) error {
	if _, err := namesOf(environment); err != nil {
		return err
	}
	return d.cfg.Scheduler.Cancel(ctx, wakes.Wake{Name: wakeID})
}

// EmergencyStop puts the app in maintenance mode, so DigitalOcean's edge answers every call with its offline page and
// none reaches the runtime. The instance itself keeps running, so a run already going and the guard's own wakes carry
// on until the runtime's controls stop them. A deploy leaves maintenance mode on; applying scaling turns it off.
func (d *Driver) EmergencyStop(ctx context.Context, environment drivers.EnvironmentRef) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	held, err := d.mustApp(ctx, n)
	if err != nil {
		return err
	}
	spec := maps.Clone(held.Spec)
	spec["maintenance"] = map[string]any{"enabled": true}
	return d.update(ctx, held.ID, spec)
}
