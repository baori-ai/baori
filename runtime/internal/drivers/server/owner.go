package server

import (
	"context"
	"maps"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
)

var _ drivers.OwnerChecker = (*Driver)(nil)

// environmentID names an environment on the server: the company and name, and for a named application the digest every
// driver's id ends with, so two applications of one company never share one.
func environmentID(location drivers.LocationRef, environment drivers.Environment) string {
	plain := slug(environment.Company, environment.Name)
	if environment.Application == "" {
		return plain
	}
	id := drivercommon.EnvironmentID(location, environment, 0)
	return plain + id[strings.LastIndex(id, "-"):]
}

// CheckOwner reads whose the environment is, and changes nothing.
func (d *Driver) CheckOwner(_ context.Context, location drivers.Location, environment drivers.Environment) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := d.cfg.State.Load()
	if err != nil {
		return err
	}
	_, err = owned(s, drivers.LocationRef{ID: locationID(location)}, environment)
	return err
}

func owned(s Snapshot, location drivers.LocationRef, environment drivers.Environment) (drivercommon.Settled, error) {
	items := make([]drivers.Item, 0, len(s.Environments))
	for id, held := range s.Environments {
		tags := maps.Clone(held.Tags)
		if tags == nil {
			tags = map[string]string{}
		}
		tags[drivercommon.TagEnvironment] = id
		items = append(items, drivers.Item{Kind: KindContainer, ID: id, Tags: tags})
	}
	return drivercommon.Settle(items, environment, func(one drivers.Environment) string {
		return environmentID(location, one)
	})
}

// ownedTags are the tags an attach gives, with the owner's tags beside them.
func ownedTags(environment drivers.Environment) map[string]string {
	tags := maps.Clone(environment.Tags)
	if tags == nil {
		tags = map[string]string{}
	}
	maps.Copy(tags, drivercommon.OwnerTags(environment))
	return tags
}
