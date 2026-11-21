package server

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

const shortDigest = 12

func short(digest string) string {
	hex := digest[len("sha256:"):]
	return hex[:shortDigest]
}

func (d *Driver) spec(held EnvironmentRecord, digest string) egret.ContainerSpec {
	return egret.ContainerSpec{
		Project: d.cfg.Project, Name: held.ID + "-" + short(digest), Dir: d.cfg.Dir,
		Image: held.Repository + "@" + digest,
	}
}

func tags(location LocationRecord, held EnvironmentRecord, extra map[string]string) map[string]string {
	out := map[string]string{TagDriver: "server", TagEnvironment: held.ID}
	maps.Copy(out, held.Tags)
	maps.Copy(out, location.Tags)
	maps.Copy(out, extra)
	return out
}

func (d *Driver) container(location LocationRecord, held EnvironmentRecord, digest string) drivers.Item {
	return drivers.Item{Kind: KindContainer, ID: d.spec(held, digest).Name, Tags: tags(location, held,
		map[string]string{TagRelease: short(digest), TagDigest: digest})}
}

func (d *Driver) data(location LocationRecord, held EnvironmentRecord) []drivers.Item {
	items := []drivers.Item{{Kind: KindRunDatabase, ID: held.ID + "-run-database", Tags: tags(location, held, nil)}}
	for _, volume := range d.cfg.Volumes {
		items = append(items, drivers.Item{Kind: KindVolume, ID: held.ID + "-" + volume, Tags: tags(location, held, nil)})
	}
	return items
}

func (d *Driver) running(location LocationRecord, held EnvironmentRecord) []drivers.Item {
	items := []drivers.Item{}
	for _, digest := range append(slices.Clone(held.Kept), held.Current) {
		if digest != "" {
			items = append(items, d.container(location, held, digest))
		}
	}
	return items
}

// Inventory lists everything the driver made in a location by tags: containers, the run database, data volumes and
// scheduled wakes. Data stays listed after Remove, because Remove never deletes it.
func (d *Driver) Inventory(_ context.Context, ref drivers.LocationRef) ([]drivers.Item, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := d.cfg.State.Load()
	if err != nil {
		return nil, err
	}
	location, found := s.Locations[ref.ID]
	if !found {
		return nil, ErrUnknownLocation
	}
	items := []drivers.Item{}
	for _, id := range slices.Sorted(maps.Keys(s.Environments)) {
		held := s.Environments[id]
		if held.Location != ref.ID {
			continue
		}
		items = append(items, d.running(location, held)...)
		items = append(items, d.data(location, held)...)
		for _, wake := range slices.Sorted(maps.Keys(held.Wakes)) {
			items = append(items, drivers.Item{Kind: KindWake, ID: wake, Tags: tags(location, held, nil)})
		}
	}
	return items, nil
}

// Remove stops every container of the environment and never deletes data: the run database and the data volumes are
// kept and listed.
func (d *Driver) Remove(_ context.Context, environment drivers.EnvironmentRef) (drivers.Removed, error) {
	removed := drivers.Removed{}
	err := d.changeEnvironment(environment, func(s *Snapshot, held *EnvironmentRecord) error {
		location := s.Locations[held.Location]
		for _, item := range d.running(location, *held) {
			digest := item.Tags[TagDigest]
			if err := d.cfg.Engine.Stop(d.spec(*held, digest)); err != nil {
				return fmt.Errorf("server driver: the container engine refused to stop %s: %w", item.ID, err)
			}
			removed.Stopped = append(removed.Stopped, item)
			held.Kept = slices.DeleteFunc(held.Kept, func(kept string) bool { return kept == digest })
		}
		removed.KeptData = d.data(location, *held)
		held.Current, held.Awake = "", false
		return nil
	})
	return removed, err
}

func (d *Driver) change(apply func(s *Snapshot) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := d.cfg.State.Load()
	if err != nil {
		return err
	}
	if err := apply(&s); err != nil {
		return err
	}
	return d.cfg.State.Save(s)
}

func (d *Driver) changeEnvironment(ref drivers.EnvironmentRef,
	apply func(s *Snapshot, held *EnvironmentRecord) error,
) error {
	return d.change(func(s *Snapshot) error {
		held, found := s.Environments[ref.ID]
		if !found {
			return ErrUnknownEnvironment
		}
		if err := apply(s, &held); err != nil {
			return err
		}
		s.Environments[ref.ID] = held
		return nil
	})
}

func (d *Driver) environment(ref drivers.EnvironmentRef) (EnvironmentRecord, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := d.cfg.State.Load()
	if err != nil {
		return EnvironmentRecord{}, err
	}
	held, found := s.Environments[ref.ID]
	if !found {
		return EnvironmentRecord{}, ErrUnknownEnvironment
	}
	return held, nil
}
