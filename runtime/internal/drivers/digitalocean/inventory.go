package digitalocean

import (
	"context"
	"encoding/json"
	"maps"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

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
