package digitalocean

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// KeptDeployments is how many successful deployments DigitalOcean lets an app roll back to: the newest ten.
const KeptDeployments = 10

// Recovery is the sentence a refused rollback ends with: the way back when nothing is kept.
const Recovery = "redeploy the earlier commit with baori deploy, which builds, pushes and signs the image again"

// ErrNothingKept refuses a rollback when no earlier release is kept.
var ErrNothingKept = fmt.Errorf("%w: no earlier release is kept to roll back to, so %s",
	drivers.ErrNotSupported, Recovery)

// ErrBeyondKept refuses a rollback to a digest none of the newest ten successful deployments holds.
var ErrBeyondKept = fmt.Errorf("%w: only the newest %d successful deployments can be rolled back to, so %s",
	drivers.ErrNotSupported, KeptDeployments, Recovery)

// Deploy checks the image's signature against the customer's key before any call. Only then does it send the app's
// spec back with this image, by digest and never by tag, and wait for the deployment. Earlier deployments are never
// removed, so every release a run pins stays one of the kept ones. Deploying the running digest again changes nothing.
func (d *Driver) Deploy(ctx context.Context, environment drivers.EnvironmentRef,
	image drivers.ImageRef,
) (drivers.Release, error) {
	if err := imagesig.CheckImage(d.cfg.Key, image.Repository, image.Digest, image.Payload, image.Signature); err != nil {
		return drivers.Release{}, err
	}
	repository, digest, err := d.imageOf(image.Repository + "@" + image.Digest)
	if err != nil {
		return drivers.Release{}, err
	}
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Release{}, err
	}
	held, err := d.mustApp(ctx, n)
	if err != nil {
		return drivers.Release{}, err
	}
	if held.running() != digest {
		spec, err := withImage(held.Spec, repository, digest)
		if err != nil {
			return drivers.Release{}, err
		}
		if err := d.update(ctx, held.ID, spec); err != nil {
			return drivers.Release{}, err
		}
	}
	kept, err := d.kept(ctx, environment, held.ID, digest)
	return drivers.Release{Digest: digest, Kept: kept}, err
}

// window is the successful deployments an app can roll back to, newest first: at most KeptDeployments.
func (d *Driver) window(ctx context.Context, appID string) ([]deployment, error) {
	all := []deployment{}
	err := d.each(ctx, "/v2/apps/"+appID+"/deployments", "deployments", func(raw json.RawMessage) error {
		var one deployment
		if err := json.Unmarshal(raw, &one); err != nil {
			return err
		}
		if one.Phase == "ACTIVE" || one.Phase == "SUPERSEDED" {
			all = append(all, one)
		}
		return nil
	})
	slices.SortStableFunc(all, func(a, b deployment) int { return strings.Compare(b.CreatedAt, a.CreatedAt) })
	return all[:min(len(all), KeptDeployments)], err
}

// kept lists the earlier digests runs still pin that are among the deployments the app can still roll back to.
func (d *Driver) kept(
	ctx context.Context, environment drivers.EnvironmentRef, appID, current string,
) ([]string, error) {
	pinned, err := d.cfg.Pinned(ctx, environment)
	if err != nil || len(pinned) == 0 {
		return []string{}, err
	}
	held, err := d.window(ctx, appID)
	if err != nil {
		return nil, err
	}
	kept := []string{}
	for _, one := range held {
		digest := one.digest()
		if digest != current && slices.Contains(pinned, digest) && !slices.Contains(kept, digest) {
			kept = append(kept, digest)
		}
	}
	return kept, nil
}

// Current gives the image digest the app's active deployment runs, or empty before any.
func (d *Driver) Current(ctx context.Context, environment drivers.EnvironmentRef) (string, error) {
	n, err := namesOf(environment)
	if err != nil {
		return "", err
	}
	held, err := d.mustApp(ctx, n)
	return held.running(), err
}
