package driver

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
)

// rollbackWindow is how many of the newest published versions keep their image for a rollback.
const rollbackWindow = 10

// Images says for each image the environment published a version for, newest first, what still needs it: the live
// version, a waiting run, or a rollback, whose window is the newest 10 published versions and the approved releases. It
// reads the function and its own guard, never the registry. When the pins or the approved releases could not be read in
// full, or a waiting run names no release, no image is called safe.
func (d *Driver) Images(
	ctx context.Context, environment drivers.EnvironmentRef, approved []string,
) ([]drivers.Image, error) {
	n, err := namesOf(environment)
	if err != nil {
		return nil, err
	}
	functions := d.functions(n)
	versions, err := functions.Versions(ctx, n.function())
	live, unread := functions.Pointed(ctx, n.function())
	if err = errors.Join(err, unread); err != nil {
		return nil, err
	}
	waiting, known := d.waitingOn(ctx, environment)
	free := drivers.NeededUnknown
	if known && approved != nil {
		free = ""
	}
	needs := func(at int, held lambda.Version) string {
		switch {
		case held.Version == live:
			return drivers.NeededLive
		case slices.Contains(waiting, held.Description):
			return drivers.NeededRun
		case at < rollbackWindow || slices.Contains(approved, held.Description):
			return drivers.NeededRollback
		}
		return free
	}
	images := []drivers.Image{}
	for i, held := range published(versions) {
		images = append(images, drivers.Image{Digest: held.Description, Needed: needs(i, held)})
	}
	return images, nil
}

// waitingOn gives the releases waiting runs need, and whether that is all of them.
func (d *Driver) waitingOn(ctx context.Context, environment drivers.EnvironmentRef) ([]string, bool) {
	held, err := d.cfg.Pinned(ctx, environment)
	digests := []string{}
	for _, one := range held.Releases {
		digests = append(digests, string(one.ReleaseDigest))
	}
	return digests, err == nil && !held.More && (held.Unrecorded == nil || held.Unrecorded.Runs == 0)
}

// published gives the published versions, newest first.
func published(versions []lambda.Version) []lambda.Version {
	found := slices.DeleteFunc(slices.Clone(versions), func(one lambda.Version) bool {
		return one.Version == latestVersion
	})
	slices.SortStableFunc(found, func(a, b lambda.Version) int {
		first, _ := strconv.Atoi(a.Version)
		second, _ := strconv.Atoi(b.Version)
		return cmp.Compare(second, first)
	})
	return found
}
