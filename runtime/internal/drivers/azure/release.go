package azure

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// Recovery is the sentence a refused rollback ends with: the way back when nothing is kept.
const Recovery = "redeploy the earlier commit with baori deploy, which builds, pushes and signs the image again"

// ErrNothingKept refuses a rollback when no earlier release is kept.
var ErrNothingKept = fmt.Errorf("%w: no earlier release is kept to roll back to, so %s",
	drivers.ErrNotSupported, Recovery)

// ErrNotHeld refuses a rollback to a digest no revision of the app holds.
var ErrNotHeld = fmt.Errorf("%w: no kept revision of the app holds that image, so %s",
	drivers.ErrNotSupported, Recovery)

// ErrConcurrent says another change reached the app between this call's read and its write, so Azure refused the
// stale If-Match entity tag and nothing changed.
var ErrConcurrent = errors.New("another change reached the Azure app first, so nothing was changed; run the command " +
	"again")

type traffic struct {
	RevisionName   string `json:"revisionName,omitempty"`
	Weight         int    `json:"weight"`
	LatestRevision bool   `json:"latestRevision,omitempty"`
}

type appState struct {
	Properties struct {
		Template      map[string]any `json:"template"`
		LatestReady   string         `json:"latestReadyRevisionName"`
		State         string         `json:"provisioningState"`
		Configuration struct {
			Ingress struct {
				Traffic []traffic `json:"traffic"`
			} `json:"ingress"`
		} `json:"configuration"`
	} `json:"properties"`
}

type revision struct {
	Name     string
	Image    string
	Digest   string
	Created  time.Time
	Active   bool
	Replicas int
}

func (d *Driver) readApp(ctx context.Context, n names) (appState, string, error) {
	var state appState
	answer, err := d.arm().Call(ctx, rest.Request{Method: http.MethodGet, Path: n.appPath(), Query: query(versionApp)},
		&state)
	return state, answer.ETag(), err
}

func (d *Driver) patch(ctx context.Context, n names, etag string, properties map[string]any) error {
	_, err := d.send(ctx, rest.Request{
		Method: http.MethodPatch, Path: n.appPath(), Query: query(versionApp), IfMatch: etag,
		JSON: map[string]any{keyProperties: properties},
	})
	if rest.IsStatus(err, http.StatusPreconditionFailed, http.StatusConflict) {
		return fmt.Errorf("%w: %w", ErrConcurrent, err)
	}
	return err
}

func latest() map[string]any {
	return map[string]any{keyIngress: map[string]any{keyTraffic: []traffic{{LatestRevision: true, Weight: 100}}}}
}

func (d *Driver) update(ctx context.Context, n names, change func(template map[string]any)) error {
	state, etag, err := d.readApp(ctx, n)
	if err != nil {
		return err
	}
	template := state.Properties.Template
	change(template)
	return d.patch(ctx, n, etag, map[string]any{keyTemplate: template, keyConfiguration: latest()})
}

func (d *Driver) revisions(ctx context.Context, n names) ([]revision, error) {
	var found []revision
	first := rest.Request{Method: http.MethodGet, Path: n.appPath() + "/revisions", Query: query(versionApp)}
	err := d.arm().Pages(ctx, first, func(answer rest.Answer) (*rest.Request, error) {
		var page struct {
			Value []struct {
				Name       string `json:"name"`
				Properties struct {
					Active   bool           `json:"active"`
					Replicas int            `json:"replicas"`
					Created  time.Time      `json:"createdTime"`
					Plan     map[string]any `json:"template"`
				} `json:"properties"`
			} `json:"value"`
			NextLink string `json:"nextLink"`
		}
		if err := answer.Decode(&page); err != nil {
			return nil, err
		}
		for _, one := range page.Value {
			image, _ := containerOf(one.Properties.Plan)["image"].(string)
			_, digest, _ := strings.Cut(image, "@")
			found = append(found, revision{
				Name: one.Name, Image: image, Digest: digest, Created: one.Properties.Created, Active: one.Properties.Active,
				Replicas: one.Properties.Replicas,
			})
		}
		if page.NextLink == "" {
			return nil, nil
		}
		return &rest.Request{Method: http.MethodGet, Path: page.NextLink}, nil
	})
	slices.SortStableFunc(found, func(a, b revision) int { return b.Created.Compare(a.Created) })
	return found, err
}

func (d *Driver) serving(ctx context.Context, n names) (revision, error) {
	state, _, err := d.readApp(ctx, n)
	if err != nil {
		return revision{}, err
	}
	name := state.Properties.LatestReady
	for _, one := range state.Properties.Configuration.Ingress.Traffic {
		if one.Weight == 100 && !one.LatestRevision {
			name = one.RevisionName
		}
	}
	all, err := d.revisions(ctx, n)
	if err != nil {
		return revision{}, err
	}
	for _, one := range all {
		if one.Name == name {
			return one, nil
		}
	}
	return revision{}, nil
}

// Deploy checks the image's signature against the customer's key before any call, then patches the app's template to
// the image by digest, sending the app's entity tag as If-Match so a concurrent deploy fails with ErrConcurrent, and
// sends all traffic to the new revision. The jobs run the same image from then on. Earlier revisions a run pins are
// kept and listed; the others are deactivated, never deleted.
func (d *Driver) Deploy(
	ctx context.Context, environment drivers.EnvironmentRef, image drivers.ImageRef,
) (drivers.Release, error) {
	if err := imagesig.CheckImage(d.cfg.Key, image.Repository, image.Digest, image.Payload, image.Signature); err != nil {
		return drivers.Release{}, err
	}
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Release{}, err
	}
	reference := image.Repository + "@" + image.Digest
	if err := d.update(ctx, n, func(template map[string]any) { containerOf(template)["image"] = reference }); err != nil {
		return drivers.Release{}, err
	}
	if err := d.pointJobs(ctx, n, reference); err != nil {
		return drivers.Release{}, err
	}
	kept, err := d.settle(ctx, environment, image.Digest)
	return drivers.Release{Digest: image.Digest, Kept: kept}, err
}

func (d *Driver) settle(ctx context.Context, environment drivers.EnvironmentRef, current string) ([]string, error) {
	n, _ := namesOf(environment)
	pinned, err := d.cfg.Pinned(ctx, environment)
	if err != nil {
		return nil, err
	}
	all, err := d.revisions(ctx, n)
	if err != nil {
		return nil, err
	}
	kept := []string{}
	for _, one := range all {
		switch {
		case one.Digest == current:
		case slices.Contains(pinned, one.Digest):
			if !slices.Contains(kept, one.Digest) {
				kept = append(kept, one.Digest)
			}
		case one.Active:
			if err := d.deactivate(ctx, n, one.Name); err != nil {
				return nil, err
			}
		}
	}
	return kept, nil
}

func (d *Driver) deactivate(ctx context.Context, n names, name string) error {
	_, err := d.send(ctx, rest.Request{
		Method: http.MethodPost, Path: n.appPath() + "/revisions/" + name + "/deactivate", Query: query(versionApp),
	})
	return err
}

func (d *Driver) activate(ctx context.Context, n names, name string) error {
	_, err := d.send(ctx, rest.Request{
		Method: http.MethodPost, Path: n.appPath() + "/revisions/" + name + "/activate", Query: query(versionApp),
	})
	return err
}

// Current gives the image digest behind the front door, or empty before the first deploy.
func (d *Driver) Current(ctx context.Context, environment drivers.EnvironmentRef) (string, error) {
	n, err := namesOf(environment)
	if err != nil {
		return "", err
	}
	serving, err := d.serving(ctx, n)
	return serving.Digest, err
}

func (d *Driver) move(ctx context.Context, n names, target revision) error {
	if !target.Active {
		if err := d.activate(ctx, n, target.Name); err != nil {
			return err
		}
	}
	_, etag, err := d.readApp(ctx, n)
	if err != nil {
		return err
	}
	return d.patch(ctx, n, etag, map[string]any{keyConfiguration: map[string]any{
		keyIngress: map[string]any{keyTraffic: []traffic{{RevisionName: target.Name, Weight: 100}}},
	}})
}

// Rollback sends all traffic back to the newest earlier revision a run still pins, with the app's entity tag as
// If-Match, deleting nothing, and gives that release.
func (d *Driver) Rollback(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Release, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Release{}, err
	}
	pinned, err := d.cfg.Pinned(ctx, environment)
	if err != nil {
		return drivers.Release{}, err
	}
	serving, err := d.serving(ctx, n)
	if err != nil {
		return drivers.Release{}, err
	}
	all, err := d.revisions(ctx, n)
	if err != nil {
		return drivers.Release{}, err
	}
	for _, one := range all {
		if one.Digest != "" && one.Digest != serving.Digest && slices.Contains(pinned, one.Digest) {
			return drivers.Release{Digest: one.Digest, Kept: []string{}}, d.move(ctx, n, one)
		}
	}
	return drivers.Release{}, ErrNothingKept
}

// RollbackTo sends all traffic to the newest revision that holds digest, the digest a verified release record names,
// activating it first when it was deactivated. It deletes nothing and changes nothing when that revision already
// serves, so a rerun gives the same release.
func (d *Driver) RollbackTo(
	ctx context.Context, environment drivers.EnvironmentRef, digest string,
) (drivers.Release, error) {
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Release{}, err
	}
	all, err := d.revisions(ctx, n)
	if err != nil {
		return drivers.Release{}, err
	}
	at := slices.IndexFunc(all, func(one revision) bool { return digest != "" && one.Digest == digest })
	if at < 0 {
		return drivers.Release{}, ErrNotHeld
	}
	serving, err := d.serving(ctx, n)
	if err != nil {
		return drivers.Release{}, err
	}
	if serving.Name != all[at].Name {
		if err := d.move(ctx, n, all[at]); err != nil {
			return drivers.Release{}, err
		}
	}
	return drivers.Release{Digest: digest, Kept: []string{}}, nil
}
