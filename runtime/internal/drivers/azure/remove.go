package azure

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

const parkedCadence = "0 0 31 2 *"

// ErrNotStopped says Remove could not stop every running piece; the error names each piece and why. Running Remove
// again stops what is left, since a piece already gone counts as stopped.
var ErrNotStopped = errors.New("the Azure environment was not fully removed")

// Pause of one agent or run is a B7 control the runtime console applies in the run database; the driver has no cloud
// lever that narrow, so it answers ErrNotSupported.
func (d *Driver) Pause(context.Context, drivers.EnvironmentRef, drivers.Target) error {
	return drivers.ErrNotSupported
}

// Stop of one agent or run is a B7 control the runtime console applies in the run database, as Pause is.
func (d *Driver) Stop(context.Context, drivers.EnvironmentRef, drivers.Target) error {
	return drivers.ErrNotSupported
}

// EmergencyStop deactivates every active revision of the app and parks the due job on a date that never comes, so
// nothing starts again until a deploy or Ensure puts a revision and the cadence back. Nothing is deleted.
func (d *Driver) EmergencyStop(ctx context.Context, environment drivers.EnvironmentRef) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	all, err := d.revisions(ctx, n)
	if err != nil {
		return err
	}
	for _, one := range all {
		if one.Active {
			if err := d.deactivate(ctx, n, one.Name); err != nil {
				return err
			}
		}
	}
	return d.patchJob(ctx, n, n.dueJob(), func(state jobState) {
		state.Properties.Configuration["scheduleTriggerConfig"] = map[string]any{
			keyCron: parkedCadence, keyParallelism: jobParallelism, keyCompletion: 1,
		}
	})
}

// Remove stops what runs, the app and its two jobs, and keeps every piece of data: the database server, which holds
// the run database and the front desk table, and the registry with its images. It tries every piece even when one
// fails, and then returns what it stopped and kept with an error matching ErrNotStopped that names each piece it could
// not stop. It refuses, touching nothing, while a run still pins an image, since the app's revisions go with it.
func (d *Driver) Remove(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Removed, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Removed{}, err
	}
	pinned, err := d.cfg.Pinned(ctx, environment)
	if err != nil {
		return drivers.Removed{}, err
	}
	if len(pinned) > 0 {
		listed := strings.Join(slices.Sorted(slices.Values(pinned)), ", ")
		return drivers.Removed{}, fmt.Errorf("%w: %s", drivers.ErrPinned, listed)
	}
	removed := drivers.Removed{KeptData: []drivers.Item{
		{Kind: "Microsoft.DBforPostgreSQL/flexibleServers", ID: n.serverPath()},
		{
			Kind: "Microsoft.ContainerRegistry/registries",
			ID:   n.path("Microsoft.ContainerRegistry", "registries", n.registry()),
		},
	}}
	failed := []error{}
	for _, piece := range []drivers.Item{
		{Kind: "Microsoft.App/jobs", ID: n.jobPath(n.dueJob())},
		{Kind: "Microsoft.App/jobs", ID: n.jobPath(n.runJob())},
		{Kind: "Microsoft.App/containerApps", ID: n.appPath()},
	} {
		if err := d.stop(ctx, piece); err != nil {
			failed = append(failed, fmt.Errorf("stopping %s %s: %w", piece.Kind, piece.ID, err))
			continue
		}
		removed.Stopped = append(removed.Stopped, piece)
	}
	if len(failed) > 0 {
		return removed, fmt.Errorf("%w: %s: %w", ErrNotStopped, n.env, errors.Join(failed...))
	}
	return removed, nil
}

func (d *Driver) stop(ctx context.Context, piece drivers.Item) error {
	_, err := d.send(ctx, rest.Request{Method: http.MethodDelete, Path: piece.ID, Query: query(versionApp)})
	if rest.IsStatus(err, http.StatusNotFound) {
		return nil
	}
	return err
}
