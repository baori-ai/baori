package digitalocean

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// The health codes.
const (
	HealthLive        = "live"
	HealthDeploying   = "deploying"
	HealthNotDeployed = "not-deployed"
	HealthStopped     = "stopped"
	HealthMissing     = "missing"
)

// ApplyScaling sets the instance size to the smallest that holds MemoryMB and lifts maintenance mode, which an
// emergency stop set. Lanes, Reserved and SleepAfter change nothing: one instance always runs and keeps its own lanes,
// so nothing is reserved or put to sleep.
func (d *Driver) ApplyScaling(ctx context.Context, environment drivers.EnvironmentRef,
	scaling drivers.Scaling,
) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	size, err := sizeFor(scaling)
	if err != nil {
		return err
	}
	held, err := d.mustApp(ctx, n)
	if err != nil {
		return err
	}
	spec, err := withService(held.Spec, func(service map[string]any) {
		if scaling.MemoryMB > 0 {
			service["instance_size_slug"] = size.slug
		}
	})
	if err != nil {
		return err
	}
	_, stopped := spec["maintenance"]
	if scaling.MemoryMB == 0 && !stopped {
		return nil
	}
	spec = maps.Clone(spec)
	delete(spec, "maintenance")
	return d.update(ctx, held.ID, spec)
}

func sizeFor(scaling drivers.Scaling) (instance, error) {
	if scaling.Lanes < 0 || scaling.Reserved < 0 || scaling.MemoryMB < 0 ||
		(scaling.Lanes > 0 && scaling.Reserved > scaling.Lanes) {
		return instance{}, fmt.Errorf("%w: lanes %d, reserved %d and memory %d MB must be zero or more, with no more "+
			"reserved than lanes", ErrScaling, scaling.Lanes, scaling.Reserved, scaling.MemoryMB)
	}
	size, found := instanceFor(scaling.MemoryMB, defaultSize)
	if !found {
		return instance{}, fmt.Errorf("%w: no App Platform size holds %d MB", ErrScaling, scaling.MemoryMB)
	}
	return size, nil
}

// Health reads the app and its active deployment, which wakes nothing.
func (d *Driver) Health(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Health, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Health{}, err
	}
	held, found, err := d.findApp(ctx, n.app())
	if err != nil || !found {
		return drivers.Health{Code: HealthMissing}, err
	}
	switch {
	case held.Spec["maintenance"] != nil:
		return drivers.Health{Code: HealthStopped, LastSeen: d.now()}, nil
	case held.Active != nil:
		return drivers.Health{Code: HealthLive, LastSeen: d.now()}, nil
	case held.building() != "":
		return drivers.Health{Code: HealthDeploying}, nil
	}
	return drivers.Health{Code: HealthNotDeployed}, nil
}

// Metrics reads the instance's size and count from the app's spec, and its last CPU and memory use from the monitoring
// API (the scope monitoring:read). DigitalOcean has no request count, so the runtime counts requests itself.
func (d *Driver) Metrics(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Metrics, error) {
	n, err := namesOf(environment)
	if err != nil {
		return nil, err
	}
	held, found, err := d.findApp(ctx, n.app())
	if err != nil || !found {
		return drivers.Metrics{}, err
	}
	out := drivers.Metrics{"instance_count": 1}
	if size, found := instanceFor(0, d.sizeOf(held)); found {
		out["memory_mb"] = float64(size.memoryMB)
	}
	for _, name := range []string{"cpu_percentage", "memory_percentage"} {
		value, err := d.reading(ctx, held.ID, name)
		if err != nil {
			return nil, err
		}
		out[name] = value
	}
	return out, nil
}

func (d *Driver) sizeOf(held app) string {
	services, _ := held.Spec["services"].([]any)
	for _, one := range services {
		if service, _ := one.(map[string]any); service["name"] == serviceName {
			return fmt.Sprint(service["instance_size_slug"])
		}
	}
	return d.size()
}

// reading is the average over the app's instances of the last value of one monitoring series in the last ten minutes.
func (d *Driver) reading(ctx context.Context, appID, name string) (float64, error) {
	ends := d.now()
	query := url.Values{
		"app_id": {appID}, "start": {strconv.FormatInt(ends.Add(-10*time.Minute).Unix(), 10)},
		"end": {strconv.FormatInt(ends.Unix(), 10)},
	}
	var answer struct {
		Data struct {
			Result []struct {
				Values [][2]any `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := d.getWith(ctx, "/v2/monitoring/metrics/apps/"+name, query, &answer); err != nil {
		return 0, err
	}
	total, seen := 0.0, 0
	for _, series := range answer.Data.Result {
		if len(series.Values) == 0 {
			continue
		}
		last, _ := series.Values[len(series.Values)-1][1].(string)
		value, err := strconv.ParseFloat(last, 64)
		if err != nil {
			continue
		}
		total, seen = total+value, seen+1
	}
	if seen == 0 {
		return 0, nil
	}
	return total / float64(seen), nil
}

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
