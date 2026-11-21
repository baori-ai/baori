package server

import (
	"context"
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// Pins tells which digests runs of an environment still pin.
type Pins interface {
	Pinned(ctx context.Context, environment drivers.EnvironmentRef) ([]string, error)
}

// NonePinned is no run pinning anything.
type NonePinned struct{}

// Pinned gives none.
func (NonePinned) Pinned(context.Context, drivers.EnvironmentRef) ([]string, error) { return nil, nil }

// KeepAll treats every earlier release as pinned, for a place that does not yet know which release each run pins: it
// stops nothing on a deploy.
type KeepAll struct{}

// Pinned gives the marker that keeps every release.
func (KeepAll) Pinned(context.Context, drivers.EnvironmentRef) ([]string, error) {
	return []string{keepAll}, nil
}

const keepAll = "*"

// FrontDoor moves an environment's traffic to a release.
type FrontDoor interface {
	Point(ctx context.Context, environment drivers.EnvironmentRef, digest string) error
}

// Recorded is a front door that only the driver's state records, for a server whose front door follows the running
// container.
type Recorded struct{}

// Point records nothing beyond the driver's state.
func (Recorded) Point(context.Context, drivers.EnvironmentRef, string) error { return nil }

// Migrator moves the run database forward for a release, before that release takes traffic.
type Migrator interface {
	Migrate(ctx context.Context, environment drivers.EnvironmentRef, digest string) error
}

func (d *Driver) check(image drivers.ImageRef) error {
	return imagesig.CheckImage(d.cfg.Key, image.Repository, image.Digest, image.Payload, image.Signature)
}

// Deploy checks the image first, then migrates the run database, starts the new release and only then moves the front
// door to it. Earlier releases a run pins are kept running and the rest are stopped; when the pins cannot be read,
// every earlier release is kept. Deploying the running release again changes nothing, so a rerun is safe.
func (d *Driver) Deploy(ctx context.Context, environment drivers.EnvironmentRef,
	image drivers.ImageRef,
) (drivers.Release, error) {
	if err := d.check(image); err != nil {
		return drivers.Release{}, fmt.Errorf("server driver: deploy refused before any change: %w", err)
	}
	release := drivers.Release{Digest: image.Digest}
	err := d.changeEnvironment(environment, func(_ *Snapshot, held *EnvironmentRecord) error {
		if held.Current != image.Digest {
			if err := d.roll(ctx, environment, held, image); err != nil {
				return err
			}
		}
		release.Kept = slices.Clone(held.Kept)
		return nil
	})
	if err == nil {
		d.cfg.Log.Info("deployed", "environment", environment.ID, "digest", image.Digest, "kept", len(release.Kept))
	}
	return release, err
}

func (d *Driver) roll(ctx context.Context, environment drivers.EnvironmentRef, held *EnvironmentRecord,
	image drivers.ImageRef,
) error {
	if d.cfg.Migrate != nil {
		if err := d.cfg.Migrate.Migrate(ctx, environment, image.Digest); err != nil {
			return fmt.Errorf("server driver: the run database did not migrate, nothing else changed: %w", err)
		}
	}
	held.Repository, _, _ = imagesig.ParseRef(image.Repository + "@" + image.Digest)
	if !slices.Contains(held.Kept, image.Digest) {
		if err := d.cfg.Engine.Start(d.spec(*held, image.Digest)); err != nil {
			return fmt.Errorf("server driver: the new release did not start, traffic stays: %w", err)
		}
	}
	earlier := append(slices.Clone(held.Kept), held.Current)
	if err := d.point(ctx, environment, held, image.Digest); err != nil {
		return err
	}
	held.Kept = d.keep(ctx, environment, *held, earlier, image.Digest)
	return nil
}

func (d *Driver) point(ctx context.Context, environment drivers.EnvironmentRef, held *EnvironmentRecord,
	digest string,
) error {
	if err := d.cfg.Door.Point(ctx, environment, digest); err != nil {
		return fmt.Errorf("server driver: the front door did not move, traffic stays: %w", err)
	}
	held.Current, held.Awake, held.LastSeen = digest, true, d.cfg.Clock()
	return nil
}

func (d *Driver) keep(ctx context.Context, environment drivers.EnvironmentRef, held EnvironmentRecord,
	earlier []string, current string,
) []string {
	pinned, err := d.cfg.Pins.Pinned(ctx, environment)
	if err != nil {
		d.cfg.Log.Warn("the pinned releases are not readable, so every earlier release is kept", "error", err)
		pinned = []string{keepAll}
	}
	kept := []string{}
	for _, digest := range earlier {
		if digest == "" || digest == current || slices.Contains(kept, digest) {
			continue
		}
		if slices.Contains(pinned, digest) || slices.Contains(pinned, keepAll) {
			kept = append(kept, digest)
			continue
		}
		if err := d.cfg.Engine.Stop(d.spec(held, digest)); err != nil {
			kept = append(kept, digest)
		}
	}
	return kept
}

// Rollback moves the front door back to the newest kept release, which never stopped, and deletes nothing. The
// release it leaves is kept until the next deploy finds no run pinning it.
func (d *Driver) Rollback(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Release, error) {
	release := drivers.Release{}
	err := d.changeEnvironment(environment, func(_ *Snapshot, held *EnvironmentRecord) error {
		if len(held.Kept) == 0 {
			return ErrNothingKept
		}
		target := held.Kept[len(held.Kept)-1]
		left := held.Current
		if err := d.point(ctx, environment, held, target); err != nil {
			return err
		}
		held.Kept = append(slices.DeleteFunc(held.Kept, func(digest string) bool { return digest == target }), left)
		release = drivers.Release{Digest: target, Kept: slices.Clone(held.Kept)}
		return nil
	})
	return release, err
}

// Current is the digest behind the environment's front door, or none.
func (d *Driver) Current(environment drivers.EnvironmentRef) string {
	held, _ := d.environment(environment)
	return held.Current
}
