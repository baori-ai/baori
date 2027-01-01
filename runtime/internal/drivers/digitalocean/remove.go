package digitalocean

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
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
	if err := drivercommon.Unpinned(ctx, d.cfg.Pinned, environment); err != nil {
		return drivers.Removed{}, err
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
		removed.Stopped = append(removed.Stopped, drivers.Item{Kind: kindApp, ID: appURN + held.ID, Tags: maps.Clone(tags)})
	}
	database, err := d.findDatabase(ctx, n.database())
	if database.ID != "" {
		removed.KeptData = append(removed.KeptData,
			drivers.Item{Kind: kindDatabase, ID: databaseURN + database.ID, Tags: maps.Clone(tags)})
	}
	return removed, err
}

// Inventory lists everything in the location's DigitalOcean Project by its resource names (URNs such as do:app:<id>
// and do:dbaas:<id>), since an app cannot be tagged. Every item carries the location's tags, which the project's
// description keeps.
func (d *Driver) Inventory(ctx context.Context, location drivers.LocationRef) ([]drivers.Item, error) {
	where, err := placeOf(location)
	if err != nil {
		return nil, err
	}
	tags, err := d.tagsOf(ctx, where)
	if err != nil {
		return nil, err
	}
	items := []drivers.Item{}
	err = d.each(ctx, "/v2/projects/"+where.project+"/resources", "resources", func(raw json.RawMessage) error {
		var resource struct {
			URN string `json:"urn"`
		}
		if err := json.Unmarshal(raw, &resource); err != nil {
			return err
		}
		items = append(items, drivers.Item{Kind: kindOf(resource.URN), ID: resource.URN, Tags: maps.Clone(tags)})
		return nil
	})
	return items, err
}

// kindOf is the kind of a resource from its URN: app for do:app:<id>, dbaas for do:dbaas:<id>.
func kindOf(urn string) string {
	parts := strings.SplitN(urn, ":", 3)
	if len(parts) < 3 {
		return "unknown"
	}
	return parts[1]
}
