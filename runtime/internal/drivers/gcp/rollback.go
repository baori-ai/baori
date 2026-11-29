package gcp

import (
	"context"
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// Recovery is the sentence a refused rollback ends with: the way back when nothing is kept.
const Recovery = "redeploy the earlier commit with baori deploy, which builds, pushes and signs the image again"

// ErrNothingKept refuses a rollback when no earlier release is kept.
var ErrNothingKept = fmt.Errorf("%w: no earlier release is kept to roll back to, so %s",
	drivers.ErrNotSupported, Recovery)

// ErrNotHeld refuses a rollback to a digest no revision of the service holds.
var ErrNotHeld = fmt.Errorf("%w: no kept revision of the service holds that image, so %s",
	drivers.ErrNotSupported, Recovery)

func (d *Driver) serving(ctx context.Context, n names) (string, error) {
	service, err := d.readService(ctx, n)
	if err != nil {
		return "", err
	}
	best, share := "", -1.0
	statuses, _ := service["trafficStatuses"].([]any)
	for _, raw := range statuses {
		status, _ := raw.(doc)
		percent, _ := status[keyPercent].(float64)
		if name := text(status, "revision"); name != "" && percent > share {
			best, share = last(name), percent
		}
	}
	if best == "" {
		best = last(text(service, "latestReadyRevision"))
	}
	return best, nil
}

// Current gives the image digest the service sends its traffic to, or empty before the first deploy.
func (d *Driver) Current(ctx context.Context, environment drivers.EnvironmentRef) (string, error) {
	n, err := namesOf(environment)
	if err != nil {
		return "", err
	}
	name, err := d.serving(ctx, n)
	if err != nil || name == "" {
		return "", err
	}
	held, err := d.revisions(ctx, n)
	at := slices.IndexFunc(held, func(one revision) bool { return one.name == name })
	if at < 0 {
		return "", err
	}
	return digestOf(held[at].image), err
}

func pointAt(name string) func(doc) {
	return func(service doc) {
		service[keyTraffic] = []any{doc{keyType: trafficRevision, "revision": name, keyPercent: 100}}
	}
}

// Rollback sends all traffic to the newest earlier revision a run still pins, deleting nothing, and gives that
// release.
func (d *Driver) Rollback(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Release, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Release{}, err
	}
	pinned, err := d.cfg.Pinned(ctx, environment)
	if err != nil {
		return drivers.Release{}, err
	}
	current, err := d.serving(ctx, n)
	if err != nil {
		return drivers.Release{}, err
	}
	held, err := d.revisions(ctx, n)
	if err != nil {
		return drivers.Release{}, err
	}
	for _, one := range held {
		if one.name != current && slices.Contains(pinned, digestOf(one.image)) {
			return d.moveTo(ctx, n, one)
		}
	}
	return drivers.Release{}, ErrNothingKept
}

func (d *Driver) moveTo(ctx context.Context, n names, target revision) (drivers.Release, error) {
	if err := d.update(ctx, n, pointAt(target.name)); err != nil {
		return drivers.Release{}, err
	}
	return drivers.Release{Digest: digestOf(target.image), Kept: []string{}}, nil
}

// RollbackTo sends all traffic to the kept revision that holds digest, the one a verified release record names, and
// gives that release. It deletes nothing and changes nothing when the traffic is already there.
func (d *Driver) RollbackTo(
	ctx context.Context, environment drivers.EnvironmentRef, digest string,
) (drivers.Release, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Release{}, err
	}
	held, err := d.revisions(ctx, n)
	if err != nil {
		return drivers.Release{}, err
	}
	at := slices.IndexFunc(held, func(one revision) bool { return digest != "" && digestOf(one.image) == digest })
	if at < 0 {
		return drivers.Release{}, ErrNotHeld
	}
	current, err := d.serving(ctx, n)
	if err != nil || current == held[at].name {
		return drivers.Release{Digest: digest, Kept: []string{}}, err
	}
	return d.moveTo(ctx, n, held[at])
}
