package driver

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
)

// latestVersion is the unpublished version every function has, which no release is kept in.
const latestVersion = "$LATEST"

// Recovery is the sentence a refused rollback ends with: the way back when nothing is kept.
const Recovery = "redeploy the earlier commit with baori deploy, which builds, pushes and signs the image again"

// ErrNothingKept refuses a rollback when no earlier release is kept.
var ErrNothingKept = fmt.Errorf("%w: no earlier release is kept to roll back to, so %s",
	drivers.ErrNotSupported, Recovery)

// ErrNotHeld refuses a rollback to a digest no published version of the function holds.
var ErrNotHeld = fmt.Errorf("%w: no kept version of the function holds that image, so %s",
	drivers.ErrNotSupported, Recovery)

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
		if held.Version != current && held.Version != latestVersion && slices.Contains(pinned, held.Description) {
			if err := functions.Point(ctx, n.function(), held.Version); err != nil {
				return drivers.Release{}, err
			}
			return drivers.Release{Digest: held.Description, Kept: []string{}}, nil
		}
	}
	return drivers.Release{}, ErrNothingKept
}

// RollbackTo points the live alias at the kept version that holds digest, the version a verified release record
// names, and gives that release. It deletes nothing and changes nothing when the alias already points there, so a
// rerun gives the same release.
func (d *Driver) RollbackTo(
	ctx context.Context, environment drivers.EnvironmentRef, digest string,
) (drivers.Release, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Release{}, err
	}
	functions := d.functions(n)
	versions, err := functions.Versions(ctx, n.function())
	if err != nil {
		return drivers.Release{}, err
	}
	at := slices.IndexFunc(versions, func(held lambda.Version) bool {
		return digest != "" && held.Description == digest && held.Version != latestVersion
	})
	if at < 0 {
		return drivers.Release{}, ErrNotHeld
	}
	current, err := functions.Pointed(ctx, n.function())
	if err != nil {
		return drivers.Release{}, err
	}
	if current != versions[at].Version {
		if err := functions.Point(ctx, n.function(), versions[at].Version); err != nil {
			return drivers.Release{}, err
		}
	}
	return drivers.Release{Digest: digest, Kept: []string{}}, nil
}

func number(version string) int {
	n, err := strconv.Atoi(version)
	if err != nil {
		return -1
	}
	return n
}
