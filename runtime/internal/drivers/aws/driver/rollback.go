package driver

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
)

// ErrNothingKept refuses a rollback when no earlier release is kept.
var ErrNothingKept = fmt.Errorf("%w: no earlier release is kept to roll back to", drivers.ErrNotSupported)

// Current gives the image digest the live alias points at, or empty before the first deploy.
func (d *Driver) Current(ctx context.Context, environment drivers.EnvironmentRef) (string, error) {
	n, err := namesOf(environment)
	if err != nil {
		return "", err
	}
	functions := d.functions(n)
	version, err := functions.Pointed(ctx, n.function())
	if err != nil || version == "" {
		return "", err
	}
	versions, err := functions.Versions(ctx, n.function())
	return described(versions, version), err
}

func described(versions []lambda.Version, version string) string {
	for _, held := range versions {
		if held.Version == version {
			return held.Description
		}
	}
	return ""
}

// Rollback points the live alias back at the newest earlier version a run still pins, deleting nothing, and gives
// that release.
func (d *Driver) Rollback(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Release, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Release{}, err
	}
	pinned, err := d.cfg.Pinned(ctx, environment)
	if err != nil {
		return drivers.Release{}, err
	}
	functions := d.functions(n)
	current, err := functions.Pointed(ctx, n.function())
	if err != nil {
		return drivers.Release{}, err
	}
	versions, err := functions.Versions(ctx, n.function())
	if err != nil {
		return drivers.Release{}, err
	}
	slices.SortFunc(versions, func(a, b lambda.Version) int { return number(b.Version) - number(a.Version) })
	for _, held := range versions {
		if held.Version != current && held.Version != "$LATEST" && slices.Contains(pinned, held.Description) {
			if err := functions.Point(ctx, n.function(), held.Version); err != nil {
				return drivers.Release{}, err
			}
			return drivers.Release{Digest: held.Description, Kept: []string{}}, nil
		}
	}
	return drivers.Release{}, ErrNothingKept
}

func number(version string) int {
	n, err := strconv.Atoi(version)
	if err != nil {
		return -1
	}
	return n
}
