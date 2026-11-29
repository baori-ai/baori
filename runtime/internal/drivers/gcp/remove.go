package gcp

import (
	"context"
	"errors"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

// Pause of one agent or run is a B7 control the runtime console applies in the run database; Google Cloud has no
// lever that narrow, so it answers ErrNotSupported and leaves the control to the console.
func (d *Driver) Pause(context.Context, drivers.EnvironmentRef, drivers.Target) error {
	return drivers.ErrNotSupported
}

// Stop of one agent or run is a B7 control the runtime console applies in the run database, as Pause is.
func (d *Driver) Stop(context.Context, drivers.EnvironmentRef, drivers.Target) error {
	return drivers.ErrNotSupported
}

func (d *Driver) shut(ctx context.Context, n names) error {
	closed := d.update(ctx, n, ingressOf(ingressNone))
	paused := d.tickAction(ctx, n, "pause")
	if rest.IsStatus(paused, http.StatusNotFound) {
		paused = nil
	}
	return errors.Join(closed, paused)
}

// EmergencyStop closes the service to all traffic and pauses the tick job, so no request, wake or job starts a copy
// until Wake opens it again. The database keeps running, and nothing is deleted.
func (d *Driver) EmergencyStop(ctx context.Context, environment drivers.EnvironmentRef) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	return d.shut(ctx, n)
}

// Remove stops what runs, the service's traffic and the tick job, and deletes nothing: the Cloud SQL instance and
// the Artifact Registry repository with its images stay, listed as the data kept, and stay in the inventory.
func (d *Driver) Remove(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Removed, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Removed{}, err
	}
	service, err := d.readService(ctx, n)
	if err != nil {
		return drivers.Removed{}, err
	}
	if err := d.shut(ctx, n); err != nil {
		return drivers.Removed{}, err
	}
	tags := labelsIn(service)
	return drivers.Removed{
		Stopped: []drivers.Item{
			{Kind: KindService, ID: n.env, Tags: tags},
			{Kind: KindTick, ID: last(n.tick()), Tags: tags},
		},
		KeptData: []drivers.Item{
			{Kind: KindDatabase, ID: n.database(), Tags: tags},
			{Kind: KindRepository, ID: RepositoryID, Tags: tags},
		},
	}, nil
}
