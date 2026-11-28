package digitalocean

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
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
