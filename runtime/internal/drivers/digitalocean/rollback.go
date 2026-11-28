package digitalocean

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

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
	held, err := d.mustApp(ctx, n)
	if err != nil {
		return drivers.Release{}, err
	}
	kept, err := d.window(ctx, held.ID)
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
	held, err := d.mustApp(ctx, n)
	if err != nil {
		return drivers.Release{}, err
	}
	kept, err := d.window(ctx, held.ID)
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
