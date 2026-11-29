package digitalocean

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

const (
	defaultSize = "apps-s-1vcpu-0.5gb"
	defaultPort = 8080
	memoryEnv   = "BAORI_MEMORY_KEY"
)

// ErrRegistry refuses an image that is not in the container registry the driver pushes to.
var ErrRegistry = errors.New("the image is not in the DigitalOcean container registry")

type deployment struct {
	ID        string `json:"id"`
	Phase     string `json:"phase"`
	CreatedAt string `json:"created_at"`
	Spec      struct {
		Services []struct {
			Name  string `json:"name"`
			Image struct {
				Digest string `json:"digest"`
			} `json:"image"`
		} `json:"services"`
	} `json:"spec"`
}

func (x deployment) digest() string {
	for _, one := range x.Spec.Services {
		if one.Name == serviceName {
			return one.Image.Digest
		}
	}
	return ""
}

type app struct {
	ID         string         `json:"id"`
	Spec       map[string]any `json:"spec"`
	Active     *deployment    `json:"active_deployment"`
	InProgress *deployment    `json:"in_progress_deployment"`
	Pending    *deployment    `json:"pending_deployment"`
}

func (a app) running() string {
	if a.Active == nil {
		return ""
	}
	return a.Active.digest()
}

func (a app) building() string {
	for _, one := range []*deployment{a.InProgress, a.Pending} {
		if one != nil && one.ID != "" {
			return one.ID
		}
	}
	return ""
}

func (d *Driver) findApp(ctx context.Context, name string) (app, bool, error) {
	var held app
	err := d.each(ctx, "/v2/apps", "apps", func(raw json.RawMessage) error {
		var one app
		if err := json.Unmarshal(raw, &one); err != nil {
			return err
		}
		if one.Spec["name"] == name {
			held = one
		}
		return nil
	})
	return held, held.ID != "", err
}

func (d *Driver) readApp(ctx context.Context, id string) (app, error) {
	var read struct {
		App app `json:"app"`
	}
	err := d.get(ctx, "/v2/apps/"+id, &read)
	return read.App, err
}

func (d *Driver) mustApp(ctx context.Context, n names) (app, error) {
	held, found, err := d.findApp(ctx, n.app())
	if err == nil && !found {
		return app{}, fmt.Errorf("%w: %s", ErrNotFound, n.env)
	}
	return held, err
}

func (d *Driver) settle(ctx context.Context, appID, deploymentID string) error {
	if deploymentID == "" {
		return nil
	}
	return d.api().DigitalOceanDeployment(ctx, "/v2/apps/"+appID+"/deployments/"+deploymentID, rest.Poll{
		What: "the deployment " + deploymentID, Every: d.cfg.Poll.Every, Deadline: d.cfg.Poll.Deadline,
	})
}

// update sends the whole spec as it was read, with the changes made, and waits for the deployment it starts. The
// spec carries the encrypted EV[...] values of the secret variables as DigitalOcean gave them, so a plain value is
// never sent again.
func (d *Driver) update(ctx context.Context, appID string, spec map[string]any) error {
	var answer struct {
		App app `json:"app"`
	}
	err := d.send(ctx, http.MethodPut, "/v2/apps/"+appID, map[string]any{"spec": spec}, &answer)
	if err != nil {
		return err
	}
	return d.settle(ctx, appID, answer.App.building())
}

// repositoryOf is the repository name inside the registry for an image named
// <registry host>/<registry name>/<repository>, and refuses an image anywhere else.
func (d *Driver) repositoryOf(name string) (string, error) {
	host, rest, found := strings.Cut(name, "/")
	if !found || host != d.cfg.RegistryHost {
		return "", fmt.Errorf("%w: it is named %q, push it to %s", ErrRegistry, name, d.cfg.RegistryHost)
	}
	_, repository, found := strings.Cut(rest, "/")
	if !found || repository == "" {
		return "", fmt.Errorf("%w: %q needs <registry>/<repository> after the host", ErrRegistry, name)
	}
	return repository, nil
}

func (d *Driver) imageOf(reference string) (string, string, error) {
	name, digest, err := imagesig.ParseRef(reference)
	if err != nil {
		return "", "", err
	}
	repository, err := d.repositoryOf(name)
	return repository, digest, err
}

func imageSpec(repository, digest string) map[string]any {
	return map[string]any{"registry_type": "DOCR", "repository": repository, "digest": digest}
}

// withService gives a copy of the spec whose agent service is changed by change, which gets its own copy of it.
func withService(spec map[string]any, change func(service map[string]any)) (map[string]any, error) {
	services, _ := spec["services"].([]any)
	out := maps.Clone(spec)
	next := []any{}
	changed := false
	for _, one := range services {
		service, _ := one.(map[string]any)
		if service["name"] == serviceName {
			service = maps.Clone(service)
			change(service)
			changed = true
		}
		next = append(next, service)
	}
	if !changed {
		return nil, fmt.Errorf("%w: the app has no %s service", ErrNotFound, serviceName)
	}
	out["services"] = next
	return out, nil
}

// withImage gives a copy of the spec whose service holds the image, by digest and never by tag, with no deploy on push.
func withImage(spec map[string]any, repository, digest string) (map[string]any, error) {
	return withService(spec, func(service map[string]any) { service["image"] = imageSpec(repository, digest) })
}
