package digitalocean

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

const appURN = "do:app:"

// Remove stops what runs by deleting the app, and keeps every piece of data: the Managed PostgreSQL cluster, which is
// the run database and the front desk table, and the container registry. The driver sends no call that deletes a
// database or a registry. It refuses, touching nothing, while a run still pins a release, since an app's deployments
// go with it.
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
		return drivers.Removed{}, fmt.Errorf("%w: %s", drivers.ErrPinned, strings.Join(pinned, ", "))
	}
	tags, err := d.tagsOf(ctx, n.place)
	if err != nil {
		return drivers.Removed{}, err
	}
	removed := drivers.Removed{Stopped: []drivers.Item{}, KeptData: []drivers.Item{}}
	held, found, err := d.findApp(ctx, n.app())
	if err != nil {
		return removed, err
	}
	if found {
		err := d.send(ctx, http.MethodDelete, "/v2/apps/"+held.ID, nil, nil)
		if err != nil && !missing(err) {
			return removed, fmt.Errorf("stopping the app %s: %w", n.app(), err)
		}
		removed.Stopped = append(removed.Stopped, drivers.Item{Kind: "app", ID: appURN + held.ID, Tags: maps.Clone(tags)})
	}
	database, err := d.findDatabase(ctx, n.database())
	if database.ID != "" {
		removed.KeptData = append(removed.KeptData,
			drivers.Item{Kind: "dbaas", ID: databaseURN + database.ID, Tags: maps.Clone(tags)})
	}
	return removed, err
}
