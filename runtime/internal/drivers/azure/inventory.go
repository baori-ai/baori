package azure

import (
	"context"
	"maps"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

const versionResources = "2021-04-01"

// The codes Health gives.
const (
	HealthLive        = "live"
	HealthNotDeployed = "not-deployed"
	HealthMissing     = "missing"
	HealthFailed      = "failed"
)

// Inventory lists every resource in the location's resource group that this driver tagged. It lists the group and
// filters by tag here rather than asking Azure to filter, since Azure leaves a filtered resource's tags out of the
// answer.
func (d *Driver) Inventory(ctx context.Context, location drivers.LocationRef) ([]drivers.Item, error) {
	where, err := placeOf(location)
	if err != nil {
		return nil, err
	}
	items := []drivers.Item{}
	first := rest.Request{
		Method: http.MethodGet, Query: query(versionResources),
		Path: "/subscriptions/" + where.subscription + "/resourceGroups/" + where.group() + "/resources",
	}
	err = d.arm().Pages(ctx, first, func(answer rest.Answer) (*rest.Request, error) {
		var page struct {
			Value []struct {
				ID   string            `json:"id"`
				Type string            `json:"type"`
				Tags map[string]string `json:"tags"`
			} `json:"value"`
			NextLink string `json:"nextLink"`
		}
		if err := answer.Decode(&page); err != nil {
			return nil, err
		}
		for _, one := range page.Value {
			if one.Tags[TagManaged] == statusOK {
				items = append(items, drivers.Item{Kind: one.Type, ID: one.ID, Tags: one.Tags})
			}
		}
		if page.NextLink == "" {
			return nil, nil
		}
		return &rest.Request{Method: http.MethodGet, Path: page.NextLink}, nil
	})
	return items, err
}

// Health reads the app and the revision serving traffic without starting anything, so nothing wakes.
func (d *Driver) Health(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Health, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Health{}, err
	}
	state, _, err := d.readApp(ctx, n)
	if rest.IsStatus(err, http.StatusNotFound) {
		return drivers.Health{Code: HealthMissing}, nil
	}
	if err != nil {
		return drivers.Health{}, err
	}
	if state.Properties.State == "Failed" {
		return drivers.Health{Code: HealthFailed}, nil
	}
	serving, err := d.serving(ctx, n)
	if err != nil {
		return drivers.Health{}, err
	}
	if serving.Digest == "" {
		return drivers.Health{Code: HealthNotDeployed}, nil
	}
	return drivers.Health{Code: HealthLive, LastSeen: d.now()}, nil
}

// Metrics reads the app's settings and its revisions as numbers, without starting anything: the active revisions, the
// replicas running now, and the fewest and most replicas it scales between.
func (d *Driver) Metrics(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Metrics, error) {
	n, err := namesOf(environment)
	if err != nil {
		return nil, err
	}
	state, _, err := d.readApp(ctx, n)
	if err != nil {
		return nil, err
	}
	all, err := d.revisions(ctx, n)
	if err != nil {
		return nil, err
	}
	metrics := drivers.Metrics{}
	for _, one := range all {
		if one.Active {
			metrics["revisions_active"]++
		}
		metrics["replicas"] += float64(one.Replicas)
	}
	scale, _ := state.Properties.Template["scale"].(map[string]any)
	for key, name := range map[string]string{"minReplicas": "min_replicas", "maxReplicas": "max_replicas"} {
		if value, ok := scale[key].(float64); ok {
			metrics[name] = value
		}
	}
	return metrics, nil
}

var _ drivers.OwnerChecker = (*Driver)(nil)

// CheckOwner reads whose the environment is, and writes nothing.
func (d *Driver) CheckOwner(ctx context.Context, location drivers.Location, environment drivers.Environment) error {
	_, _, err := d.owned(ctx, drivers.LocationRef{ID: location.Account + ":" + location.Region}, environment)
	return err
}

// owned checks the environment's owner on the tags of the location's resources. A location that is not made yet holds
// none.
func (d *Driver) owned(ctx context.Context, location drivers.LocationRef, environment drivers.Environment) (
	drivercommon.Settled, names, error,
) {
	items, err := d.Inventory(ctx, location)
	if err != nil && !rest.IsStatus(err, http.StatusNotFound) {
		return drivercommon.Settled{}, names{}, err
	}
	settled, err := drivercommon.Settle(items, environment, func(one drivers.Environment) string {
		return EnvironmentID(location, one)
	})
	if err != nil {
		return settled, names{}, err
	}
	n, err := namesOf(drivers.EnvironmentRef{Location: location, ID: settled.ID})
	return settled, n, err
}

// claim puts the owner's tags beside the ones the environment's database server carries, when the person claimed it. A
// server not made yet is made with them.
func (d *Driver) claim(ctx context.Context, settled drivercommon.Settled) error {
	if !settled.Claim {
		return nil
	}
	for _, item := range settled.Held {
		if !strings.EqualFold(item.Kind, "Microsoft.DBforPostgreSQL/flexibleServers") {
			continue
		}
		tags := maps.Clone(item.Tags)
		maps.Copy(tags, drivercommon.OwnerTags(settled.Environment))
		_, err := d.send(ctx, rest.Request{
			Method: http.MethodPatch, Path: item.ID, Query: query(versionServer), JSON: map[string]any{keyTags: tags},
		})
		return err
	}
	return nil
}
