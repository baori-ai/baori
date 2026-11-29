package digitalocean

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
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

var codeShape = regexp.MustCompile(`^[a-z_]{1,64}$`)

// ErrRollbackInvalid refuses a rollback DigitalOcean's own check refuses, naming its condition code.
var ErrRollbackInvalid = fmt.Errorf("%w: DigitalOcean refuses the rollback", drivers.ErrNotSupported)

// Rollback moves the app back to the newest earlier release a run still pins, deleting nothing, and gives that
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
	held, kept, err := d.keptOf(ctx, n)
	if err != nil {
		return drivers.Release{}, err
	}
	at := slices.IndexFunc(kept, func(one deployment) bool {
		return one.digest() != held.running() && slices.Contains(pinned, one.digest())
	})
	if at < 0 {
		return drivers.Release{}, ErrNothingKept
	}
	return drivers.Release{Digest: kept[at].digest(), Kept: []string{}}, d.rollTo(ctx, held, kept[at])
}

// RollbackTo moves the app to the kept deployment that holds digest, the digest a verified release record names. It
// refuses a digest the newest ten successful deployments do not hold, and changes nothing when the app already runs
// it, so a rerun gives the same release.
func (d *Driver) RollbackTo(ctx context.Context, environment drivers.EnvironmentRef,
	digest string,
) (drivers.Release, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Release{}, err
	}
	held, kept, err := d.keptOf(ctx, n)
	if err != nil {
		return drivers.Release{}, err
	}
	at := slices.IndexFunc(kept, func(one deployment) bool { return digest != "" && one.digest() == digest })
	if at < 0 {
		return drivers.Release{}, ErrBeyondKept
	}
	if held.running() == digest {
		return drivers.Release{Digest: digest, Kept: []string{}}, nil
	}
	return drivers.Release{Digest: digest, Kept: []string{}}, d.rollTo(ctx, held, kept[at])
}

// keptOf reads the environment's app and the deployments window keeps of it.
func (d *Driver) keptOf(ctx context.Context, n names) (app, []deployment, error) {
	held, err := d.mustApp(ctx, n)
	if err != nil {
		return app{}, nil, err
	}
	kept, err := d.window(ctx, held.ID)
	return held, kept, err
}

type rollbackBody struct {
	DeploymentID string `json:"deployment_id"`
	SkipPin      bool   `json:"skip_pin"`
}

// rollTo checks the rollback with DigitalOcean first, then asks for it with skip_pin set, so the app is not left
// pinned and the next deploy is not blocked, and waits for the deployment the rollback makes.
func (d *Driver) rollTo(ctx context.Context, held app, target deployment) error {
	body := rollbackBody{DeploymentID: target.ID, SkipPin: true}
	var checked struct {
		Valid bool `json:"valid"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	base := "/v2/apps/" + held.ID + "/rollback"
	if err := d.send(ctx, http.MethodPost, base+"/validate", body, &checked); err != nil {
		return err
	}
	if !checked.Valid {
		code := checked.Error.Code
		if !codeShape.MatchString(code) {
			code = "unknown"
		}
		return fmt.Errorf("%w: %s", ErrRollbackInvalid, code)
	}
	var started struct {
		Deployment deployment `json:"deployment"`
	}
	if err := d.send(ctx, http.MethodPost, base, body, &started); err != nil {
		return err
	}
	return d.settle(ctx, held.ID, started.Deployment.ID)
}
